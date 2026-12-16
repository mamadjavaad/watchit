package player

import (
	"bufio"
	"html"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// SubtitleCue represents a single timed subtitle entry in media seconds.
type SubtitleCue struct {
	Start float64
	End   float64
	Text  string
}

var (
	reSubHTML = regexp.MustCompile(`(?s)<[^>]*>`)
	reSubASS  = regexp.MustCompile(`\{[^}]*\}`)
)

// IsBitmapSubCodec reports whether an FFmpeg subtitle codec is image-based rather than text.
func IsBitmapSubCodec(codec string) bool {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "hdmv_pgs_subtitle", "dvd_subtitle", "dvb_subtitle", "xsub", "pgssub":
		return true
	default:
		return false
	}
}

// PickDefaultSubTrack selects Persian subtitles by default if present, else the first subtitle track.
func PickDefaultSubTrack(tracks []Track) int {
	if len(tracks) == 0 {
		return -1
	}
	for i, trk := range tracks {
		lang := strings.ToLower(strings.TrimSpace(trk.Language))
		title := strings.ToLower(trk.Title)
		if lang == "fa" || lang == "fas" || lang == "per" ||
			strings.Contains(title, "persian") || strings.Contains(title, "farsi") || strings.Contains(trk.Title, "فارسی") {
			return i
		}
	}
	return 0
}

// CleanSubtitleText strips HTML/ASS formatting tags and normalizes newlines.
func CleanSubtitleText(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = reSubASS.ReplaceAllString(s, "")
	s = reSubHTML.ReplaceAllString(s, "")
	s = html.UnescapeString(s)

	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			out = append(out, ln)
		}
	}
	return strings.Join(out, "\n")
}

// ParseSRTStream incrementally reads UTF-8 SRT blocks from r and emits timed SubtitleCues.
// seekOffset is added to each cue timestamp because `ffmpeg -ss` before `-i` resets output PTS to 0.
func ParseSRTStream(r io.Reader, seekOffset float64, onCue func(SubtitleCue)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 256*1024)

	var (
		hasTime  bool
		startSec float64
		endSec   float64
		lines    []string
	)

	flush := func() {
		if !hasTime {
			lines = lines[:0]
			return
		}
		txt := CleanSubtitleText(strings.Join(lines, "\n"))
		if txt != "" && onCue != nil {
			onCue(SubtitleCue{
				Start: startSec + seekOffset,
				End:   endSec + seekOffset,
				Text:  txt,
			})
		}
		hasTime = false
		lines = lines[:0]
	}

	for scanner.Scan() {
		line := strings.TrimPrefix(scanner.Text(), "\ufeff")
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			flush()
			continue
		}

		if !hasTime {
			if st, en, ok := parseSRTTimingLine(trimmed); ok {
				startSec = st
				endSec = en
				hasTime = true
				lines = lines[:0]
				continue
			}
			// Likely cue sequence index number before timing line; ignore.
			continue
		}

		lines = append(lines, line)
	}
	flush()
}

func parseSRTTimingLine(line string) (start, end float64, ok bool) {
	idx := strings.Index(line, "-->")
	if idx < 0 {
		return 0, 0, false
	}
	left := strings.TrimSpace(line[:idx])
	right := strings.TrimSpace(line[idx+3:])
	// Strip optional positioning metadata after end timestamp
	if sp := strings.IndexAny(right, " \t"); sp > 0 {
		right = right[:sp]
	}
	s, ok1 := parseSRTClock(left)
	e, ok2 := parseSRTClock(right)
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return s, e, true
}

func parseSRTClock(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	sec, err3 := strconv.ParseFloat(parts[2], 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	return float64(h)*3600 + float64(m)*60 + sec, true
}
