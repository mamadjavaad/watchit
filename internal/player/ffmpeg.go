//go:build windows || darwin

package player

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"watchit/internal/scraper"
)

// Track describes an audio or subtitle stream discovered by ffprobe.
type Track struct {
	StreamIndex   int
	RelativeIndex int
	Codec         string
	Language      string
	Title         string
	Default       bool
	Forced        bool
}

// MediaInfo describes probed media properties.
type MediaInfo struct {
	Duration    float64
	Width       int
	Height      int
	FPS         float64
	AudioTracks []Track
	SubTracks   []Track
}

// FindFFmpeg locates ffmpeg and ffprobe binaries on Windows or macOS.
func FindFFmpeg() (ffmpegPath, ffprobePath string, err error) {
	ffName := "ffmpeg"
	fpName := "ffprobe"
	if runtime.GOOS == "windows" {
		ffName = "ffmpeg.exe"
		fpName = "ffprobe.exe"
	}

	var searchDirs []string
	if exe, exeErr := os.Executable(); exeErr == nil {
		exeDir := filepath.Dir(exe)
		searchDirs = append(searchDirs, exeDir)
		if runtime.GOOS != "windows" {
			searchDirs = append(searchDirs, filepath.Join(exeDir, "..", "Resources"))
		}
	}
	if wd, wdErr := os.Getwd(); wdErr == nil {
		searchDirs = append(searchDirs, wd, filepath.Join(wd, "bin"))
	}
	if runtime.GOOS == "windows" {
		searchDirs = append(searchDirs,
			`D:\MC INSTALL\ffmpeg-9.0-essentials_build\bin`,
			`C:\ffmpeg\bin`,
			`C:\Program Files\ffmpeg\bin`,
		)
	} else {
		searchDirs = append(searchDirs,
			"/opt/homebrew/bin",
			"/usr/local/bin",
			"/opt/local/bin",
		)
	}

	for _, dir := range searchDirs {
		ff := filepath.Join(dir, ffName)
		fp := filepath.Join(dir, fpName)
		if fileExists(ff) && fileExists(fp) {
			return ff, fp, nil
		}
	}

	if ff, ffErr := exec.LookPath(ffName); ffErr == nil {
		if fp, fpErr := exec.LookPath(fpName); fpErr == nil {
			return ff, fp, nil
		}
	}

	return "", "", fmt.Errorf("%s and %s were not found in PATH or standard folders", ffName, fpName)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

type ffprobeOutput struct {
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
	Streams []struct {
		Index        int               `json:"index"`
		CodecType    string            `json:"codec_type"`
		CodecName    string            `json:"codec_name"`
		Width        int               `json:"width"`
		Height       int               `json:"height"`
		AvgFrameRate string            `json:"avg_frame_rate"`
		RFrameRate   string            `json:"r_frame_rate"`
		Tags         map[string]string `json:"tags"`
		Disposition  struct {
			Default int `json:"default"`
			Forced  int `json:"forced"`
		} `json:"disposition"`
	} `json:"streams"`
}

// Probe inspects stream metadata, duration, FPS, and audio/subtitle tracks via ffprobe.
func Probe(ctx context.Context, ffprobePath, mediaURL string) (*MediaInfo, error) {
	probeURL := mediaURL
	if needsLocalTLSProxy(mediaURL) && !isLoopbackURL(mediaURL) {
		proxy, err := startMediaProxy(ctx, mediaURL)
		if err != nil {
			return nil, fmt.Errorf("start local media proxy: %w", err)
		}
		defer proxy.Close()
		probeURL = proxy.URL()
	}

	args := []string{
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
	}
	if isHTTPURL(probeURL) {
		args = append(args, "-user_agent", scraper.UserAgent)
	}
	args = append(args, probeURL)

	cmd := exec.CommandContext(ctx, ffprobePath, args...)
	hideCmdWindow(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(msg, "503") || strings.Contains(msg, "Server returned 5XX") {
			return nil, fmt.Errorf("HTTP 503 from media server — turn off VPN to stream from Iran CDN (%s)", msg)
		}
		if msg != "" {
			return nil, fmt.Errorf("ffprobe failed: %s", msg)
		}
		return nil, fmt.Errorf("ffprobe failed: %w", err)
	}

	var parsed ffprobeOutput
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return nil, fmt.Errorf("decode ffprobe json: %w", err)
	}

	info := &MediaInfo{FPS: 24.0}
	if d, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil && d > 0 {
		info.Duration = d
	}

	audioIdx := 0
	subIdx := 0
	for _, s := range parsed.Streams {
		switch s.CodecType {
		case "video":
			if info.Width == 0 && s.Width > 0 && s.Height > 0 {
				info.Width = s.Width
				info.Height = s.Height
				if fps := parseFrameRate(s.AvgFrameRate); fps > 1 && fps <= 120 {
					info.FPS = fps
				} else if fps := parseFrameRate(s.RFrameRate); fps > 1 && fps <= 120 {
					info.FPS = fps
				}
			}
		case "audio":
			lang := tagCI(s.Tags, "language")
			title := tagCI(s.Tags, "title")
			info.AudioTracks = append(info.AudioTracks, Track{
				StreamIndex:   s.Index,
				RelativeIndex: audioIdx,
				Codec:         s.CodecName,
				Language:      lang,
				Title:         title,
				Default:       s.Disposition.Default != 0,
				Forced:        s.Disposition.Forced != 0,
			})
			audioIdx++
		case "subtitle":
			info.SubTracks = append(info.SubTracks, Track{
				StreamIndex:   s.Index,
				RelativeIndex: subIdx,
				Codec:         s.CodecName,
				Language:      tagCI(s.Tags, "language"),
				Title:         tagCI(s.Tags, "title"),
				Default:       s.Disposition.Default != 0,
				Forced:        s.Disposition.Forced != 0,
			})
			subIdx++
		}
	}

	if info.Width == 0 || info.Height == 0 {
		return nil, fmt.Errorf("no video stream found in %s", mediaURL)
	}
	return info, nil
}

func parseFrameRate(expr string) float64 {
	if expr == "" || expr == "0/0" {
		return 0
	}
	parts := strings.Split(expr, "/")
	if len(parts) == 1 {
		v, _ := strconv.ParseFloat(parts[0], 64)
		return v
	}
	num, err1 := strconv.ParseFloat(parts[0], 64)
	den, err2 := strconv.ParseFloat(parts[1], 64)
	if err1 != nil || err2 != nil || den == 0 {
		return 0
	}
	return num / den
}

func tagCI(tags map[string]string, key string) string {
	if len(tags) == 0 {
		return ""
	}
	if v, ok := tags[key]; ok && v != "" {
		return v
	}
	for k, v := range tags {
		if strings.EqualFold(k, key) && v != "" {
			return v
		}
	}
	return ""
}

func isHTTPURL(u string) bool {
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}
