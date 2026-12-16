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
	accent := a.theme.Preset.Accent

	snap := a.player.Snapshot()

	seq, vw, vh, buf, updated := a.player.CopyLatestFrame(a.lastVideoSeq, a.videoScratch)
	if updated {
		a.videoScratch = buf
		a.lastVideoSeq = seq
		winui.UpdateVideoFrame(buf, vw, vh)
	}

	// Pure theater black canvas + subtle Ambilight around viewport
	winui.FillRect(winui.Rect{X: 0, Y: 0, W: w, H: h}, winui.RGBA(0, 0, 0, 1.0))
	glowCol := winui.Color{R: snap.GlowR, G: snap.GlowG, B: snap.GlowB, A: 1.0}
	a.drawScaledGlow(w*0.5, h*0.5, w*0.56, h*0.56, glowCol, 0.14)

	winui.DrawVideoFrame(winui.Rect{X: 0, Y: 0, W: w, H: h})

	if snap.State == player.StateLoading {
		winui.FillRoundedRect(winui.Rect{X: w*0.5 - 116, Y: h*0.5 - 52, W: 232, H: 104}, 16, winui.RGBA(18, 18, 20, 0.90))
		winui.StrokeRoundedRect(winui.Rect{X: w*0.5 - 116, Y: h*0.5 - 52, W: 232, H: 104}, 16, 1.0, ColBorderHi)
		winui.DrawSpinner(w*0.5, h*0.5-12, 19, 3.0, a.spinAngle, accent)
		winui.DrawText("Buffering stream...", winui.Rect{X: w*0.5 - 106, Y: h*0.5 + 16, W: 212, H: 24}, 13, 600, ColText, winui.AlignCenter, winui.VAlignCenter, false, false)
	} else if snap.State == player.StateError {
		errBox := winui.Rect{X: w*0.5 - 260, Y: h*0.5 - 98, W: 520, H: 196}
		a.drawGlassPanel(errBox, 16, 0.35, ColCrimson)
		winui.DrawText("Stream Playback Error", winui.Rect{X: errBox.X + 24, Y: errBox.Y + 22, W: errBox.W - 48, H: 26}, 17, 700, ColCrimson, winui.AlignCenter, winui.VAlignCenter, false, false)
		winui.DrawText(snap.ErrorMsg, winui.Rect{X: errBox.X + 24, Y: errBox.Y + 56, W: errBox.W - 48, H: 66}, 12.5, 400, ColText, winui.AlignCenter, winui.VAlignCenter, true, false)

		retryR := winui.Rect{X: errBox.X + 94, Y: errBox.Y + 136, W: 152, H: 38}
		copyR := winui.Rect{X: errBox.X + 266, Y: errBox.Y + 136, W: 160, H: 38}
		a.drawPillButton(retryR, "Retry Stream", winui.IconRefresh, 13, a.getHover("pl:retry"), true, accent)
		a.drawPillButton(copyR, "Copy Stream URL", winui.IconCopy, 13, a.getHover("pl:copy"), false, accent)
		a.registerHit("pl:retry", retryR, true, func(_, _ float32) {
			a.player.Open(snap.URL, snap.Title)
		})
		a.registerHit("pl:copy", copyR, true, func(_, _ float32) {
			winui.SetClipboard(snap.URL)
			a.showToast("Stream URL copied!")
		})
	}

	showOSD := snap.State != player.StatePlaying ||
		a.trackMenuOpen ||
		time.Now().Before(a.osdVisibleUntil) ||
		a.draggingSeek || a.draggingVol ||
		a.pointerY > h-120 || a.pointerY < 72

	if !showOSD {
		return
	}

	// Ref #2 Top Scrim + Title + Crisp Thin White 'X' Close Icon
	winui.FillLinearGradRect(winui.Rect{X: 0, Y: 0, W: w, H: 80}, 0, true,
		winui.RGBA(0, 0, 0, 0.72), winui.RGBA(0, 0, 0, 0.0))

	winui.DrawText(snap.Title, winui.Rect{X: 28, Y: 16, W: w - 110, H: 36},
		15, 600, winui.RGBA(255, 255, 255, 0.88), winui.AlignLeading, winui.VAlignCenter, false, true)

	closeR := winui.Rect{X: w - 62, Y: 16, W: 40, H: 40}
	a.drawIconCircle(closeR, winui.IconClose, 18, a.getHover("pl:back"), winui.RGBA(255, 255, 255, 0.94), winui.RGBA(0, 0, 0, 0))
	a.registerHit("pl:back", closeR, true, func(_, _ float32) {
		a.goBack()
	})

	// Ref #2 Bottom Gradient Scrim (ZERO boxed control panel!)
	winui.FillLinearGradRect(winui.Rect{X: 0, Y: h - 148, W: w, H: 148}, 0, true,
		winui.RGBA(0, 0, 0, 0.0), winui.RGBA(0, 0, 0, 0.88))

	// Time display neatly above right edge of scrubber (Ref #2)
	timeStr := fmtDuration(snap.Position)
	if snap.Duration > 0 {
		timeStr = fmt.Sprintf("%s / %s", fmtDuration(snap.Position), fmtDuration(snap.Duration))
	}
	winui.DrawText(timeStr, winui.Rect{X: w - 24 - 180, Y: h - 102, W: 180, H: 20},
		12.5, 500, winui.RGBA(230, 230, 235, 0.90), winui.AlignTrailing, winui.VAlignCenter, false, false)

	// Full-width thin timeline scrubber (Ref #2)
	seekHit := winui.Rect{X: 24, Y: h - 84, W: w - 48, H: 22}
	a.seekBarRect = seekHit
	seekHov := a.getHover("pl:seek")
	if a.draggingSeek {
		seekHov = 1
	}

	barH := float32(3.0) + 2.0*seekHov
	trackY := seekHit.Y + (seekHit.H-barH)*0.5
	winui.FillRoundedRect(winui.Rect{X: seekHit.X, Y: trackY, W: seekHit.W, H: barH}, barH*0.5, winui.RGBA(255, 255, 255, 0.28))

	progress := float32(0)
	if snap.Duration > 0 {
		progress = float32(snap.Position / snap.Duration)
		if progress < 0 {
			progress = 0
		} else if progress > 1 {
			progress = 1
		}
	}
	fillW := seekHit.W * progress
	if fillW > 1 {
		a.drawScaledGlow(seekHit.X+fillW, trackY+barH*0.5, 22, 12, a.theme.Preset.Glow, 0.30)
		winui.FillRoundedRect(winui.Rect{X: seekHit.X, Y: trackY, W: fillW, H: barH}, barH*0.5, accent)
	}
	knobR := float32(6.5) + 2.0*seekHov
	winui.FillCircle(seekHit.X+fillW, trackY+barH*0.5, knobR, accent)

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

	// Bottom Icon Row (y = h - 54, pure clean white icons matching Ref #2)
	cy := h - 54
	cx := float32(24)
	white := winui.RGBA(255, 255, 255, 0.94)

	playIcon := winui.IconPlay
	if snap.State == player.StatePlaying {
		playIcon = winui.IconPause
	}
	playBtn := winui.Rect{X: cx, Y: cy, W: 38, H: 38}
	a.drawIconCircle(playBtn, playIcon, 22, a.getHover("pl:play"), white, winui.RGBA(0, 0, 0, 0))
	a.registerHit("pl:play", playBtn, true, func(_, _ float32) {
		a.player.TogglePause()
	})
	cx += 50

	rwBtn := winui.Rect{X: cx, Y: cy, W: 36, H: 38}
	ffBtn := winui.Rect{X: cx + 40, Y: cy, W: 36, H: 38}
	a.drawIconCircle(rwBtn, winui.IconSkipBack, 18, a.getHover("pl:rw"), winui.RGBA(255, 255, 255, 0.85), winui.RGBA(0, 0, 0, 0))
	a.drawIconCircle(ffBtn, winui.IconSkipFwd, 18, a.getHover("pl:ff"), winui.RGBA(255, 255, 255, 0.85), winui.RGBA(0, 0, 0, 0))
	a.registerHit("pl:rw", rwBtn, true, func(_, _ float32) { a.player.SeekRelative(-10) })
	a.registerHit("pl:ff", ffBtn, true, func(_, _ float32) { a.player.SeekRelative(10) })
	cx += 88

	// Speaker icon + sleek inline volume track
	muteBtn := winui.Rect{X: cx, Y: cy, W: 38, H: 38}
	volIcon := winui.IconVolume
	if snap.Muted || snap.Volume <= 0.01 {
		volIcon = winui.IconVolumeMute
	}
	a.drawIconCircle(muteBtn, volIcon, 22, a.getHover("pl:mute"), white, winui.RGBA(0, 0, 0, 0))
	a.registerHit("pl:mute", muteBtn, true, func(_, _ float32) {
		a.player.ToggleMute()
	})
	cx += 44

	volTrackW := float32(84)
	volBar := winui.Rect{X: cx, Y: cy + 8, W: volTrackW, H: 22}
	a.volBarRect = volBar
	volHov := a.getHover("pl:vol")
	if a.draggingVol {
		volHov = 1
	}
	vy := volBar.Y + 9.5
	winui.FillRoundedRect(winui.Rect{X: volBar.X, Y: vy, W: volTrackW, H: 3}, 1.5, winui.RGBA(255, 255, 255, 0.28))
	volFrac := snap.Volume
	if snap.Muted {
		volFrac = 0
	}
	winui.FillRoundedRect(winui.Rect{X: volBar.X, Y: vy, W: volTrackW * volFrac, H: 3}, 1.5, white)
	winui.FillCircle(volBar.X+volTrackW*volFrac, vy+1.5, 4.5+1.5*volHov, white)
	a.registerHit("pl:vol", volBar, true, func(px, _ float32) {
		a.draggingVol = true
		a.player.SetVolume((px - volBar.X) / volBar.W)
	})
	cx += volTrackW + 20

	// Compact Prev / Next episode pills when watching a series
	if len(a.playlist) > 1 {
		if a.playlistIdx > 0 {
			prevEp := winui.Rect{X: cx, Y: cy + 4, W: 76, H: 30}
			a.drawPillButton(prevEp, "Prev Ep", -1, 12, a.getHover("pl:prevep"), false, accent)
			a.registerHit("pl:prevep", prevEp, true, func(_, _ float32) {
				a.startPlayback(a.playlist, a.playlistIdx-1, "")
			})
			cx += 84
		}
		if a.playlistIdx+1 < len(a.playlist) {
			nextEp := winui.Rect{X: cx, Y: cy + 4, W: 76, H: 30}
			a.drawPillButton(nextEp, "Next Ep", -1, 12, a.getHover("pl:nextep"), false, accent)
			a.registerHit("pl:nextep", nextEp, true, func(_, _ float32) {
				a.startPlayback(a.playlist, a.playlistIdx+1, "")
			})
		}
	}

	// Bottom-Right Icons: Tracks/Speed speech-box icon + 4-corner Fullscreen icon (Ref #2)
	fsBtn := winui.Rect{X: w - 24 - 38, Y: cy, W: 38, H: 38}
	fsIcon := winui.IconFullscreen
	if winui.IsFullscreen() {
		fsIcon = winui.IconExitFullscreen
	}
	a.drawIconCircle(fsBtn, fsIcon, 21, a.getHover("pl:fs"), white, winui.RGBA(0, 0, 0, 0))
	a.registerHit("pl:fs", fsBtn, true, func(_, _ float32) {
		winui.ToggleFullscreen()
	})

	trkBtn := winui.Rect{X: fsBtn.X - 18 - 38, Y: cy, W: 38, H: 38}
	trkCol := white
	if a.trackMenuOpen {
		trkCol = accent
	}
	a.drawIconCircle(trkBtn, winui.IconTracks, 22, a.getHover("pl:trk"), trkCol, winui.RGBA(0, 0, 0, 0))
	a.registerHit("pl:trk", trkBtn, true, func(_, _ float32) {
		a.trackMenuOpen = !a.trackMenuOpen
	})

	// Floating Audio Track & Speed Popover when IconTracks is clicked
	if a.trackMenuOpen {
		a.renderTrackPopover(trkBtn.X+38, cy-14, snap)
	}
}

func (a *App) renderTrackPopover(rightEdgeX, bottomY float32, snap player.Snapshot) {
	accent := a.theme.Preset.Accent
	popW := float32(256)
	speeds := []float64{0.75, 1.0, 1.25, 1.5, 2.0}

	audioRows := len(snap.AudioTracks)
	if audioRows == 0 {
		audioRows = 1
	}
	popH := float32(46) + float32(audioRows)*34 + float32(58)
	popX := rightEdgeX - popW
	if popX < 24 {
		popX = 24
	}
	popY := bottomY - popH
	popR := winui.Rect{X: popX, Y: popY, W: popW, H: popH}

	winui.FillRoundedRect(popR, 14, ColDrawer)
	winui.StrokeRoundedRect(popR, 14, 1.0, ColBorderHi)
	a.registerHit("pl:pop", popR, false, func(_, _ float32) {})

	y := popY + 14
	winui.DrawText("AUDIO TRACKS", winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 18}, 11, 700, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)
	y += 22

	if len(snap.AudioTracks) == 0 {
		winui.DrawText("Default Audio", winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 30}, 13, 500, ColTextDim, winui.AlignLeading, winui.VAlignCenter, false, false)
		y += 34
	} else {
		for i, trk := range snap.AudioTracks {
			lbl := trk.Title
			if lbl == "" {
				lbl = trk.Language
			}
			if lbl == "" {
				lbl = fmt.Sprintf("Audio Track %d", i+1)
			} else if trk.Language != "" && trk.Title != "" {
				lbl = trk.Title + " (" + trk.Language + ")"
			}
			rowR := winui.Rect{X: popX + 10, Y: y, W: popW - 20, H: 30}
			rowID := fmt.Sprintf("pl:pop:aud:%d", i)
			hov := a.getHover(rowID)
			active := i == snap.AudioIndex
			if active || hov > 0.05 {
				bg := winui.RGBA(255, 255, 255, 0.08*hov)
				if active {
					bg = accent.WithAlpha(0.18)
				}
				winui.FillRoundedRect(rowR, 8, bg)
			}
			if active {
				winui.DrawIcon(winui.IconCheck, rowR.X+16, rowR.Y+15, 12, 2.0, accent)
			}
			winui.DrawText(lbl, winui.Rect{X: rowR.X + 32, Y: rowR.Y, W: rowR.W - 40, H: 30}, 13, 500, ColText, winui.AlignLeading, winui.VAlignCenter, false, true)
			idx := i
			a.registerHit(rowID, rowR, true, func(_, _ float32) {
				a.player.SetAudioTrack(idx)
				a.trackMenuOpen = false
			})
			y += 34
		}
	}

	y += 6
	winui.FillRect(winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 1}, ColBorder)
	y += 10
	winui.DrawText("SPEED", winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 16}, 11, 700, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)
	y += 22

	segW := (popW - 32 - float32(len(speeds)-1)*6) / float32(len(speeds))
	for i, s := range speeds {
		sr := winui.Rect{X: popX + 16 + float32(i)*(segW+6), Y: y, W: segW, H: 26}
		active := absf(s-snap.Speed) < 0.04
		a.drawPillButton(sr, fmt.Sprintf("%.2gx", s), -1, 11.5, a.getHover(fmt.Sprintf("pl:pop:spd:%d", i)), active, accent)
		spd := s
		a.registerHit(fmt.Sprintf("pl:pop:spd:%d", i), sr, true, func(_, _ float32) {
			a.player.SetSpeed(spd)
		})
	}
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
