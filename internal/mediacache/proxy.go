package mediacache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"watchit/internal/scraper"
)

const (
	streamSliceBytes  = 32 << 10         // 32 KiB immediate flush slices for zero-delay playback
	streamIdleTimeout = 15 * time.Second // Per-read idle watchdog for stalled/half-open CDN sockets
	streamMaxRetries  = 5
	bgMaxRetries      = 2
	minPlaybackBytes  = 128 << 10 // 128 KiB served before marking a request as active playback
	defaultAheadBytes = 24 << 20  // +24 MiB focused read-ahead strictly ahead of playhead
)

var streamBackoffs = []time.Duration{
	400 * time.Millisecond,
	800 * time.Millisecond,
	1200 * time.Millisecond,
	2000 * time.Millisecond,
	3000 * time.Millisecond,
}

// DefaultHTTPClient returns an HTTP client tuned for progressive range streaming.
// It intentionally avoids a global Client.Timeout so long streams and pause-to-buffer never drop.
func DefaultHTTPClient() *http.Client {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DisableCompression:    true,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
	}
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects (%d)", len(via))
			}
			if len(via) > 0 {
				if ua := via[0].Header.Get("User-Agent"); ua != "" && req.Header.Get("User-Agent") == "" {
					req.Header.Set("User-Agent", ua)
				}
				if rng := via[0].Header.Get("Range"); rng != "" && req.Header.Get("Range") == "" {
					req.Header.Set("Range", rng)
				}
			}
			return nil
		},
	}
}

// Proxy relays a single media URL over 127.0.0.1 using Go's native TLS stack.
// On cache misses it streams bytes progressively in 32 KiB slices with zero chunk-wait latency,
// opportunistically saves aligned 256 KiB chunks to disk, and runs 1 focused background
// read-ahead worker (+24 MiB ahead of playhead) that disables itself if the CDN throttles.
type Proxy struct {
	mgr       *Manager
	targetURL string
	routePath string
	localURL  string
	ln        net.Listener
	server    *http.Server
	client    *http.Client
	ownClient bool

	ctx       context.Context
	cancel    context.CancelFunc
	stopWatch func() bool
	closeOnce sync.Once
	workerWG  sync.WaitGroup

	probeMu sync.Mutex
	probed  bool

	mu                sync.Mutex
	passthrough       bool
	entry             *cacheEntry
	totalSize         int64
	contentType       string
	etag              string
	lastModified      string
	numChunks         int
	playbackActive    bool
	playheadChunk     int
	activeStreamChunk int // -1 when no player HTTP stream is actively downloading upstream
	bgDisabled        bool
	consecBGNetErrors int
	readAheadChunks   int
	cooldown          map[int]time.Time
	notifyCh          chan struct{}
	workerStarted     bool
}

// StartProxy starts a local loopback proxy for targetURL.
// Passing mgr == nil runs in direct pass-through mode (Go TLS proxy only).
func StartProxy(parentCtx context.Context, mgr *Manager, targetURL string, client *http.Client) (*Proxy, error) {
	if _, err := url.ParseRequestURI(targetURL); err != nil {
		return nil, fmt.Errorf("invalid media url: %w", err)
	}
	ownClient := false
	if client == nil {
		client = DefaultHTTPClient()
		ownClient = true
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		if ownClient {
			if tr, ok := client.Transport.(*http.Transport); ok {
				tr.CloseIdleConnections()
			}
		}
		return nil, fmt.Errorf("media proxy listen: %w", err)
	}

	var randBuf [12]byte
	if _, err := rand.Read(randBuf[:]); err != nil {
		_ = ln.Close()
		if ownClient {
			if tr, ok := client.Transport.(*http.Transport); ok {
				tr.CloseIdleConnections()
			}
		}
		return nil, fmt.Errorf("media proxy token: %w", err)
	}

	ext := ""
	if u, parseErr := url.Parse(targetURL); parseErr == nil {
		e := path.Ext(u.Path)
		if len(e) > 1 && len(e) <= 8 && !strings.ContainsAny(e, "/\\?&") {
			ext = e
		}
	}
	routePath := "/" + hex.EncodeToString(randBuf[:]) + ext

	baseCtx := parentCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(baseCtx)

	readAhead := int(defaultAheadBytes / ChunkSize) // 96 chunks = 24 MiB
	if mgr != nil {
		halfLimitChunks := int((mgr.LimitBytes() / ChunkSize) / 2)
		if halfLimitChunks < 16 {
			readAhead = 16
		} else if halfLimitChunks < readAhead {
			readAhead = halfLimitChunks
		}
	}

	p := &Proxy{
		mgr:               mgr,
		targetURL:         targetURL,
		routePath:         routePath,
		localURL:          "http://" + ln.Addr().String() + routePath,
		ln:                ln,
		client:            client,
		ownClient:         ownClient,
		ctx:               ctx,
		cancel:            cancel,
		activeStreamChunk: -1,
		readAheadChunks:   readAhead,
		cooldown:          make(map[int]time.Time),
		notifyCh:          make(chan struct{}),
		passthrough:       mgr == nil,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", p.serve)
	p.server = &http.Server{Handler: mux}

	if parentCtx != nil {
		p.stopWatch = context.AfterFunc(parentCtx, func() {
			p.Close()
		})
	}

	go func() {
		_ = p.server.Serve(ln)
	}()

	return p, nil
}

// URL returns the local loopback URL for ffmpeg / ExoPlayer.
func (p *Proxy) URL() string {
	return p.localURL
}

// ActiveWorkers returns max concurrent upstream connections (2 with background read-ahead, 1 if throttled, 0 in passthrough).
func (p *Proxy) ActiveWorkers() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.passthrough {
		return 0
	}
	if p.bgDisabled {
		return 1
	}
	return 2
}

// BufferedFraction returns the contiguous cached frontier ahead of the active playhead as a fraction in [0, 1].
// Returns 0 until an actual playback stream (not a header/EOF probe) is active.
func (p *Proxy) BufferedFraction() float64 {
	p.mu.Lock()
	if p.passthrough || !p.playbackActive || p.mgr == nil || p.entry == nil || p.totalSize <= 0 {
		p.mu.Unlock()
		return 0
	}
	mgr := p.mgr
	entry := p.entry
	total := p.totalSize
	cur := p.playheadChunk
	p.mu.Unlock()

	endByte := mgr.contiguousCachedEnd(entry, cur)
	if endByte <= int64(cur)*ChunkSize {
		return 0
	}
	frac := float64(endByte) / float64(total)
	if frac < 0 {
		return 0
	}
	if frac > 1 {
		return 1
	}
	return frac
}

// Close cancels the background read-ahead worker, shuts down the loopback server, and releases the cache entry.
func (p *Proxy) Close() {
	p.closeOnce.Do(func() {
		if p.stopWatch != nil {
			p.stopWatch()
		}
		p.cancel()
		p.broadcast()
		if p.server != nil {
			_ = p.server.Close()
		}
		if p.ln != nil {
			_ = p.ln.Close()
		}
		p.workerWG.Wait()

		p.mu.Lock()
		entry := p.entry
		p.entry = nil
		p.mu.Unlock()
		if p.mgr != nil && entry != nil {
			p.mgr.releaseEntry(entry)
		}
		if p.ownClient {
			if tr, ok := p.client.Transport.(*http.Transport); ok {
				tr.CloseIdleConnections()
			}
		}
	})
}

func (p *Proxy) broadcast() {
	p.mu.Lock()
	ch := p.notifyCh
	p.notifyCh = make(chan struct{})
	p.mu.Unlock()
	close(ch)
}

func (p *Proxy) waitNotify(ctx context.Context) bool {
	p.mu.Lock()
	ch := p.notifyCh
	p.mu.Unlock()
	select {
	case <-ctx.Done():
		return false
	case <-ch:
		return true
	}
}

func (p *Proxy) disableBackground() {
	p.mu.Lock()
	changed := !p.bgDisabled
	p.bgDisabled = true
	p.mu.Unlock()
	if changed {
		p.broadcast()
	}
}

func (p *Proxy) ensureProbed(reqCtx context.Context) {
	if p.mgr == nil {
		return
	}
	p.probeMu.Lock()
	defer p.probeMu.Unlock()
	if p.probed {
		return
	}
	p.probed = true

	// Use GET with Range: bytes=0-0 because many movie CDNs mishandle HEAD or omit Accept-Ranges.
	probeReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, p.targetURL, nil)
	if err != nil {
		p.setPassthrough()
		return
	}
	probeReq.Header.Set("User-Agent", scraper.UserAgent)
	probeReq.Header.Set("Range", "bytes=0-0")

	resp, err := p.client.Do(probeReq)
	if err != nil {
		p.setPassthrough()
		return
	}
	_, _ = io.CopyN(io.Discard, resp.Body, 4)
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent {
		p.setPassthrough()
		return
	}
	totalSize, ok := parseTotalSizeFromContentRange(resp.Header.Get("Content-Range"))
	if !ok || totalSize <= 0 {
		p.setPassthrough()
		return
	}

	ct := resp.Header.Get("Content-Type")
	etag := resp.Header.Get("ETag")
	lastMod := resp.Header.Get("Last-Modified")

	entry, err := p.mgr.acquireEntry(p.targetURL, totalSize, ct, etag, lastMod)
	if err != nil {
		p.setPassthrough()
		return
	}

	numChunks := int((totalSize + ChunkSize - 1) / ChunkSize)
	p.mu.Lock()
	p.entry = entry
	p.totalSize = totalSize
	p.contentType = ct
	p.etag = etag
	p.lastModified = lastMod
	p.numChunks = numChunks
	p.passthrough = false
	shouldStart := !p.workerStarted
	p.workerStarted = true
	p.mu.Unlock()

	if shouldStart {
		p.workerWG.Add(1)
		go p.readAheadLoop()
	}
}

func (p *Proxy) setPassthrough() {
	p.mu.Lock()
	p.passthrough = true
	p.mu.Unlock()
}

func (p *Proxy) recordPlaybackProgress(pos, start, end, totalSize, bytesServed int64) {
	isSmallProbe := (end - start + 1) <= 2*ChunkSize
	isEOFProbe := totalSize > 4*ChunkSize && start >= totalSize-4*ChunkSize && bytesServed < 2*ChunkSize
	if isSmallProbe || isEOFProbe || bytesServed < minPlaybackBytes {
		return
	}
	chunkIdx := int(pos / ChunkSize)
	p.mu.Lock()
	if chunkIdx < 0 {
		chunkIdx = 0
	}
	if p.numChunks > 0 && chunkIdx >= p.numChunks {
		chunkIdx = p.numChunks - 1
	}
	changed := !p.playbackActive || chunkIdx != p.playheadChunk
	p.playbackActive = true
	p.playheadChunk = chunkIdx
	entry := p.entry
	winMin := chunkIdx - 4
	if winMin < 0 {
		winMin = 0
	}
	winMax := minInt(p.numChunks-1, chunkIdx+p.readAheadChunks)
	p.mu.Unlock()

	if p.mgr != nil && entry != nil {
		p.mgr.setProtectedWindow(entry, winMin, winMax)
	}
	if changed {
		p.broadcast()
	}
}

func (p *Proxy) setActiveStreamChunk(chunkIdx int) {
	p.mu.Lock()
	p.activeStreamChunk = chunkIdx
	p.mu.Unlock()
}

func (p *Proxy) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != p.routePath {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	reqCtx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(p.ctx, cancel)
	defer stop()

	p.ensureProbed(reqCtx)

	p.mu.Lock()
	isPass := p.passthrough
	entry := p.entry
	totalSize := p.totalSize
	ct := p.contentType
	etag := p.etag
	lastMod := p.lastModified
	p.mu.Unlock()

	if isPass {
		p.servePassthrough(reqCtx, w, r)
		return
	}

	start := int64(0)
	end := totalSize - 1
	statusCode := http.StatusOK

	if rngHdr := strings.TrimSpace(r.Header.Get("Range")); rngHdr != "" {
		s, e, ok := parseByteRange(rngHdr, totalSize)
		if !ok {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", totalSize))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		start = s
		end = e
		statusCode = http.StatusPartialContent
	}

	dst := w.Header()
	if ct != "" {
		dst.Set("Content-Type", ct)
	}
	if etag != "" {
		dst.Set("ETag", etag)
	}
	if lastMod != "" {
		dst.Set("Last-Modified", lastMod)
	}
	dst.Set("Accept-Ranges", "bytes")
	dst.Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	if statusCode == http.StatusPartialContent {
		dst.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, totalSize))
	}

	w.WriteHeader(statusCode)
	if r.Method == http.MethodHead {
		return
	}

	flusher, _ := w.(http.Flusher)
	pos := start
	bytesServed := int64(0)

	for pos <= end {
		if reqCtx.Err() != nil {
			return
		}
		chunkIdx := int(pos / ChunkSize)
		if data, ok := p.mgr.readChunk(entry, chunkIdx); ok {
			chunkStart := int64(chunkIdx) * ChunkSize
			off := pos - chunkStart
			if off < 0 || off >= int64(len(data)) {
				return
			}
			avail := int64(len(data)) - off
			want := end - pos + 1
			if avail > want {
				avail = want
			}
			n, wErr := w.Write(data[off : off+avail])
			if flusher != nil {
				flusher.Flush()
			}
			if wErr != nil {
				return
			}
			posBefore := pos
			pos += int64(n)
			bytesServed += int64(n)
			p.recordPlaybackProgress(posBefore, start, end, totalSize, bytesServed)
			continue
		}

		// Cache miss: stream progressively from upstream with zero chunk-wait latency.
		if err := p.streamUpstreamRange(reqCtx, entry, totalSize, w, flusher, &pos, start, end, &bytesServed); err != nil {
			return
		}
	}
}

func (p *Proxy) streamUpstreamRange(
	reqCtx context.Context,
	entry *cacheEntry,
	totalSize int64,
	w http.ResponseWriter,
	flusher http.Flusher,
	posPtr *int64,
	reqStart, reqEnd int64,
	bytesServedPtr *int64,
) error {
	defer p.setActiveStreamChunk(-1)

	sliceBuf := make([]byte, streamSliceBytes)
	chunkBuf := make([]byte, 0, ChunkSize)
	collectingChunk := -1

	var lastErr error
	for attempt := 0; attempt < streamMaxRetries; attempt++ {
		if reqCtx.Err() != nil {
			return reqCtx.Err()
		}
		curPos := *posPtr
		if curPos > reqEnd {
			return nil
		}

		p.setActiveStreamChunk(int(curPos / ChunkSize))

		attemptCtx, attemptCancel := context.WithCancel(reqCtx)
		upReq, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, p.targetURL, nil)
		if err != nil {
			attemptCancel()
			return err
		}
		upReq.Header.Set("User-Agent", scraper.UserAgent)
		upReq.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", curPos, reqEnd))

		resp, err := p.client.Do(upReq)
		if err != nil {
			attemptCancel()
			lastErr = err
			if reqCtx.Err() != nil {
				return reqCtx.Err()
			}
			p.disableBackground()
			sleepCtx(reqCtx, streamBackoff(attempt))
			continue
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == 509 {
			_ = resp.Body.Close()
			attemptCancel()
			lastErr = fmt.Errorf("upstream HTTP %d", resp.StatusCode)
			p.disableBackground()
			sleepCtx(reqCtx, streamBackoff(attempt))
			continue
		}
		if resp.StatusCode == http.StatusOK && curPos > 0 {
			_ = resp.Body.Close()
			attemptCancel()
			return fmt.Errorf("upstream ignored Range header (HTTP 200) at offset %d", curPos)
		}
		if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			attemptCancel()
			return fmt.Errorf("upstream HTTP %d", resp.StatusCode)
		}

		// Reset aligned chunk assembly for the new upstream response.
		chunkBuf = chunkBuf[:0]
		collectingChunk = -1
		if curPos%ChunkSize == 0 {
			collectingChunk = int(curPos / ChunkSize)
		}

		idleTimer := time.AfterFunc(streamIdleTimeout, attemptCancel)
		madeProgress := false
		shouldSwitchToCache := false

		for *posPtr <= reqEnd {
			want := reqEnd - *posPtr + 1
			readLen := int64(len(sliceBuf))
			if want < readLen {
				readLen = want
			}
			// Cap reads to the next chunk boundary so we switch cleanly to SSD cache if already fetched.
			remInChunk := ChunkSize - (*posPtr % ChunkSize)
			if remInChunk < readLen {
				readLen = remInChunk
			}

			n, rErr := resp.Body.Read(sliceBuf[:readLen])
			if n > 0 {
				idleTimer.Reset(streamIdleTimeout)
				madeProgress = true

				chunkData := sliceBuf[:n]
				posBefore := *posPtr
				nextPos := posBefore + int64(n)
				nextServed := *bytesServedPtr + int64(n)

				// Accumulate aligned full 256 KiB chunk (or final partial chunk) for disk cache
				// and record playback progress BEFORE flushing bytes so callers observing EOF
				// immediately see the committed chunk and updated playhead.
				if collectingChunk >= 0 && int(posBefore/ChunkSize) == collectingChunk {
					chunkBuf = append(chunkBuf, chunkData...)
					expected := expectedChunkLen(collectingChunk, totalSize)
					if len(chunkBuf) == expected {
						_ = p.mgr.writeChunk(entry, collectingChunk, chunkBuf)
						chunkBuf = chunkBuf[:0]
						collectingChunk++
					}
				} else if nextPos%ChunkSize == 0 {
					chunkBuf = chunkBuf[:0]
					collectingChunk = int(nextPos / ChunkSize)
				}

				p.recordPlaybackProgress(posBefore, reqStart, reqEnd, totalSize, nextServed)
				p.setActiveStreamChunk(int(nextPos / ChunkSize))

				wn, wErr := w.Write(chunkData)
				if flusher != nil {
					flusher.Flush()
				}
				if wErr != nil {
					idleTimer.Stop()
					_ = resp.Body.Close()
					attemptCancel()
					return wErr
				}

				*posPtr += int64(wn)
				*bytesServedPtr += int64(wn)

				// If crossing onto a chunk already on disk, return so serve() reads from SSD.
				if *posPtr <= reqEnd && *posPtr%ChunkSize == 0 && p.mgr.hasChunk(entry, int(*posPtr/ChunkSize)) {
					shouldSwitchToCache = true
					break
				}
			}

			if rErr != nil {
				if rErr == io.EOF && *posPtr > reqEnd {
					idleTimer.Stop()
					_ = resp.Body.Close()
					attemptCancel()
					return nil
				}
				lastErr = rErr
				break
			}
		}

		idleTimer.Stop()
		_ = resp.Body.Close()
		attemptCancel()

		if shouldSwitchToCache || *posPtr > reqEnd {
			return nil
		}
		if reqCtx.Err() != nil {
			return reqCtx.Err()
		}
		if madeProgress {
			// Reset retry budget after forward progress so long streams survive transient resets.
			attempt = -1
		}
		p.disableBackground()
		sleepCtx(reqCtx, streamBackoff(attempt))
	}
	return lastErr
}

func (p *Proxy) servePassthrough(reqCtx context.Context, w http.ResponseWriter, r *http.Request) {
	upReq, err := http.NewRequestWithContext(reqCtx, r.Method, p.targetURL, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	upReq.Header.Set("User-Agent", scraper.UserAgent)
	for _, h := range []string{"Range", "If-Range", "Accept"} {
		if v := r.Header.Get(h); v != "" {
			upReq.Header.Set(h, v)
		}
	}

	resp, err := p.client.Do(upReq)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	dst := w.Header()
	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if v := resp.Header.Get(h); v != "" {
			dst.Set(h, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

// readAheadLoop runs a single focused background worker filling [+1 .. +readAheadChunks] ahead of playhead.
// It yields gracefully to the active stream and disables itself if the CDN throttles.
func (p *Proxy) readAheadLoop() {
	defer p.workerWG.Done()
	for {
		if p.ctx.Err() != nil {
			return
		}
		idx, entry := p.nextReadAheadChunk()
		if idx < 0 {
			if !p.waitNotify(p.ctx) {
				return
			}
			continue
		}
		err := p.fetchBGChunk(entry, idx)
		if err != nil {
			p.mu.Lock()
			p.cooldown[idx] = time.Now().Add(3 * time.Second)
			p.mu.Unlock()
		} else {
			p.mu.Lock()
			delete(p.cooldown, idx)
			p.consecBGNetErrors = 0
			p.mu.Unlock()
		}
	}
}

func (p *Proxy) nextReadAheadChunk() (int, *cacheEntry) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.passthrough || p.bgDisabled || !p.playbackActive || p.entry == nil || p.numChunks <= 0 {
		return -1, nil
	}
	start := p.playheadChunk + 1
	if start < 0 {
		start = 0
	}
	end := minInt(p.numChunks-1, p.playheadChunk+p.readAheadChunks)
	now := time.Now()
	for idx := start; idx <= end; idx++ {
		// Never duplicate the chunk the player's primary stream is currently downloading.
		if p.activeStreamChunk >= 0 && (idx == p.activeStreamChunk || idx == p.activeStreamChunk+1) {
			continue
		}
		if until, cooling := p.cooldown[idx]; cooling && now.Before(until) {
			continue
		}
		if p.mgr.hasChunk(p.entry, idx) {
			continue
		}
		return idx, p.entry
	}
	return -1, nil
}

func (p *Proxy) fetchBGChunk(entry *cacheEntry, idx int) error {
	p.mu.Lock()
	totalSize := p.totalSize
	p.mu.Unlock()

	start := int64(idx) * ChunkSize
	if start >= totalSize {
		return io.EOF
	}
	expLen := expectedChunkLen(idx, totalSize)
	end := start + int64(expLen) - 1

	var lastErr error
	for attempt := 0; attempt < bgMaxRetries; attempt++ {
		if p.ctx.Err() != nil {
			return p.ctx.Err()
		}
		p.mu.Lock()
		disabled := p.bgDisabled
		p.mu.Unlock()
		if disabled {
			return fmt.Errorf("background read-ahead disabled")
		}

		attemptCtx, attemptCancel := context.WithCancel(p.ctx)
		req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, p.targetURL, nil)
		if err != nil {
			attemptCancel()
			return err
		}
		req.Header.Set("User-Agent", scraper.UserAgent)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

		resp, err := p.client.Do(req)
		if err != nil {
			attemptCancel()
			lastErr = err
			if p.ctx.Err() != nil {
				return p.ctx.Err()
			}
			p.mu.Lock()
			p.consecBGNetErrors++
			shouldDisable := p.consecBGNetErrors >= 2
			p.mu.Unlock()
			if shouldDisable {
				p.disableBackground()
				return err
			}
			sleepCtx(p.ctx, 500*time.Millisecond)
			continue
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == 509 {
			_ = resp.Body.Close()
			attemptCancel()
			p.disableBackground()
			return fmt.Errorf("background HTTP %d", resp.StatusCode)
		}
		if resp.StatusCode != http.StatusPartialContent && !(resp.StatusCode == http.StatusOK && start == 0) {
			_ = resp.Body.Close()
			attemptCancel()
			return fmt.Errorf("background unexpected HTTP %d", resp.StatusCode)
		}

		buf := make([]byte, expLen)
		idleTimer := time.AfterFunc(streamIdleTimeout, attemptCancel)
		total := 0
		var rErr error
		for total < expLen {
			n, err := resp.Body.Read(buf[total:])
			if n > 0 {
				total += n
				idleTimer.Reset(streamIdleTimeout)
			}
			if err != nil {
				rErr = err
				break
			}
		}
		idleTimer.Stop()
		_ = resp.Body.Close()
		attemptCancel()

		if rErr != nil && rErr != io.EOF {
			lastErr = rErr
			continue
		}
		if total != expLen {
			lastErr = fmt.Errorf("short background chunk %d: got %d want %d", idx, total, expLen)
			continue
		}
		_ = p.mgr.writeChunk(entry, idx, buf[:total])
		return nil
	}
	return lastErr
}

func expectedChunkLen(idx int, totalSize int64) int {
	start := int64(idx) * ChunkSize
	rem := totalSize - start
	if rem < ChunkSize {
		return int(rem)
	}
	return int(ChunkSize)
}

func streamBackoff(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	if attempt >= len(streamBackoffs) {
		return streamBackoffs[len(streamBackoffs)-1]
	}
	return streamBackoffs[attempt]
}

func sleepCtx(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

func parseTotalSizeFromContentRange(cr string) (int64, bool) {
	cr = strings.TrimSpace(cr)
	if !strings.HasPrefix(strings.ToLower(cr), "bytes ") {
		return 0, false
	}
	slash := strings.LastIndexByte(cr, '/')
	if slash < 0 || slash+1 >= len(cr) {
		return 0, false
	}
	totalStr := strings.TrimSpace(cr[slash+1:])
	if totalStr == "*" {
		return 0, false
	}
	n, err := strconv.ParseInt(totalStr, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func parseByteRange(hdr string, totalSize int64) (start, end int64, ok bool) {
	if !strings.HasPrefix(strings.ToLower(hdr), "bytes=") || totalSize <= 0 {
		return 0, 0, false
	}
	spec := strings.TrimSpace(hdr[6:])
	if comma := strings.IndexByte(spec, ','); comma >= 0 {
		spec = strings.TrimSpace(spec[:comma])
	}
	dash := strings.IndexByte(spec, '-')
	if dash < 0 {
		return 0, 0, false
	}
	left := strings.TrimSpace(spec[:dash])
	right := strings.TrimSpace(spec[dash+1:])

	if left == "" && right == "" {
		return 0, 0, false
	}
	if left == "" {
		suf, err := strconv.ParseInt(right, 10, 64)
		if err != nil || suf <= 0 {
			return 0, 0, false
		}
		if suf >= totalSize {
			return 0, totalSize - 1, true
		}
		return totalSize - suf, totalSize - 1, true
	}

	s, err := strconv.ParseInt(left, 10, 64)
	if err != nil || s < 0 || s >= totalSize {
		return 0, 0, false
	}
	if right == "" {
		return s, totalSize - 1, true
	}
	e, err := strconv.ParseInt(right, 10, 64)
	if err != nil || e < s {
		return 0, 0, false
	}
	if e >= totalSize {
		e = totalSize - 1
	}
	return s, e, true
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
