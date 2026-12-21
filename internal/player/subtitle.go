package player

import (
	"io"
	"strings"
	"watchit/internal/subtitle"
)

// SubtitleCue represents a single timed subtitle entry in media seconds.
type SubtitleCue = subtitle.Cue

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
	return subtitle.CleanText(raw)
}

// ParseSRTStream incrementally reads UTF-8 SRT/VTT blocks from r and emits timed SubtitleCues.
// seekOffset is added to each cue timestamp because `ffmpeg -ss` before `-i` resets output PTS to 0.
func ParseSRTStream(r io.Reader, seekOffset float64, onCue func(SubtitleCue)) {
	subtitle.ParseStream(r, seekOffset, onCue)
}
