//go:build windows || darwin

package player

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"watchit/internal/mediacache"
	"watchit/internal/scraper"
	"watchit/internal/settings"
	"watchit/internal/subtitle"
)

// State represents the playback lifecycle.
type State int

const (
	StateIdle State = iota
	StateLoading
	StatePlaying
	StatePaused
	StateError
	StateEnded
)

// Snapshot is a lightweight immutable copy of player state for UI rendering.
type Snapshot struct {
	State       State
	Title       string
	URL         string
	Position    float64
	Duration    float64
	Volume      float32
	Muted       bool
	Speed       float64
	AudioTracks []Track
	AudioIndex  int
	SubTracks    []Track
	SubIndex     int
	SubOffset    float64
	ExtSubName   string
	ExtSubActive bool
	ActiveSub    string
	VideoWidth   int
	VideoHeight  int
	SourceWidth  int
	SourceHeight int
	BufferedFrac float32
	ErrorMsg     string
	GlowR        float32
	GlowG        float32
	GlowB        float32
}

// Player streams video + audio using a single ffmpeg subprocess and WinMM waveOut.
type Player struct {
	ffmpegPath  string
	ffprobePath string
	cacheMgr    *mediacache.Manager
	onFrame     func(w, h int, bgra []byte)
	onState     func()

	mu           sync.Mutex
	state        State
	title        string
	mediaURL     string
	proxyURL     string
	activeProxy  *mediacache.Proxy
	proxyCancel  context.CancelFunc
	info         *MediaInfo
	position     float64
	seekBase     float64
	volume       float32
	muted        bool
	speed        float64
	audioIndex   int
	subIndex     int
	lastSubIndex int
	subOffset    float64
	maxWidth     int
	errorMsg     string
	glowR        float32
	glowG        float32
	glowB        float32
	sessionGen   uint64
	cancelStream context.CancelFunc
	streamDone   chan struct{}
	pausedCond   *sync.Cond
	waveOut      *WaveOut

	// Double-buffered BGRA frames to eliminate per-frame allocations.
	frameMu   sync.Mutex
	frontBuf  []byte
	backBuf   []byte
	frameW    int
	frameH    int
	frameSeq  uint64
	lastSentQ uint64

	// Soft-subtitle per-track cue cache (embedded & external .srt/.vtt)
	subMu             sync.Mutex
	subTrackCues      map[int][]SubtitleCue
	capturedSubTracks map[int]bool
	subCacheDirty     bool
	lastSubCacheSave  time.Time
	extSubName        string
	extSubActive      bool
	extSubCues        []SubtitleCue
}

// New creates a new Player. onFrame is called when a decoded BGRA frame is ready.
func New(onFrame func(w, h int, bgra []byte), onState func()) *Player {
	ff, fp, err := FindFFmpeg()
	p := &Player{
		ffmpegPath:   ff,
		ffprobePath:  fp,
		cacheMgr:     mediacache.NewManager(mediacache.DefaultCacheDir(), settings.DefaultCacheLimitMB),
		onFrame:      onFrame,
		onState:      onState,
		volume:       0.85,
		speed:        1.0,
		subIndex:     -1,
		lastSubIndex: -1,
		maxWidth:          1280,
		glowR:             0.59,
		glowG:             0.95,
		glowB:             0.03,
		subTrackCues:      make(map[int][]SubtitleCue),
		capturedSubTracks: make(map[int]bool),
	}
	p.pausedCond = sync.NewCond(&p.mu)
	if err != nil {
		p.state = StateError
		p.errorMsg = err.Error()
	}
	return p
}

// SetMaxWidth updates target decode width cap (e.g. 1280 windowed, 1920 fullscreen).
func (p *Player) SetMaxWidth(w int) {
	p.mu.Lock()
	if w < 640 {
		w = 640
	}
	p.maxWidth = w
	p.mu.Unlock()
}

// SetCacheLimitMB updates the streaming disk cache cap in megabytes and evicts LRU data if needed.
func (p *Player) SetCacheLimitMB(limitMB int) {
	if p.cacheMgr != nil {
		p.cacheMgr.SetLimitMB(limitMB)
	}
}

// CacheStats returns disk usage statistics for the streaming media cache.
func (p *Player) CacheStats() mediacache.Stats {
	if p.cacheMgr == nil {
		return mediacache.Stats{}
	}
	return p.cacheMgr.Stats()
}

// ClearCache deletes all inactive cached media entries and cached subtitle files from disk.
func (p *Player) ClearCache() error {
	clearSubCache(subCacheDir(p.cacheMgr))
	if p.cacheMgr == nil {
		return nil
	}
	return p.cacheMgr.Clear()
}

// RemoveCachedURL deletes cached chunks and cached subtitles for mediaURL if it is not currently playing.
func (p *Player) RemoveCachedURL(mediaURL string) {
	removeSubCache(subCacheDir(p.cacheMgr), mediaURL)
	if p.cacheMgr != nil {
		_ = p.cacheMgr.RemoveURL(mediaURL)
	}
}

// Snapshot returns a thread-safe snapshot of current playback state.
func (p *Player) Snapshot() Snapshot {
	p.mu.Lock()
	var dur float64
	var tracks, subTracks []Track
	var srcW, srcH int
	if p.info != nil {
		dur = p.info.Duration
		tracks = append([]Track(nil), p.info.AudioTracks...)
		subTracks = append([]Track(nil), p.info.SubTracks...)
		srcW = p.info.Width
		srcH = p.info.Height
	}
	pos := p.position
	subIdx := p.subIndex
	subOff := p.subOffset
	proxy := p.activeProxy
	p.subMu.Lock()
	extName := p.extSubName
	extActive := p.extSubActive
	p.subMu.Unlock()

	snap := Snapshot{
		State:        p.state,
		Title:        p.title,
		URL:          p.mediaURL,
		Position:     pos,
		Duration:     dur,
		Volume:       p.volume,
		Muted:        p.muted,
		Speed:        p.speed,
		AudioTracks:  tracks,
		AudioIndex:   p.audioIndex,
		SubTracks:    subTracks,
		SubIndex:     subIdx,
		SubOffset:    subOff,
		ExtSubName:   extName,
		ExtSubActive: extActive,
		VideoWidth:   p.frameW,
		VideoHeight:  p.frameH,
		SourceWidth:  srcW,
		SourceHeight: srcH,
		ErrorMsg:     p.errorMsg,
		GlowR:        p.glowR,
		GlowG:        p.glowG,
		GlowB:        p.glowB,
	}
	p.mu.Unlock()

	if proxy != nil {
		bf := float32(proxy.BufferedFraction())
		if bf < 0 {
			bf = 0
		} else if bf > 1 {
			bf = 1
		}
		snap.BufferedFrac = bf
	}

	if extActive {
		p.subMu.Lock()
		snap.ActiveSub = subtitle.ActiveAt(p.extSubCues, pos-subOff)
		p.subMu.Unlock()
	} else if subIdx >= 0 && subIdx < len(subTracks) && !IsBitmapSubCodec(subTracks[subIdx].Codec) {
		snap.ActiveSub = p.activeSubtitleAt(subIdx, pos-subOff)
	}
	return snap
}

func (p *Player) activeSubtitleAt(subIdx int, pos float64) string {
	p.subMu.Lock()
	defer p.subMu.Unlock()
	return subtitle.ActiveAt(p.subTrackCues[subIdx], pos)
}

func (p *Player) cloneSubTrackCuesLocked() map[int][]SubtitleCue {
	if len(p.subTrackCues) == 0 {
		return nil
	}
	out := make(map[int][]SubtitleCue, len(p.subTrackCues))
	for k, v := range p.subTrackCues {
		if len(v) > 0 {
			cp := make([]SubtitleCue, len(v))
			copy(cp, v)
			out[k] = cp
		}
	}
	return out
}

const maxCaptureSubTracks = 32

func isEnglishTrack(trk Track) bool {
	lang := strings.ToLower(strings.TrimSpace(trk.Language))
	title := strings.ToLower(trk.Title)
	return lang == "en" || lang == "eng" || strings.Contains(title, "english")
}

// selectTextSubTracks chooses up to maxCount text subtitle track RelativeIndexes to capture
// simultaneously during playback: active track first, then Persian, English, then remaining order.
func selectTextSubTracks(tracks []Track, activeIdx, maxCount int) []int {
	if len(tracks) == 0 || maxCount <= 0 {
		return nil
	}
	seen := make(map[int]bool, len(tracks))
	var out []int
	add := func(relIdx int) {
		if relIdx < 0 || relIdx >= len(tracks) || seen[relIdx] || len(out) >= maxCount {
			return
		}
		if !IsTextSubCodec(tracks[relIdx].Codec) {
			return
		}
		seen[relIdx] = true
		out = append(out, relIdx)
	}
	add(activeIdx)
	for _, trk := range tracks {
		if isPersianTrack(trk) {
			add(trk.RelativeIndex)
		}
	}
	for _, trk := range tracks {
		if isEnglishTrack(trk) {
			add(trk.RelativeIndex)
		}
	}
	for _, trk := range tracks {
		add(trk.RelativeIndex)
	}
	return out
}

// CopyLatestFrame copies the latest frame if its sequence exceeds lastSeq.
func (p *Player) CopyLatestFrame(lastSeq uint64, dst []byte) (seq uint64, w, h int, out []byte, updated bool) {
	p.frameMu.Lock()
	defer p.frameMu.Unlock()
	if p.frameSeq == 0 || p.frameSeq == lastSeq || len(p.frontBuf) == 0 {
		return p.frameSeq, p.frameW, p.frameH, dst, false
	}
	if cap(dst) < len(p.frontBuf) {
		dst = make([]byte, len(p.frontBuf))
	} else {
		dst = dst[:len(p.frontBuf)]
	}
	copy(dst, p.frontBuf)
	return p.frameSeq, p.frameW, p.frameH, dst, true
}

// Open probes mediaURL and starts playback from the beginning.
func (p *Player) Open(mediaURL, title string) {
	p.OpenAt(mediaURL, title, 0)
}

// OpenAt probes mediaURL and starts playback directly at startSec seconds.
func (p *Player) OpenAt(mediaURL, title string, startSec float64) {
	p.Stop()
	if startSec < 0 {
		startSec = 0
	}

	p.mu.Lock()
	if p.ffmpegPath == "" || p.ffprobePath == "" {
		ff, fp, err := FindFFmpeg()
		if err != nil {
			p.state = StateError
			p.errorMsg = err.Error()
			p.mu.Unlock()
			p.notifyState()
			return
		}
		p.ffmpegPath, p.ffprobePath = ff, fp
	}

	p.sessionGen++
	gen := p.sessionGen
	p.title = title
	p.mediaURL = mediaURL
	p.proxyURL = ""
	p.position = startSec
	p.seekBase = startSec
	p.audioIndex = 0
	p.subIndex = -1
	p.lastSubIndex = -1
	p.subOffset = 0
	p.info = nil
	p.errorMsg = ""
	p.state = StateLoading
	p.subMu.Lock()
	p.subTrackCues = loadSubCache(subCacheDir(p.cacheMgr), mediaURL)
	if p.subTrackCues == nil {
		p.subTrackCues = make(map[int][]SubtitleCue)
	}
	p.capturedSubTracks = make(map[int]bool)
	p.subCacheDirty = false
	p.lastSubCacheSave = time.Now()
	p.extSubName = ""
	p.extSubActive = false
	p.extSubCues = nil
	p.subMu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	p.cancelStream = cancel
	done := make(chan struct{})
	p.streamDone = done

	var proxy *mediacache.Proxy
	var proxyCancel context.CancelFunc
	probeTarget := mediaURL
	if needsLocalProxy(mediaURL) {
		pCtx, pCancel := context.WithCancel(context.Background())
		if pr, pErr := mediacache.StartProxy(pCtx, p.cacheMgr, mediaURL, nil); pErr == nil {
			proxy = pr
			proxyCancel = pCancel
			p.activeProxy = pr
			p.proxyCancel = pCancel
			p.proxyURL = pr.URL()
			probeTarget = pr.URL()
		} else {
			pCancel()
		}
	}
	p.mu.Unlock()
	p.notifyState()

	go func() {
		defer close(done)
		probeCtx, probeCancel := context.WithTimeout(ctx, 20*time.Second)
		info, err := Probe(probeCtx, p.ffprobePath, probeTarget)
		probeCancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if proxyCancel != nil {
				proxyCancel()
			}
			if proxy != nil {
				proxy.Close()
			}
			p.mu.Lock()
			if p.sessionGen == gen {
				p.activeProxy = nil
				p.proxyCancel = nil
				p.proxyURL = ""
				p.state = StateError
				p.errorMsg = err.Error()
			}
			p.mu.Unlock()
			p.notifyState()
			return
		}

		p.mu.Lock()
		if p.sessionGen != gen {
			p.mu.Unlock()
			return
		}
		p.info = info
		if info.Duration > 2 && startSec >= info.Duration-1 {
			startSec = 0
			p.position = 0
			p.seekBase = 0
		}
		defSub := PickDefaultSubTrack(info.SubTracks)
		p.subIndex = defSub
		p.lastSubIndex = defSub
		p.mu.Unlock()

		p.runStream(ctx, gen, startSec)
	}()
}

// Stop halts decoding and audio output cleanly.
func (p *Player) Stop() {
	p.mu.Lock()
	p.sessionGen++
	cancel := p.cancelStream
	p.cancelStream = nil
	done := p.streamDone
	p.streamDone = nil
	if p.state == StatePaused {
		p.state = StateIdle
	}
	p.pausedCond.Broadcast()
	wo := p.waveOut
	p.waveOut = nil
	oldProxy := p.activeProxy
	p.activeProxy = nil
	oldProxyCancel := p.proxyCancel
	p.proxyCancel = nil
	p.proxyURL = ""
	p.state = StateIdle
	p.position = 0
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if wo != nil {
		wo.Close()
	}
	if done != nil {
		<-done
	}
	if oldProxyCancel != nil {
		oldProxyCancel()
	}
	if oldProxy != nil {
		oldProxy.Close()
	}

	p.frameMu.Lock()
	p.frontBuf = p.frontBuf[:0]
	p.frameW = 0
	p.frameH = 0
	p.frameSeq = 0
	p.frameMu.Unlock()

	p.mu.Lock()
	prevMediaURL := p.mediaURL
	p.mu.Unlock()

	p.subMu.Lock()
	var dirtyClone map[int][]SubtitleCue
	if p.subCacheDirty && prevMediaURL != "" {
		dirtyClone = p.cloneSubTrackCuesLocked()
	}
	p.subTrackCues = make(map[int][]SubtitleCue)
	p.capturedSubTracks = make(map[int]bool)
	p.subCacheDirty = false
	p.extSubName = ""
	p.extSubActive = false
	p.extSubCues = nil
	p.subMu.Unlock()

	if len(dirtyClone) > 0 {
		saveSubCache(subCacheDir(p.cacheMgr), prevMediaURL, dirtyClone)
	}
}

// TogglePause switches between Playing and Paused.
func (p *Player) TogglePause() {
	p.mu.Lock()
	switch p.state {
	case StatePlaying:
		p.state = StatePaused
		if p.waveOut != nil {
			p.waveOut.Pause()
		}
	case StatePaused:
		p.state = StatePlaying
		if p.waveOut != nil {
			p.waveOut.Resume()
		}
		p.pausedCond.Broadcast()
	case StateEnded:
		url := p.mediaURL
		title := p.title
		p.mu.Unlock()
		if url != "" {
			p.Open(url, title)
		}
		return
	}
	p.mu.Unlock()
	p.notifyState()
}

// Seek seeks to an absolute timestamp in seconds.
func (p *Player) Seek(sec float64) {
	p.restartAt(sec, nil, nil, nil)
}

// SeekRelative seeks forward or backward by delta seconds.
func (p *Player) SeekRelative(delta float64) {
	p.mu.Lock()
	target := p.position + delta
	p.mu.Unlock()
	p.Seek(target)
}

// SetAudioTrack switches active audio stream and seeks seamlessly to current position.
func (p *Player) SetAudioTrack(relIdx int) {
	p.mu.Lock()
	pos := p.position
	p.mu.Unlock()
	p.restartAt(pos, &relIdx, nil, nil)
}

// SetSubtitleTrack switches active subtitle stream (-1 disables subtitles).
// Switching between captured text subtitle tracks is instant with zero FFmpeg restart.
func (p *Player) SetSubtitleTrack(relIdx int) {
	p.subMu.Lock()
	p.extSubActive = false
	captured := p.capturedSubTracks[relIdx]
	p.subMu.Unlock()

	p.mu.Lock()
	if p.info == nil || p.mediaURL == "" {
		p.mu.Unlock()
		return
	}
	if relIdx < 0 {
		wasBitmap := p.subIndex >= 0 && p.subIndex < len(p.info.SubTracks) && IsBitmapSubCodec(p.info.SubTracks[p.subIndex].Codec)
		pos := p.position
		p.subIndex = -1
		p.mu.Unlock()
		if wasBitmap {
			off := -1
			p.restartAt(pos, nil, nil, &off)
		} else {
			p.notifyState()
		}
		return
	}
	if relIdx >= len(p.info.SubTracks) {
		p.mu.Unlock()
		return
	}
	wasBitmap := p.subIndex >= 0 && p.subIndex < len(p.info.SubTracks) && IsBitmapSubCodec(p.info.SubTracks[p.subIndex].Codec)
	newIsBitmap := IsBitmapSubCodec(p.info.SubTracks[relIdx].Codec)
	if !wasBitmap && !newIsBitmap && captured {
		p.subIndex = relIdx
		p.lastSubIndex = relIdx
		p.mu.Unlock()
		p.notifyState()
		return
	}
	p.lastSubIndex = relIdx
	pos := p.position
	p.mu.Unlock()
	p.restartAt(pos, nil, nil, &relIdx)
}

// LoadExternalSubtitle reads, decodes (UTF-8 / UTF-16 / Windows-1256 Persian), parses,
// and immediately activates a local .srt or .vtt subtitle file with zero FFmpeg restart.
func (p *Player) LoadExternalSubtitle(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Size() > 10<<20 {
		return "", fmt.Errorf("حجم فایل زیرنویس بیش از ۱۰ مگابایت است")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	cues := subtitle.ParseBytes(raw)
	if len(cues) == 0 {
		return "", fmt.Errorf("متن زیرنویس معتبری در فایل یافت نشد")
	}

	name := filepath.Base(path)
	return name, p.SetExternalSubtitleCues(name, cues)
}

// SetExternalSubtitleCues immediately activates pre-parsed external or online subtitle cues
// with zero FFmpeg restart.
func (p *Player) SetExternalSubtitleCues(name string, cues []SubtitleCue) error {
	if len(cues) == 0 {
		return fmt.Errorf("متن زیرنویس معتبری در فایل یافت نشد")
	}
	p.subMu.Lock()
	p.extSubName = name
	p.extSubActive = true
	p.extSubCues = cues
	p.subMu.Unlock()

	p.mu.Lock()
	p.subOffset = 0
	wasBitmap := p.info != nil && p.subIndex >= 0 && p.subIndex < len(p.info.SubTracks) && IsBitmapSubCodec(p.info.SubTracks[p.subIndex].Codec)
	pos := p.position
	if !wasBitmap {
		p.subIndex = -1
	}
	p.mu.Unlock()

	if wasBitmap {
		off := -1
		p.restartAt(pos, nil, nil, &off)
	} else {
		p.notifyState()
	}
	return nil
}

// SelectExternalSubtitle re-activates the previously loaded external subtitle file.
func (p *Player) SelectExternalSubtitle() {
	p.subMu.Lock()
	hasExt := len(p.extSubCues) > 0
	if hasExt {
		p.extSubActive = true
	}
	p.subMu.Unlock()
	if !hasExt {
		return
	}

	p.mu.Lock()
	wasBitmap := p.info != nil && p.subIndex >= 0 && p.subIndex < len(p.info.SubTracks) && IsBitmapSubCodec(p.info.SubTracks[p.subIndex].Codec)
	pos := p.position
	if !wasBitmap {
		p.subIndex = -1
	}
	p.mu.Unlock()

	if wasBitmap {
		off := -1
		p.restartAt(pos, nil, nil, &off)
	} else {
		p.notifyState()
	}
}

// ToggleSubtitles toggles subtitles between Off and the previously active/default (or external) track.
func (p *Player) ToggleSubtitles() bool {
	p.subMu.Lock()
	hasExt := len(p.extSubCues) > 0
	extActive := p.extSubActive
	p.subMu.Unlock()

	if extActive {
		p.SetSubtitleTrack(-1)
		return false
	}
	if hasExt {
		p.mu.Lock()
		embActive := p.subIndex >= 0
		p.mu.Unlock()
		if !embActive {
			p.SelectExternalSubtitle()
			return true
		}
	}

	p.mu.Lock()
	if p.info == nil || len(p.info.SubTracks) == 0 {
		p.mu.Unlock()
		return false
	}
	if p.subIndex >= 0 {
		p.mu.Unlock()
		p.SetSubtitleTrack(-1)
		return false
	}
	target := p.lastSubIndex
	if target < 0 || target >= len(p.info.SubTracks) {
		target = PickDefaultSubTrack(p.info.SubTracks)
	}
	p.mu.Unlock()
	if target >= 0 {
		p.SetSubtitleTrack(target)
		return true
	}
	return false
}

// SetSubtitleOffset shifts displayed text subtitles in seconds (positive = later, negative = earlier).
func (p *Player) SetSubtitleOffset(sec float64) {
	if sec < -30.0 {
		sec = -30.0
	} else if sec > 30.0 {
		sec = 30.0
	}
	if sec > -0.05 && sec < 0.05 {
		sec = 0
	}
	p.mu.Lock()
	p.subOffset = sec
	p.mu.Unlock()
	p.notifyState()
}

// AdjustSubtitleOffset shifts displayed text subtitles relative to the current offset.
func (p *Player) AdjustSubtitleOffset(delta float64) {
	p.mu.Lock()
	next := p.subOffset + delta
	if next < -30.0 {
		next = -30.0
	} else if next > 30.0 {
		next = 30.0
	}
	if next > -0.05 && next < 0.05 {
		next = 0
	}
	p.subOffset = next
	p.mu.Unlock()
	p.notifyState()
}

// SetSpeed changes playback speed (0.5 .. 2.0) and restarts stream from current position.
func (p *Player) SetSpeed(speed float64) {
	if speed < 0.5 {
		speed = 0.5
	} else if speed > 2.0 {
		speed = 2.0
	}
	p.mu.Lock()
	pos := p.position
	p.mu.Unlock()
	p.restartAt(pos, nil, &speed, nil)
}

// SetVolume updates playback volume [0, 1].
func (p *Player) SetVolume(v float32) {
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	p.mu.Lock()
	p.volume = v
	if v > 0 {
		p.muted = false
	}
	wo := p.waveOut
	p.mu.Unlock()
	if wo != nil {
		wo.SetVolume(v)
		wo.SetMuted(false)
	}
	p.notifyState()
}

// ToggleMute toggles audio mute.
func (p *Player) ToggleMute() {
	p.mu.Lock()
	p.muted = !p.muted
	m := p.muted
	wo := p.waveOut
	p.mu.Unlock()
	if wo != nil {
		wo.SetMuted(m)
	}
	p.notifyState()
}

func (p *Player) restartAt(sec float64, newAudioIdx *int, newSpeed *float64, newSubIdx *int) {
	p.mu.Lock()
	if p.info == nil || p.mediaURL == "" {
		p.mu.Unlock()
		return
	}
	if sec < 0 {
		sec = 0
	}
	if p.info.Duration > 1 && sec > p.info.Duration-0.5 {
		sec = p.info.Duration - 0.5
	}
	if newAudioIdx != nil && *newAudioIdx >= 0 && *newAudioIdx < len(p.info.AudioTracks) {
		p.audioIndex = *newAudioIdx
	}
	if newSpeed != nil {
		p.speed = *newSpeed
	}
	if newSubIdx != nil {
		if *newSubIdx < 0 {
			p.subIndex = -1
		} else if *newSubIdx < len(p.info.SubTracks) {
			p.subIndex = *newSubIdx
			p.lastSubIndex = *newSubIdx
		}
	}

	p.sessionGen++
	gen := p.sessionGen
	oldCancel := p.cancelStream
	oldDone := p.streamDone
	oldWO := p.waveOut
	p.waveOut = nil

	p.state = StateLoading
	p.position = sec
	p.seekBase = sec
	ctx, cancel := context.WithCancel(context.Background())
	p.cancelStream = cancel
	done := make(chan struct{})
	p.streamDone = done
	p.pausedCond.Broadcast()
	p.mu.Unlock()
	p.notifyState()

	go func() {
		if oldCancel != nil {
			oldCancel()
		}
		if oldWO != nil {
			oldWO.Close()
		}
		if oldDone != nil {
			<-oldDone
		}
		if ctx.Err() != nil {
			close(done)
			return
		}
		defer close(done)
		p.runStream(ctx, gen, sec)
	}()
}

func (p *Player) runStream(ctx context.Context, gen uint64, seekSec float64) {
	p.mu.Lock()
	if p.sessionGen != gen || p.info == nil {
		p.mu.Unlock()
		return
	}
	info := p.info
	mediaURL := p.mediaURL
	proxyURL := p.proxyURL
	audioIdx := p.audioIndex
	subIdx := p.subIndex
	speed := p.speed
	maxW := p.maxWidth
	vol := p.volume
	muted := p.muted
	p.mu.Unlock()

	targetW, targetH := computeScaledDims(info.Width, info.Height, maxW)
	hasAudio := len(info.AudioTracks) > 0
	hasSub := subIdx >= 0 && subIdx < len(info.SubTracks)
	isBitmapSub := hasSub && IsBitmapSubCodec(info.SubTracks[subIdx].Codec)

	// Capture ALL text subtitle tracks simultaneously (up to maxCaptureSubTracks)
	// with zero extra network bandwidth, enabling instant 0ms switching and caching.
	type subCapture struct {
		relIdx int
		ln     net.Listener
		port   int
	}
	textTrackIdxs := selectTextSubTracks(info.SubTracks, subIdx, maxCaptureSubTracks)
	var subCaptures []subCapture
	capturedMap := make(map[int]bool, len(textTrackIdxs))
	for _, trkIdx := range textTrackIdxs {
		if sLn, sErr := net.Listen("tcp", "127.0.0.1:0"); sErr == nil {
			subCaptures = append(subCaptures, subCapture{
				relIdx: trkIdx,
				ln:     sLn,
				port:   sLn.Addr().(*net.TCPAddr).Port,
			})
			capturedMap[trkIdx] = true
		}
	}
	p.subMu.Lock()
	p.capturedSubTracks = capturedMap
	p.subMu.Unlock()
	closeAllSubListeners := func() {
		for _, sc := range subCaptures {
			_ = sc.ln.Close()
		}
	}

	var ln net.Listener
	var wo *WaveOut
	var audioPort int
	if hasAudio {
		var err error
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			closeAllSubListeners()
			p.failSession(gen, fmt.Errorf("audio loopback socket: %w", err))
			return
		}
		audioPort = ln.Addr().(*net.TCPAddr).Port
		wo, err = NewWaveOut()
		if err != nil {
			_ = ln.Close()
			hasAudio = false
		} else {
			wo.SetVolume(vol)
			wo.SetMuted(muted)
			p.mu.Lock()
			if p.sessionGen != gen {
				p.mu.Unlock()
				wo.Close()
				_ = ln.Close()
				closeAllSubListeners()
				return
			}
			p.waveOut = wo
			p.mu.Unlock()
		}
	}

	streamURL := mediaURL
	if proxyURL != "" {
		streamURL = proxyURL
	} else if needsLocalTLSProxy(mediaURL) {
		proxy, err := startMediaProxy(ctx, mediaURL)
		if err != nil {
			if wo != nil {
				wo.Close()
			}
			if ln != nil {
				_ = ln.Close()
			}
			closeAllSubListeners()
			p.failSession(gen, fmt.Errorf("start local media proxy: %w", err))
			return
		}
		defer proxy.Close()
		streamURL = proxy.URL()
	}

	args := []string{
		"-hide_banner", "-loglevel", "error",
	}
	if isHTTPURL(streamURL) {
		args = append(args,
			"-user_agent", scraper.UserAgent,
			"-reconnect", "1",
			"-reconnect_streamed", "1",
			"-reconnect_delay_max", "5",
		)
	}
	args = append(args, "-hwaccel", "auto", "-copyts")
	if seekSec > 0.05 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", seekSec))
	}
	args = append(args, "-i", streamURL)

	// Video output to stdout (overlay bitmap subtitles directly if selected)
	if isBitmapSub {
		fc := fmt.Sprintf("[0:v:0][0:s:%d]overlay,scale=%d:%d:flags=fast_bilinear", subIdx, targetW, targetH)
		if speed != 1.0 {
			fc += fmt.Sprintf(",setpts=%.4f*(PTS-STARTPTS)", 1.0/speed)
		}
		fc += "[v]"
		args = append(args,
			"-filter_complex", fc,
			"-map", "[v]",
			"-f", "rawvideo",
			"-pix_fmt", "bgra",
			"pipe:1",
		)
	} else {
		vf := fmt.Sprintf("scale=%d:%d:flags=fast_bilinear", targetW, targetH)
		if speed != 1.0 {
			vf += fmt.Sprintf(",setpts=%.4f*(PTS-STARTPTS)", 1.0/speed)
		}
		args = append(args,
			"-map", "0:v:0",
			"-vf", vf,
			"-f", "rawvideo",
			"-pix_fmt", "bgra",
			"pipe:1",
		)
	}

	if hasAudio {
		if audioIdx >= len(info.AudioTracks) {
			audioIdx = 0
		}
		args = append(args,
			"-map", fmt.Sprintf("0:a:%d", audioIdx),
		)
		if speed != 1.0 {
			args = append(args, "-af", fmt.Sprintf("atempo=%.3f", speed))
		}
		args = append(args,
			"-f", "s16le",
			"-ar", "48000",
			"-ac", "2",
			fmt.Sprintf("tcp://127.0.0.1:%d", audioPort),
		)
	}

	for _, sc := range subCaptures {
		args = append(args,
			"-map", fmt.Sprintf("0:s:%d", sc.relIdx),
			"-c:s", "srt",
			"-avioflags", "direct",
			"-flush_packets", "1",
			"-f", "srt",
			fmt.Sprintf("tcp://127.0.0.1:%d", sc.port),
		)
	}

	cmd := exec.CommandContext(ctx, p.ffmpegPath, args...)
	hideCmdWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		if wo != nil {
			wo.Close()
		}
		if ln != nil {
			_ = ln.Close()
		}
		closeAllSubListeners()
		p.failSession(gen, err)
		return
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		if wo != nil {
			wo.Close()
		}
		if ln != nil {
			_ = ln.Close()
		}
		closeAllSubListeners()
		p.failSession(gen, err)
		return
	}

	// Ensure listeners close when context cancels so Accept never hangs.
	go func() {
		<-ctx.Done()
		if ln != nil {
			_ = ln.Close()
		}
		closeAllSubListeners()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}()

	var audioWG sync.WaitGroup
	if hasAudio && ln != nil && wo != nil {
		audioWG.Add(1)
		go func() {
			defer audioWG.Done()
			conn, accErr := ln.Accept()
			_ = ln.Close()
			if accErr != nil {
				return
			}
			defer conn.Close()

			buf := make([]byte, ringBufBytes)
			for ctx.Err() == nil {
				n, rErr := io.ReadFull(conn, buf)
				if n > 0 {
					_ = wo.Write(buf[:n])
				}
				if rErr != nil {
					break
				}
			}
		}()
	}

	var subWG sync.WaitGroup
	for _, sc := range subCaptures {
		capItem := sc
		subWG.Add(1)
		go func() {
			defer subWG.Done()
			conn, accErr := capItem.ln.Accept()
			_ = capItem.ln.Close()
			if accErr != nil {
				return
			}
			defer conn.Close()

			// seekOffset is 0 because -copyts preserves exact original media timestamps.
			ParseSRTStream(conn, 0, func(cue SubtitleCue) {
				if ctx.Err() != nil {
					return
				}
				p.mu.Lock()
				sameGen := p.sessionGen == gen
				activeSubIdx := p.subIndex
				p.mu.Unlock()
				if !sameGen {
					return
				}
				var saveSnapshot map[int][]SubtitleCue
				p.subMu.Lock()
				p.subTrackCues[capItem.relIdx] = mergeSubtitleCue(p.subTrackCues[capItem.relIdx], cue)
				p.subCacheDirty = true
				if time.Since(p.lastSubCacheSave) >= 5*time.Second {
					saveSnapshot = p.cloneSubTrackCuesLocked()
					p.subCacheDirty = false
					p.lastSubCacheSave = time.Now()
				}
				p.subMu.Unlock()
				if len(saveSnapshot) > 0 {
					dir := subCacheDir(p.cacheMgr)
					go saveSubCache(dir, mediaURL, saveSnapshot)
				}
				if capItem.relIdx == activeSubIdx {
					p.notifyState()
				}
			})
		}()
	}

	frameBytes := targetW * targetH * 4
	p.frameMu.Lock()
	if cap(p.backBuf) < frameBytes {
		p.backBuf = make([]byte, frameBytes)
	} else {
		p.backBuf = p.backBuf[:frameBytes]
	}
	p.frameMu.Unlock()

	fps := info.FPS
	if fps <= 1 {
		fps = 24
	}

	frameIdx := 0
	firstFrame := false
	wallStart := time.Now()
	var pausedDur time.Duration

	for ctx.Err() == nil {
		p.mu.Lock()
		for p.state == StatePaused && ctx.Err() == nil && p.sessionGen == gen {
			pauseBegin := time.Now()
			p.pausedCond.Wait()
			pausedDur += time.Since(pauseBegin)
		}
		if ctx.Err() != nil || p.sessionGen != gen {
			p.mu.Unlock()
			break
		}
		p.mu.Unlock()

		p.frameMu.Lock()
		if cap(p.backBuf) < frameBytes {
			p.backBuf = make([]byte, frameBytes)
		}
		readBuf := p.backBuf[:frameBytes]
		p.frameMu.Unlock()

		// Watchdog: if decoding stalls for >1.2s while playing, flip to StateLoading
		// so the user sees "در حال آماده سازی..." instead of a silent frozen frame.
		var stallTimer *time.Timer
		var stalledFlag bool
		var readDone bool
		if firstFrame {
			stallTimer = time.AfterFunc(2500*time.Millisecond, func() {
				p.mu.Lock()
				if !readDone && p.sessionGen == gen && p.state == StatePlaying && ctx.Err() == nil {
					p.state = StateLoading
					stalledFlag = true
					p.mu.Unlock()
					p.notifyState()
					return
				}
				p.mu.Unlock()
			})
		}

		_, rErr := io.ReadFull(stdout, readBuf)
		if stallTimer != nil {
			stallTimer.Stop()
		}
		if rErr != nil {
			p.mu.Lock()
			readDone = true
			p.mu.Unlock()
			break
		}

		if !firstFrame {
			firstFrame = true
			wallStart = time.Now()
			pausedDur = 0
			p.mu.Lock()
			if p.sessionGen == gen && p.state == StateLoading {
				p.state = StatePlaying
			}
			p.mu.Unlock()
			p.notifyState()
		} else {
			p.mu.Lock()
			readDone = true
			wasStalled := stalledFlag && p.sessionGen == gen && p.state == StateLoading
			if wasStalled {
				p.state = StatePlaying
				wallStart = time.Now().Add(-time.Duration(float64(frameIdx)/fps/speed*float64(time.Second)))
				pausedDur = 0
			}
			p.mu.Unlock()
			if wasStalled {
				p.notifyState()
			}
		}

		framePTS := seekSec + float64(frameIdx)*speed/fps
		frameIdx++

		var clockSec float64
		if hasAudio && wo != nil {
			clockSec = seekSec + wo.PlayedSeconds()*speed
		} else {
			clockSec = seekSec + (time.Since(wallStart)-pausedDur).Seconds()*speed
		}

		// Sync video frame against audio/wall clock.
		lead := (framePTS - clockSec) / speed
		if lead > 0.004 && lead < 0.75 {
			time.Sleep(time.Duration(lead * float64(time.Second)))
		} else if lead < -0.12 {
			// Drop late frame without uploading to GPU to catch up quickly.
			continue
		}

		p.mu.Lock()
		if p.sessionGen == gen {
			p.position = framePTS
			if frameIdx%6 == 1 {
				r, g, b := sampleBorderGlow(readBuf, targetW, targetH)
				p.glowR = p.glowR*0.85 + r*0.15
				p.glowG = p.glowG*0.85 + g*0.15
				p.glowB = p.glowB*0.85 + b*0.15
			}
		}
		p.mu.Unlock()

		// Swap front/back buffers.
		p.frameMu.Lock()
		p.frontBuf, p.backBuf = readBuf, p.frontBuf
		p.frameW = targetW
		p.frameH = targetH
		p.frameSeq++
		p.frameMu.Unlock()

		if p.onFrame != nil {
			p.onFrame(targetW, targetH, nil)
		}
	}

	waitErr := cmd.Wait()
	if ln != nil {
		_ = ln.Close()
	}
	closeAllSubListeners()
	audioWG.Wait()
	subWG.Wait()

	if wo != nil {
		wo.Close()
	}

	p.mu.Lock()
	if p.sessionGen == gen {
		if p.waveOut == wo {
			p.waveOut = nil
		}
		if ctx.Err() == nil {
			if !firstFrame && waitErr != nil {
				msg := strings.TrimSpace(stderrBuf.String())
				if strings.Contains(msg, "503") {
					msg = "HTTP 503: Turn off VPN to stream from Iran CDN."
				} else if msg == "" {
					msg = waitErr.Error()
				}
				p.state = StateError
				p.errorMsg = msg
			} else if firstFrame {
				// Guard against premature EOF when the CDN/proxy dropped before the end of the file.
				if info.Duration > 15 && p.position < info.Duration-10 {
					msg := strings.TrimSpace(stderrBuf.String())
					if strings.Contains(msg, "503") {
						msg = "HTTP 503: Turn off VPN to stream from Iran CDN."
					} else if msg == "" {
						msg = "اتصال پخش قطع شد — روی تلاش مجدد کلیک کنید"
					}
					p.state = StateError
					p.errorMsg = msg
				} else {
					p.state = StateEnded
				}
			}
		}
	}
	p.mu.Unlock()
	p.notifyState()
}

func (p *Player) failSession(gen uint64, err error) {
	p.mu.Lock()
	if p.sessionGen == gen {
		p.state = StateError
		p.errorMsg = err.Error()
	}
	p.mu.Unlock()
	p.notifyState()
}

func (p *Player) notifyState() {
	if p.onState != nil {
		p.onState()
	}
}

func computeScaledDims(srcW, srcH, maxW int) (int, int) {
	if srcW <= 0 || srcH <= 0 {
		return 1280, 720
	}
	w, h := srcW, srcH
	if w > maxW {
		h = (h * maxW) / w
		w = maxW
	}
	// Ensure even dimensions >= 2
	w &^= 1
	h &^= 1
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	return w, h
}

func sampleBorderGlow(bgra []byte, w, h int) (float32, float32, float32) {
	if len(bgra) < w*h*4 || w < 16 || h < 16 {
		return 0.59, 0.95, 0.03
	}
	var sumR, sumG, sumB float64
	count := 0
	for i := 0; i < 8; i++ {
		x := (w * (i + 1)) / 9
		for _, y := range []int{4, h - 5} {
			off := (y*w + x) * 4
			sumB += float64(bgra[off])
			sumG += float64(bgra[off+1])
			sumR += float64(bgra[off+2])
			count++
		}
	}
	if count == 0 {
		return 0.59, 0.95, 0.03
	}
	r := float32(sumR / float64(count) / 255.0)
	g := float32(sumG / float64(count) / 255.0)
	b := float32(sumB / float64(count) / 255.0)
	// Lift very dark cinema frames slightly with signature emerald/cyan tint so glow stays visible.
	if r+g+b < 0.25 {
		return 0.35, 0.72, 0.45
	}
	return r, g, b
}
