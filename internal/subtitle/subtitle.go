package subtitle

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"html"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Cue represents a single timed subtitle entry in media seconds.
type Cue struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

var (
	reSubHTML = regexp.MustCompile(`(?s)<[^>]*>`)
	reSubASS  = regexp.MustCompile(`\{[^}]*\}`)
)

// Windows-1256 (Arabic / Persian ANSI) mapping table for bytes 0x80..0xFF.
var cp1256Table = [128]rune{
	// 0x80..0x8F
	0x20AC, 0x067E, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0679, 0x2039, 0x0152, 0x0686, 0x0698, 0x0688,
	// 0x90..0x9F
	0x06AF, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x06A9, 0x2122, 0x0691, 0x203A, 0x0153, 0x200C, 0x200D, 0x06BA,
	// 0xA0..0xAF
	0x00A0, 0x060C, 0x00A2, 0x00A3, 0x00A4, 0x00A5, 0x00A6, 0x00A7,
	0x00A8, 0x00A9, 0x06BE, 0x00AB, 0x00AC, 0x00AD, 0x00AE, 0x00AF,
	// 0xB0..0xBF
	0x00B0, 0x00B1, 0x00B2, 0x00B3, 0x00B4, 0x00B5, 0x00B6, 0x00B7,
	0x00B8, 0x00B9, 0x061B, 0x00BB, 0x00BC, 0x00BD, 0x00BE, 0x061F,
	// 0xC0..0xCF
	0x06C1, 0x0621, 0x0622, 0x0623, 0x0624, 0x0625, 0x0626, 0x0627,
	0x0628, 0x0629, 0x062A, 0x062B, 0x062C, 0x062D, 0x062E, 0x062F,
	// 0xD0..0xDF
	0x0630, 0x0631, 0x0632, 0x0633, 0x0634, 0x0635, 0x0636, 0x00D7,
	0x0637, 0x0638, 0x0639, 0x063A, 0x0640, 0x0641, 0x0642, 0x0643,
	// 0xE0..0xEF
	0x00E0, 0x0644, 0x00E2, 0x0645, 0x0646, 0x0647, 0x0648, 0x00E7,
	0x00E8, 0x00E9, 0x00EA, 0x00EB, 0x0649, 0x064A, 0x00EE, 0x00EF,
	// 0xF0..0xFF
	0x064B, 0x064C, 0x064D, 0x064E, 0x00F4, 0x064F, 0x0650, 0x00F7,
	0x0651, 0x00F9, 0x0652, 0x00FB, 0x00FC, 0x200E, 0x200F, 0x06D2,
}

// DecodeBytes converts raw subtitle bytes into UTF-8 text.
// Supports UTF-8 (with or without BOM), UTF-16 LE/BE, and Windows-1256 (Persian ANSI).
func DecodeBytes(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	// UTF-8 BOM
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		raw = raw[3:]
	}
	// UTF-16 LE BOM
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		return decodeUTF16(raw[2:], binary.LittleEndian)
	}
	// UTF-16 BE BOM
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		return decodeUTF16(raw[2:], binary.BigEndian)
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	// Fallback: Windows-1256 (CP1256) used by the majority of legacy Persian .srt files.
	var b strings.Builder
	b.Grow(len(raw) * 2)
	for _, c := range raw {
		if c < 0x80 {
			b.WriteByte(c)
		} else {
			b.WriteRune(cp1256Table[c-0x80])
		}
	}
	return b.String()
}

func decodeUTF16(raw []byte, order binary.ByteOrder) string {
	n := len(raw) / 2
	u16 := make([]uint16, n)
	for i := 0; i < n; i++ {
		u16[i] = order.Uint16(raw[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

// CleanText strips HTML/ASS formatting tags and normalizes newlines.
func CleanText(raw string) string {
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

// ParseBytes decodes raw .srt or .vtt subtitle bytes and returns cues sorted by Start time.
func ParseBytes(raw []byte) []Cue {
	decoded := DecodeBytes(raw)
	if decoded == "" {
		return nil
	}
	var cues []Cue
	ParseStream(bytes.NewBufferString(decoded), 0, func(c Cue) {
		cues = append(cues, c)
	})
	sort.SliceStable(cues, func(i, j int) bool {
		return cues[i].Start < cues[j].Start
	})
	return cues
}

// ParseStream incrementally reads UTF-8 SRT or WebVTT blocks from r and emits timed Cues.
// seekOffset is added to each cue timestamp because `ffmpeg -ss` before `-i` resets output PTS to 0.
func ParseStream(r io.Reader, seekOffset float64, onCue func(Cue)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 256*1024)

	var (
		hasTime    bool
		skipBlock  bool
		startSec   float64
		endSec     float64
		lines      []string
	)

	flush := func() {
		if hasTime && !skipBlock {
			txt := CleanText(strings.Join(lines, "\n"))
			if txt != "" && onCue != nil {
				onCue(Cue{
					Start: startSec + seekOffset,
					End:   endSec + seekOffset,
					Text:  txt,
				})
			}
		}
		hasTime = false
		skipBlock = false
		lines = lines[:0]
	}

	for scanner.Scan() {
		line := strings.TrimPrefix(scanner.Text(), "\ufeff")
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			flush()
			continue
		}
		if skipBlock {
			continue
		}

		if !hasTime {
			upper := strings.ToUpper(trimmed)
			if strings.HasPrefix(upper, "WEBVTT") || upper == "NOTE" || strings.HasPrefix(upper, "NOTE ") ||
				strings.HasPrefix(upper, "STYLE") || strings.HasPrefix(upper, "REGION") {
				skipBlock = true
				continue
			}
			if st, en, ok := parseTimingLine(trimmed); ok {
				startSec = st
				endSec = en
				hasTime = true
				lines = lines[:0]
				continue
			}
			// Likely cue sequence index or WebVTT cue identifier; ignore.
			continue
		}

		lines = append(lines, line)
	}
	flush()
}

// ActiveAt returns deduplicated subtitle text active at media timestamp pos seconds.
func ActiveAt(cues []Cue, pos float64) string {
	if len(cues) == 0 {
		return ""
	}
	var lines []string
	for _, c := range cues {
		if pos >= c.Start && pos <= c.End {
			dup := false
			for _, ex := range lines {
				if ex == c.Text {
					dup = true
					break
				}
			}
			if !dup {
				lines = append(lines, c.Text)
			}
		}
	}
	return strings.Join(lines, "\n")
}

func parseTimingLine(line string) (start, end float64, ok bool) {
	idx := strings.Index(line, "-->")
	if idx < 0 {
		return 0, 0, false
	}
	left := strings.TrimSpace(line[:idx])
	right := strings.TrimSpace(line[idx+3:])
	// Strip optional WebVTT positioning metadata after end timestamp
	if sp := strings.IndexAny(right, " \t"); sp > 0 {
		right = right[:sp]
	}
	s, ok1 := parseClock(left)
	e, ok2 := parseClock(right)
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return s, e, true
}

func parseClock(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	parts := strings.Split(s, ":")
	switch len(parts) {
	case 3:
		h, err1 := strconv.Atoi(parts[0])
		m, err2 := strconv.Atoi(parts[1])
		sec, err3 := strconv.ParseFloat(parts[2], 64)
		if err1 != nil || err2 != nil || err3 != nil {
			return 0, false
		}
		return float64(h)*3600 + float64(m)*60 + sec, true
	case 2:
		m, err1 := strconv.Atoi(parts[0])
		sec, err2 := strconv.ParseFloat(parts[1], 64)
		if err1 != nil || err2 != nil {
			return 0, false
		}
		return float64(m)*60 + sec, true
	default:
		return 0, false
	}
}
