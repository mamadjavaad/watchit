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

// IsTextSubCodec reports whether an FFmpeg subtitle codec is text-based and convertible to SRT.
func IsTextSubCodec(codec string) bool {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "subrip", "srt", "ass", "ssa", "webvtt", "mov_text", "text", "tx3g", "ttml",
		"sami", "microdvd", "jacosub", "mpl2", "realtext", "stl", "subviewer",
		"subviewer1", "vplayer", "eia_608", "cea_608":
		return true
	default:
		return false
	}
}

func isPersianTrack(trk Track) bool {
	lang := strings.ToLower(strings.TrimSpace(trk.Language))
	title := strings.ToLower(trk.Title)
	return lang == "fa" || lang == "fas" || lang == "per" ||
		strings.Contains(title, "persian") || strings.Contains(title, "farsi") || strings.Contains(trk.Title, "فارسی")
}

// PickDefaultSubTrack selects Persian non-forced subtitles first, then any Persian track,
// then a default track, then the first text subtitle track, else 0.
func PickDefaultSubTrack(tracks []Track) int {
	if len(tracks) == 0 {
		return -1
	}
	// 1. Non-forced Persian text track
	for i, trk := range tracks {
		if isPersianTrack(trk) && !trk.Forced && IsTextSubCodec(trk.Codec) {
			return i
		}
	}
	// 2. Any non-forced Persian track
	for i, trk := range tracks {
		if isPersianTrack(trk) && !trk.Forced {
			return i
		}
	}
	// 3. Any Persian track (including forced)
	for i, trk := range tracks {
		if isPersianTrack(trk) {
			return i
		}
	}
	// 4. Default-flagged text track
	for i, trk := range tracks {
		if trk.Default && IsTextSubCodec(trk.Codec) {
			return i
		}
	}
	// 5. Default-flagged track
	for i, trk := range tracks {
		if trk.Default {
			return i
		}
	}
	// 6. First text subtitle track
	for i, trk := range tracks {
		if IsTextSubCodec(trk.Codec) {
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
