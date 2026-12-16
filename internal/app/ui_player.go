//go:build windows

package app

import (
	"fmt"
	"time"
	"watchit/internal/player"
	"watchit/internal/winui"
)

func (a *App) renderPlayer() {
	w := float32(a.width)
	h := float32(a.height)

	snap := a.player.Snapshot()

	// Upload latest BGRA video frame if changed
	seq, vw, vh, buf, updated := a.player.CopyLatestFrame(a.lastVideoSeq, a.videoScratch)
	if updated {
		a.videoScratch = buf
		a.lastVideoSeq = seq
		winui.UpdateVideoFrame(buf, vw, vh)
	}

	// Real-time cinema Ambilight glow around theater viewport
	glowCol := winui.Color{R: snap.GlowR, G: snap.GlowG, B: snap.GlowB, A: 1.0}
	winui.DrawRadialGlow(w*0.5, h*0.5, w*0.56, h*0.56, glowCol, 0.22)

	winui.DrawVideoFrame(winui.Rect{X: 0, Y: 0, W: w, H: h})

	// Buffering / Error overlays
	if snap.State == player.StateLoading {
		winui.FillRoundedRect(winui.Rect{X: w*0.5 - 120, Y: h*0.5 - 56, W: 240, H: 112}, 16, ColGlassStrong)
		winui.StrokeRoundedRect(winui.Rect{X: w*0.5 - 120, Y: h*0.5 - 56, W: 240, H: 112}, 16, 1.0, ColAccent.WithAlpha(0.5))
		winui.DrawSpinner(w*0.5, h*0.5-14, 20, 3.2, a.spinAngle, ColAccent)
		winui.DrawText("Buffering stream...", winui.Rect{X: w*0.5 - 110, Y: h*0.5 + 18, W: 220, H: 24}, 13.5, 600, ColText, winui.AlignCenter, false, false)
	} else if snap.State == player.StateError {
		errBox := winui.Rect{X: w*0.5 - 260, Y: h*0.5 - 95, W: 520, H: 190}
		drawGlassPanel(errBox, 18, 0.4, ColCrimson)
		winui.DrawText("Stream Playback Error", winui.Rect{X: errBox.X + 20, Y: errBox.Y + 20, W: errBox.W - 40, H: 28}, 17, 700, ColCrimson, winui.AlignCenter, false, false)
		winui.DrawText(snap.ErrorMsg, winui.Rect{X: errBox.X + 24, Y: errBox.Y + 56, W: errBox.W - 48, H: 66}, 12.5, 400, ColText, winui.AlignCenter, true, false)

		retryR := winui.Rect{X: errBox.X + 90, Y: errBox.Y + 134, W: 150, H: 38}
		copyR := winui.Rect{X: errBox.X + 270, Y: errBox.Y + 134, W: 160, H: 38}
		drawGlowButton(retryR, "↻ Retry Stream", 13, a.getHover("pl:retry"), true, ColAccent)
		drawGlowButton(copyR, "Copy Stream URL", 13, a.getHover("pl:copy"), false, ColCyan)
		a.registerHit("pl:retry", retryR, true, func(_, _ float32) {
			a.player.Open(snap.URL, snap.Title)
		})
		a.registerHit("pl:copy", copyR, true, func(_, _ float32) {
			winui.SetClipboard(snap.URL)
			a.showToast("Stream URL copied!")
		})
	}

	// Determine whether OSD should be visible
	showOSD := snap.State != player.StatePlaying ||
		time.Now().Before(a.osdVisibleUntil) ||
		a.draggingSeek || a.draggingVol ||
		a.pointerY > h-120 || a.pointerY < 76

	if !showOSD {
		return
	}

	// Top Fluent Glass Bar
	topR := winui.Rect{X: 0, Y: 0, W: w, H: 68}
	winui.FillLinearGradRect(topR, 0, true, winui.RGBA(6, 8, 14, 0.90), winui.RGBA(6, 8, 14, 0.0))

	backR := winui.Rect{X: 20, Y: 16, W: 92, H: 36}
	drawGlowButton(backR, "← Back", 13.5, a.getHover("pl:back"), false, ColCyan)
	a.registerHit("pl:back", backR, true, func(_, _ float32) {
		a.goBack()
	})

	// Audio Track selector & Speed & Fullscreen on top-right
	rx := w - 20
	fsR := winui.Rect{X: rx - 110, Y: 16, W: 110, H: 36}
	fsLbl := "⛶ Fullscreen"
	if winui.IsFullscreen() {
		fsLbl = "⛶ Windowed"
	}
	drawGlowButton(fsR, fsLbl, 12.5, a.getHover("pl:fs"), false, ColCyan)
	a.registerHit("pl:fs", fsR, true, func(_, _ float32) {
		winui.ToggleFullscreen()
	})
	rx -= 120

	spdR := winui.Rect{X: rx - 72, Y: 16, W: 72, H: 36}
	drawGlowButton(spdR, fmt.Sprintf("%.2gx", snap.Speed), 13, a.getHover("pl:spd"), false, ColAccent)
	a.registerHit("pl:spd", spdR, true, func(_, _ float32) {
		speeds := []float64{1.0, 1.25, 1.5, 2.0, 0.75}
		next := 1.0
		for i, s := range speeds {
			if absf(s-snap.Speed) < 0.05 {
				next = speeds[(i+1)%len(speeds)]
				break
			}
		}
		a.player.SetSpeed(next)
	})
	rx -= 82

	if len(snap.AudioTracks) > 1 {
		trk := snap.AudioTracks[snap.AudioIndex%len(snap.AudioTracks)]
		lbl := trk.Language
		if lbl == "" {
			lbl = trk.Title
		}
		if lbl == "" {
			lbl = fmt.Sprintf("Track %d", snap.AudioIndex+1)
		}
		audLbl := fmt.Sprintf("🔊 %d/%d %s", snap.AudioIndex+1, len(snap.AudioTracks), lbl)
		audW := winui.MeasureTextWidth(audLbl, 12.5, 600) + 28
		if audW < 110 {
			audW = 110
		}
		audR := winui.Rect{X: rx - audW, Y: 16, W: audW, H: 36}
		drawGlowButton(audR, audLbl, 12.5, a.getHover("pl:aud"), false, ColAccent)
		a.registerHit("pl:aud", audR, true, func(_, _ float32) {
			next := (snap.AudioIndex + 1) % len(snap.AudioTracks)
			a.player.SetAudioTrack(next)
		})
		rx -= audW + 10
	}

	winui.DrawText(snap.Title, winui.Rect{X: 128, Y: 20, W: rx - 140, H: 28}, 16, 700, ColText, winui.AlignLeading, false, true)

	// Bottom Fluent Control Deck
	deckH := float32(96)
	deckR := winui.Rect{X: 24, Y: h - deckH - 18, W: w - 48, H: deckH}
	drawGlassPanel(deckR, 18, 0.25, glowCol)

	// Timeline scrubber bar
	seekHit := winui.Rect{X: deckR.X + 24, Y: deckR.Y + 10, W: deckR.W - 48, H: 22}
	a.seekBarRect = seekHit
	trackY := deckR.Y + 19
	trackR := winui.Rect{X: seekHit.X, Y: trackY, W: seekHit.W, H: 5}
	winui.FillRoundedRect(trackR, 2.5, winui.RGBA(255, 255, 255, 0.16))

	progress := float32(0)
	if snap.Duration > 0 {
		progress = float32(snap.Position / snap.Duration)
		if progress < 0 {
			progress = 0
		} else if progress > 1 {
			progress = 1
		}
	}
	fillW := trackR.W * progress
	if fillW > 2 {
		winui.DrawRadialGlow(trackR.X+fillW, trackY+2.5, 26, 14, ColAccent, 0.35)
		winui.FillLinearGradRect(winui.Rect{X: trackR.X, Y: trackY, W: fillW, H: 5}, 2.5, false, ColCyan, ColAccent)
	}
	knobX := trackR.X + fillW
	winui.FillRoundedRect(winui.Rect{X: knobX - 7, Y: trackY - 4.5, W: 14, H: 14}, 7, ColAccent)
	winui.StrokeRoundedRect(winui.Rect{X: knobX - 7, Y: trackY - 4.5, W: 14, H: 14}, 7, 1.5, ColText)

	a.registerHit("pl:seek", seekHit, true, func(px, _ float32) {
		a.draggingSeek = true
		frac := (px - seekHit.X) / seekHit.W
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		if snap.Duration > 0 {
			a.player.Seek(float64(frac) * snap.Duration)
		}
	})

	// Control row inside bottom deck
	cy := deckR.Y + 42
	cx := deckR.X + 24

	playIcon := "▶"
	if snap.State == player.StatePlaying {
		playIcon = "❚❚"
	}
	playBtn := winui.Rect{X: cx, Y: cy, W: 44, H: 40}
	drawGlowButton(playBtn, playIcon, 14, a.getHover("pl:play"), true, ColAccent)
	a.registerHit("pl:play", playBtn, true, func(_, _ float32) {
		a.player.TogglePause()
	})
	cx += 54

	rwBtn := winui.Rect{X: cx, Y: cy + 3, W: 52, H: 34}
	ffBtn := winui.Rect{X: cx + 60, Y: cy + 3, W: 52, H: 34}
	drawGlowButton(rwBtn, "-10s", 12.5, a.getHover("pl:rw"), false, ColCyan)
	drawGlowButton(ffBtn, "+10s", 12.5, a.getHover("pl:ff"), false, ColCyan)
	a.registerHit("pl:rw", rwBtn, true, func(_, _ float32) { a.player.SeekRelative(-10) })
	a.registerHit("pl:ff", ffBtn, true, func(_, _ float32) { a.player.SeekRelative(10) })
	cx += 124

	// Prev / Next Episode buttons if playlist has >1 item
	if len(a.playlist) > 1 {
		if a.playlistIdx > 0 {
			prevEp := winui.Rect{X: cx, Y: cy + 3, W: 64, H: 34}
			drawGlowButton(prevEp, "⏮ Prev", 12, a.getHover("pl:prevep"), false, ColAccent)
			a.registerHit("pl:prevep", prevEp, true, func(_, _ float32) {
				a.startPlayback(a.playlist, a.playlistIdx-1, "")
			})
			cx += 72
		}
		if a.playlistIdx+1 < len(a.playlist) {
			nextEp := winui.Rect{X: cx, Y: cy + 3, W: 64, H: 34}
			drawGlowButton(nextEp, "Next ⏭", 12, a.getHover("pl:nextep"), false, ColAccent)
			a.registerHit("pl:nextep", nextEp, true, func(_, _ float32) {
				a.startPlayback(a.playlist, a.playlistIdx+1, "")
			})
			cx += 72
		}
	}

	// Time display
	timeStr := fmt.Sprintf("%s / %s", fmtDuration(snap.Position), fmtDuration(snap.Duration))
	winui.DrawText(timeStr, winui.Rect{X: cx + 6, Y: cy + 9, W: 180, H: 24}, 13.5, 600, ColTextMuted, winui.AlignLeading, false, false)

	// Volume controls on right side of bottom deck
	volTrackW := float32(110)
	volBar := winui.Rect{X: deckR.X + deckR.W - 24 - volTrackW, Y: cy + 8, W: volTrackW, H: 24}
	a.volBarRect = volBar
	muteBtn := winui.Rect{X: volBar.X - 44, Y: cy + 3, W: 36, H: 34}
	muteIcon := "🔊"
	if snap.Muted || snap.Volume <= 0.01 {
		muteIcon = "🔇"
	}
	drawGlowButton(muteBtn, muteIcon, 14, a.getHover("pl:mute"), false, ColCyan)
	a.registerHit("pl:mute", muteBtn, true, func(_, _ float32) {
		a.player.ToggleMute()
	})

	vy := volBar.Y + 10
	winui.FillRoundedRect(winui.Rect{X: volBar.X, Y: vy, W: volTrackW, H: 5}, 2.5, winui.RGBA(255, 255, 255, 0.16))
	volFrac := snap.Volume
	if snap.Muted {
		volFrac = 0
	}
	winui.FillRoundedRect(winui.Rect{X: volBar.X, Y: vy, W: volTrackW * volFrac, H: 5}, 2.5, ColCyan)
	winui.FillRoundedRect(winui.Rect{X: volBar.X + volTrackW*volFrac - 6, Y: vy - 3.5, W: 12, H: 12}, 6, ColText)
	a.registerHit("pl:vol", volBar, true, func(px, _ float32) {
		a.draggingVol = true
		a.player.SetVolume((px - volBar.X) / volBar.W)
	})
}

func fmtDuration(sec float64) string {
	if sec <= 0 {
		return "00:00"
	}
	total := int(sec)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func absf(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
