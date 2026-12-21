//go:build windows || darwin

package player

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestFindFFmpegAndPlaySyntheticMedia(t *testing.T) {
	ff, fp, err := FindFFmpeg()
	if err != nil {
		t.Fatalf("FindFFmpeg failed: %v", err)
	}

	samplePath := filepath.Join(t.TempDir(), "sample.mkv")
	genCmd := exec.Command(
		ff, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=duration=1.2:size=320x180:rate=15",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=1.2",
		"-c:v", "libx264", "-preset", "ultrafast",
		"-c:a", "aac",
		"-y", samplePath,
	)
	hideCmdWindow(genCmd)
	if out, gErr := genCmd.CombinedOutput(); gErr != nil {
		t.Fatalf("generate test video failed: %v (%s)", gErr, string(out))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	info, err := Probe(ctx, fp, samplePath)
	if err != nil {
		t.Fatalf("Probe failed: %v", err)
	}
	if info.Width != 320 || info.Height != 180 || len(info.AudioTracks) != 1 || info.Duration < 0.8 {
		t.Fatalf("unexpected MediaInfo: %+v", info)
	}

	var frameCount atomic.Int32
	pl := New(func(w, h int, _ []byte) {
		if w == 320 && h == 180 {
			frameCount.Add(1)
		}
	}, nil)
	defer pl.Stop()

	pl.SetVolume(0.0) // silent test
	pl.Open(samplePath, "Synthetic Test")

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if frameCount.Load() >= 3 {
			break
		}
		snap := pl.Snapshot()
		if snap.State == StateError {
			t.Fatalf("player entered error state: %s", snap.ErrorMsg)
		}
		time.Sleep(25 * time.Millisecond)
	}
	if frameCount.Load() < 3 {
		t.Fatalf("expected >= 3 decoded frames, got %d (state=%+v)", frameCount.Load(), pl.Snapshot())
	}

	pl.Stop()
	snap := pl.Snapshot()
	if snap.State != StateIdle {
		t.Fatalf("expected StateIdle after Stop, got %v", snap.State)
	}
}

func TestSoftSubtitlesStreaming(t *testing.T) {
	ff, _, err := FindFFmpeg()
	if err != nil {
		t.Fatalf("FindFFmpeg failed: %v", err)
	}

	tmpDir := t.TempDir()
	srtPath := filepath.Join(tmpDir, "subs.srt")
	mkvPath := filepath.Join(tmpDir, "subbed.mkv")

	srtBody := "1\n00:00:00,050 --> 00:00:01,400\nسلام دنیای سینما\n\n2\n00:00:01,600 --> 00:00:03,400\nتست زیرنویس دوم\n"
	if err := os.WriteFile(srtPath, []byte(srtBody), 0o644); err != nil {
		t.Fatalf("write srt: %v", err)
	}

	genCmd := exec.Command(
		ff, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=duration=3.6:size=320x180:rate=15",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3.6",
		"-i", srtPath,
		"-c:v", "libx264", "-preset", "ultrafast",
		"-c:a", "aac",
		"-c:s", "srt",
		"-metadata:s:s:0", "language=fas",
		"-y", mkvPath,
	)
	hideCmdWindow(genCmd)
	if out, gErr := genCmd.CombinedOutput(); gErr != nil {
		t.Fatalf("generate subbed mkv failed: %v (%s)", gErr, string(out))
	}

	pl := New(nil, nil)
	defer pl.Stop()
	pl.SetVolume(0)
	pl.Open(mkvPath, "Soft Sub Test")

	var sawFirst bool
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		snap := pl.Snapshot()
		if snap.State == StateError {
			t.Fatalf("player error: %s", snap.ErrorMsg)
		}
		if len(snap.SubTracks) == 1 && snap.SubIndex == 0 && snap.ActiveSub == "سلام دنیای سینما" {
			sawFirst = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !sawFirst {
		t.Fatalf("did not observe first soft subtitle cue; snapshot=%+v", pl.Snapshot())
	}

	// Seek into second cue and verify offset adjustment works
	pl.Seek(1.8)
	var sawSecond bool
	deadline = time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		snap := pl.Snapshot()
		if snap.State == StateError {
			t.Fatalf("player error after seek: %s", snap.ErrorMsg)
		}
		if snap.ActiveSub == "تست زیرنویس دوم" {
			sawSecond = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !sawSecond {
		t.Fatalf("did not observe second soft subtitle cue after seek; snapshot=%+v", pl.Snapshot())
	}

	// OpenAt should start directly around the requested timestamp and deliver matching subtitle cue
	pl.OpenAt(mkvPath, "OpenAt Test", 1.8)
	var sawOpenAtCue bool
	deadline = time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		snap := pl.Snapshot()
		if snap.State == StateError {
			t.Fatalf("player error after OpenAt: %s", snap.ErrorMsg)
		}
		if snap.Position >= 1.5 && snap.ActiveSub == "تست زیرنویس دوم" {
			sawOpenAtCue = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !sawOpenAtCue {
		t.Fatalf("did not observe OpenAt position/subtitle cue; snapshot=%+v", pl.Snapshot())
	}
}

func TestMultiTrackSubtitlesSeekAndCache(t *testing.T) {
	ff, _, err := FindFFmpeg()
	if err != nil {
		t.Fatalf("FindFFmpeg failed: %v", err)
	}

	tmpDir := t.TempDir()
	s0 := filepath.Join(tmpDir, "fa1.srt")
	s1 := filepath.Join(tmpDir, "fa2.srt")
	s2 := filepath.Join(tmpDir, "en.srt")
	mkvPath := filepath.Join(tmpDir, "multi.mkv")

	writeSRT := func(p, early, mid, late string) {
		body := "1\n00:00:01,000 --> 00:00:03,500\n" + early + "\n\n" +
			"2\n00:00:05,000 --> 00:00:08,500\n" + mid + "\n\n" +
			"3\n00:00:09,000 --> 00:00:11,500\n" + late + "\n"
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatalf("write srt %s: %v", p, err)
		}
	}
	writeSRT(s0, "فارسی اول شروع", "فارسی اول میانی", "فارسی اول پایانی")
	writeSRT(s1, "فارسی دوم شروع", "فارسی دوم میانی", "فارسی دوم پایانی")
	writeSRT(s2, "English early", "English mid", "English late")

	genCmd := exec.Command(
		ff, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=duration=12:size=320x180:rate=15",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=12",
		"-i", s0, "-i", s1, "-i", s2,
		"-map", "0:v", "-map", "1:a", "-map", "2:s", "-map", "3:s", "-map", "4:s",
		"-c:v", "libx264", "-g", "60", "-preset", "ultrafast",
		"-c:a", "aac", "-c:s", "srt",
		"-metadata:s:s:0", "language=fas", "-metadata:s:s:0", "title=Persian 1",
		"-metadata:s:s:1", "language=fas", "-metadata:s:s:1", "title=Persian 2",
		"-metadata:s:s:2", "language=eng", "-metadata:s:s:2", "title=English",
		"-y", mkvPath,
	)
	hideCmdWindow(genCmd)
	if out, gErr := genCmd.CombinedOutput(); gErr != nil {
		t.Fatalf("generate multi-sub mkv failed: %v (%s)", gErr, string(out))
	}

	pl := New(nil, nil)
	defer func() {
		pl.Stop()
		pl.RemoveCachedURL(mkvPath)
	}()
	pl.SetVolume(0)
	// Open directly inside the crossing cue (5.0..8.5s) at 6.5s
	pl.OpenAt(mkvPath, "Multi Sub Test", 6.5)

	var sawMid bool
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		snap := pl.Snapshot()
		if snap.State == StateError {
			t.Fatalf("player error: %s", snap.ErrorMsg)
		}
		if len(snap.SubTracks) == 3 && snap.SubIndex == 0 && snap.ActiveSub == "فارسی اول میانی" {
			sawMid = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !sawMid {
		t.Fatalf("expected 3 tracks and crossing cue 'فارسی اول میانی' at 6.5s; snap=%+v", pl.Snapshot())
	}

	pl.mu.Lock()
	genBefore := pl.sessionGen
	pl.mu.Unlock()

	// Switch to Persian 2 — must be instant (no FFmpeg restart)
	pl.SetSubtitleTrack(1)
	var sawFa2 bool
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap := pl.Snapshot()
		if snap.SubIndex == 1 && (snap.ActiveSub == "فارسی دوم میانی" || snap.ActiveSub == "فارسی دوم پایانی") {
			sawFa2 = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !sawFa2 {
		t.Fatalf("expected instant switch to Persian 2; snap=%+v", pl.Snapshot())
	}

	// Switch to English — must also be instant (same sessionGen)
	pl.SetSubtitleTrack(2)
	var sawEn bool
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap := pl.Snapshot()
		if snap.SubIndex == 2 && (snap.ActiveSub == "English mid" || snap.ActiveSub == "English late") {
			sawEn = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !sawEn {
		t.Fatalf("expected instant switch to English; snap=%+v", pl.Snapshot())
	}

	pl.mu.Lock()
	genAfter := pl.sessionGen
	pl.mu.Unlock()
	if genAfter != genBefore {
		t.Fatalf("expected zero FFmpeg restart on text sub switch, sessionGen %d -> %d", genBefore, genAfter)
	}

	// Stop should flush the tiny JSON subtitle cache file to disk
	pl.Stop()
	cachePath := subCachePath(subCacheDir(pl.cacheMgr), mkvPath)
	st, err := os.Stat(cachePath)
	if err != nil {
		t.Fatalf("expected subtitle cache file at %s: %v", cachePath, err)
	}
	if st.Size() == 0 || st.Size() > 64*1024 {
		t.Fatalf("unexpected subtitle cache size: %d bytes", st.Size())
	}
}
