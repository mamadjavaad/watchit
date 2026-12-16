//go:build windows

package player

import (
	"context"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"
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
	genCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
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
