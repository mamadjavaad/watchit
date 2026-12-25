//go:build windows || darwin

package app

import (
	"fmt"
	"sort"
	"strings"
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

	if !a.quickPlayLoading && a.quickPlayErr == "" {
		winui.DrawVideoFrame(winui.Rect{X: 0, Y: 0, W: w, H: h})
	}

	if a.quickPlayLoading {
		winui.FillRoundedRect(winui.Rect{X: w*0.5 - 124, Y: h*0.5 - 52, W: 248, H: 104}, 16, winui.RGBA(18, 18, 20, 0.90))
		winui.StrokeRoundedRect(winui.Rect{X: w*0.5 - 124, Y: h*0.5 - 52, W: 248, H: 104}, 16, 1.0, ColBorderHi)
		winui.DrawSpinner(w*0.5, h*0.5-12, 19, 3.0, a.spinAngle, accent)
		winui.DrawText("در حال دریافت لینک پخش...", winui.Rect{X: w*0.5 - 114, Y: h*0.5 + 16, W: 228, H: 24}, 13, 600, ColText, winui.AlignCenter, winui.VAlignCenter, false, true)
	} else if a.quickPlayErr != "" {
		errW := float32(520)
		if w-32 < errW {
			errW = w - 32
		}
		errBox := winui.Rect{X: (w - errW) * 0.5, Y: h*0.5 - 98, W: errW, H: 196}
		a.drawGlassPanel(errBox, 16, 0.35, ColCrimson)
		winui.DrawText("خطا در دریافت لینک پخش", winui.Rect{X: errBox.X + 24, Y: errBox.Y + 22, W: errBox.W - 48, H: 26}, 17, 700, ColCrimson, winui.AlignCenter, winui.VAlignCenter, false, true)
		winui.DrawText(a.quickPlayErr, winui.Rect{X: errBox.X + 24, Y: errBox.Y + 56, W: errBox.W - 48, H: 66}, 12.5, 400, ColText, winui.AlignCenter, winui.VAlignCenter, true, true)

		btnW := (errW - 60) * 0.5
		if btnW > 156 {
			btnW = 156
		}
		totalBtnW := btnW*2 + 16
		bx := errBox.X + (errW-totalBtnW)*0.5
		retryR := winui.Rect{X: bx, Y: errBox.Y + 136, W: btnW, H: 38}
		detR := winui.Rect{X: bx + btnW + 16, Y: errBox.Y + 136, W: btnW, H: 38}
		a.drawPillButton(retryR, "تلاش مجدد", winui.IconRefresh, 13, a.getHover("pl:qpretry"), true, accent)
		a.drawPillButton(detR, "صفحه جزئیات", -1, 13, a.getHover("pl:qpdet"), false, accent)
		qpURL := a.quickPlayURL
		qpTitle := a.playPrefixTitle
		a.registerHit("pl:qpretry", retryR, true, func(_, _ float32) {
			a.quickPlayFromURL(qpURL, qpTitle)
		})
		a.registerHit("pl:qpdet", detR, true, func(_, _ float32) {
			a.quickPlayGen++
			a.quickPlayLoading = false
			a.quickPlayErr = ""
			a.quickPlayURL = ""
			a.player.Stop()
			if len(a.history) > 0 {
				prev := a.history[len(a.history)-1]
				a.history = a.history[:len(a.history)-1]
				a.view = prev.view
				a.scrollY = prev.scrollY
				a.targetScrollY = prev.scrollY
			} else {
				a.view = ViewHome
			}
			a.openDetail(qpURL)
		})
	} else if snap.State == player.StateLoading {
		winui.FillRoundedRect(winui.Rect{X: w*0.5 - 116, Y: h*0.5 - 52, W: 232, H: 104}, 16, winui.RGBA(18, 18, 20, 0.90))
		winui.StrokeRoundedRect(winui.Rect{X: w*0.5 - 116, Y: h*0.5 - 52, W: 232, H: 104}, 16, 1.0, ColBorderHi)
		winui.DrawSpinner(w*0.5, h*0.5-12, 19, 3.0, a.spinAngle, accent)
		winui.DrawText("در حال آماده سازی...", winui.Rect{X: w*0.5 - 106, Y: h*0.5 + 16, W: 212, H: 24}, 13, 600, ColText, winui.AlignCenter, winui.VAlignCenter, false, true)
	} else if snap.State == player.StateError {
		errW := float32(520)
		if w-32 < errW {
			errW = w - 32
		}
		errBox := winui.Rect{X: (w - errW) * 0.5, Y: h*0.5 - 98, W: errW, H: 196}
		a.drawGlassPanel(errBox, 16, 0.35, ColCrimson)
		winui.DrawText("خطا در پخش ویدیو", winui.Rect{X: errBox.X + 24, Y: errBox.Y + 22, W: errBox.W - 48, H: 26}, 17, 700, ColCrimson, winui.AlignCenter, winui.VAlignCenter, false, true)
		winui.DrawText(snap.ErrorMsg, winui.Rect{X: errBox.X + 24, Y: errBox.Y + 56, W: errBox.W - 48, H: 66}, 12.5, 400, ColText, winui.AlignCenter, winui.VAlignCenter, true, true)

		btnW := (errW - 60) * 0.5
		if btnW > 156 {
			btnW = 156
		}
		totalBtnW := btnW*2 + 16
		bx := errBox.X + (errW-totalBtnW)*0.5
		retryR := winui.Rect{X: bx, Y: errBox.Y + 136, W: btnW, H: 38}
		copyR := winui.Rect{X: bx + btnW + 16, Y: errBox.Y + 136, W: btnW, H: 38}
		a.drawPillButton(retryR, "تلاش مجدد", winui.IconRefresh, 13, a.getHover("pl:retry"), true, accent)
		a.drawPillButton(copyR, "کپی لینک", winui.IconCopy, 13, a.getHover("pl:copy"), false, accent)
		a.registerHit("pl:retry", retryR, true, func(_, _ float32) {
			a.player.OpenAt(snap.URL, snap.Title, snap.Position)
		})
		a.registerHit("pl:copy", copyR, true, func(_, _ float32) {
			winui.SetClipboard(snap.URL)
			a.showToast("لینک پخش کپی شد!")
		})
	}

	// Auto-Next Episode detection & trigger (last 30s of episode, or StateEnded)
	hasNextEp := len(a.playlist) > 1 && a.playlistIdx+1 < len(a.playlist)
	showAutoNext := false
	autoNextRemSec := 0.0
	autoNextWindow := 30.0
	if hasNextEp && !a.quickPlayLoading && a.quickPlayErr == "" && snap.URL != "" && a.autoNextDismissed != snap.URL {
		if snap.Duration > 12 && snap.Duration <= 60 {
			autoNextWindow = 10.0
		}
		if snap.State == player.StateEnded {
			if a.autoNextTriggered != snap.URL {
				a.autoNextTriggered = snap.URL
				a.startPlayback(a.playlist, a.playlistIdx+1, "")
				return
			}
		} else if snap.Duration > 12 && snap.Position > 5 && snap.State != player.StateError && snap.State != player.StateLoading {
			rem := snap.Duration - snap.Position
			if rem <= 0.6 && snap.State == player.StatePlaying {
				if a.autoNextTriggered != snap.URL {
					a.autoNextTriggered = snap.URL
					a.startPlayback(a.playlist, a.playlistIdx+1, "")
					return
				}
			} else if rem <= autoNextWindow && rem > 0 {
				showAutoNext = true
				autoNextRemSec = rem
			}
		}
	}

	showOSD := snap.State != player.StatePlaying ||
		a.trackMenuOpen ||
		a.qualityMenuOpen ||
		a.episodeMenuOpen ||
		time.Now().Before(a.osdVisibleUntil) ||
		a.draggingSeek || a.draggingVol

	hideCursor := !showOSD && !showAutoNext && snap.State == player.StatePlaying && !a.quickPlayLoading && a.quickPlayErr == ""
	winui.SetCursorHidden(hideCursor)

	if snap.ActiveSub != "" {
		a.renderSubtitleOverlay(snap.ActiveSub, w, h, showOSD)
	}

	if showAutoNext && !a.trackMenuOpen && !a.qualityMenuOpen && !a.episodeMenuOpen {
		a.renderAutoNextCard(w, h, showOSD, autoNextRemSec, autoNextWindow, snap.URL)
	}

	if !showOSD {
		return
	}

	// Ref #2 Top Scrim + Title + Crisp Thin White 'X' Close Icon
	winui.FillLinearGradRect(winui.Rect{X: 0, Y: 0, W: w, H: 80}, 0, true,
		winui.RGBA(0, 0, 0, 0.72), winui.RGBA(0, 0, 0, 0.0))

	titleStr := snap.Title
	if titleStr == "" {
		titleStr = a.playPrefixTitle
	}
	winui.DrawText(titleStr, winui.Rect{X: 28, Y: 16, W: w - 110, H: 36},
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
	if snap.BufferedFrac > 0 {
		bufFrac := snap.BufferedFrac
		if bufFrac < progress {
			bufFrac = progress
		} else if bufFrac > 1 {
			bufFrac = 1
		}
		bufW := seekHit.W * bufFrac
		if bufW > 1 {
			winui.FillRoundedRect(winui.Rect{X: seekHit.X, Y: trackY, W: bufW, H: barH}, barH*0.5, winui.RGBA(255, 255, 255, 0.50))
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

	rwBtn := winui.Rect{X: cx, Y: cy, W: 38, H: 38}
	ffBtn := winui.Rect{X: cx + 42, Y: cy, W: 38, H: 38}
	rwCol := winui.RGBA(255, 255, 255, 0.90)
	ffCol := winui.RGBA(255, 255, 255, 0.90)
	a.drawIconCircle(rwBtn, winui.IconSkipBack, 24, a.getHover("pl:rw"), rwCol, winui.RGBA(0, 0, 0, 0))
	winui.DrawText("10", winui.Rect{X: rwBtn.X, Y: rwBtn.Y + 1.5, W: rwBtn.W, H: rwBtn.H}, 7.5, 700, rwCol, winui.AlignCenter, winui.VAlignCenter, false, false)
	a.drawIconCircle(ffBtn, winui.IconSkipFwd, 24, a.getHover("pl:ff"), ffCol, winui.RGBA(0, 0, 0, 0))
	winui.DrawText("10", winui.Rect{X: ffBtn.X, Y: ffBtn.Y + 1.5, W: ffBtn.W, H: ffBtn.H}, 7.5, 700, ffCol, winui.AlignCenter, winui.VAlignCenter, false, false)
	a.registerHit("pl:rw", rwBtn, true, func(_, _ float32) { a.player.SeekRelative(-10) })
	a.registerHit("pl:ff", ffBtn, true, func(_, _ float32) { a.player.SeekRelative(10) })
	cx += 90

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
	if w >= 680 {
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
	} else {
		a.volBarRect = winui.Rect{}
	}

	// Bottom-Right Icon layout positions (needed to guard episode pill room)
	rightGap := float32(14)
	if w < 640 {
		rightGap = 8
	}
	fsBtn := winui.Rect{X: w - 24 - 38, Y: cy, W: 38, H: 38}
	trkBtn := winui.Rect{X: fsBtn.X - rightGap - 38, Y: cy, W: 38, H: 38}

	qualPillText := a.activeQualityPillLabel(snap)
	qualPillW := winui.MeasureTextWidth(qualPillText, 12, 600) + 26
	if qualPillW < 70 {
		qualPillW = 70
	} else if qualPillW > 176 {
		qualPillW = 176
	}
	qualBtn := winui.Rect{X: trkBtn.X - rightGap - qualPillW, Y: cy + 4, W: qualPillW, H: 30}

	// Episodes list pill when watching a series (always accessible right beside quality pill)
	var epListBtn winui.Rect
	rightEdgeGuard := qualBtn.X
	if len(a.playlist) > 1 {
		epListText := fmt.Sprintf("قسمت‌ها (%d)", len(a.playlist))
		epListW := winui.MeasureTextWidth(epListText, 12, 600) + 24
		if epListW < 84 {
			epListW = 84
		}
		epListBtn = winui.Rect{X: qualBtn.X - rightGap - epListW, Y: cy + 4, W: epListW, H: 30}
		rightEdgeGuard = epListBtn.X
		a.drawPillButton(epListBtn, epListText, -1, 12, a.getHover("pl:eplist"), a.episodeMenuOpen, accent)
		a.registerHit("pl:eplist", epListBtn, true, func(_, _ float32) {
			a.trackMenuOpen = false
			a.qualityMenuOpen = false
			a.episodeMenuOpen = !a.episodeMenuOpen
			if a.episodeMenuOpen {
				a.scrollEpisodeMenuToActive()
			}
		})
	}

	// Compact Prev / Next episode pills when watching a series (only when room exists)
	if len(a.playlist) > 1 {
		epW := float32(94)
		if w < 860 {
			epW = 82
		}
		if a.playlistIdx > 0 && cx+epW <= rightEdgeGuard-12 {
			prevEp := winui.Rect{X: cx, Y: cy + 4, W: epW, H: 30}
			a.drawPillButton(prevEp, "قسمت قبل", -1, 12, a.getHover("pl:prevep"), false, accent)
			a.registerHit("pl:prevep", prevEp, true, func(_, _ float32) {
				a.startPlayback(a.playlist, a.playlistIdx-1, "")
			})
			cx += epW + 8
		}
		if a.playlistIdx+1 < len(a.playlist) && cx+epW <= rightEdgeGuard-12 {
			nextEp := winui.Rect{X: cx, Y: cy + 4, W: epW, H: 30}
			a.drawPillButton(nextEp, "قسمت بعد", -1, 12, a.getHover("pl:nextep"), false, accent)
			a.registerHit("pl:nextep", nextEp, true, func(_, _ float32) {
				a.startPlayback(a.playlist, a.playlistIdx+1, "")
			})
		}
	}

	// Draw Bottom-Right Icons
	fsIcon := winui.IconFullscreen
	if winui.IsFullscreen() {
		fsIcon = winui.IconExitFullscreen
	}
	a.drawIconCircle(fsBtn, fsIcon, 21, a.getHover("pl:fs"), white, winui.RGBA(0, 0, 0, 0))
	a.registerHit("pl:fs", fsBtn, true, func(_, _ float32) {
		winui.ToggleFullscreen()
	})

	trkCol := white
	if a.trackMenuOpen {
		trkCol = accent
	}
	a.drawIconCircle(trkBtn, winui.IconTracks, 22, a.getHover("pl:trk"), trkCol, winui.RGBA(0, 0, 0, 0))
	a.registerHit("pl:trk", trkBtn, true, func(_, _ float32) {
		a.qualityMenuOpen = false
		a.episodeMenuOpen = false
		a.trackMenuOpen = !a.trackMenuOpen
		a.subMenuScrollY = 0
		a.onlineSubOpen = false
	})

	a.drawPillButton(qualBtn, qualPillText, -1, 12, a.getHover("pl:qual"), a.qualityMenuOpen, accent)
	a.registerHit("pl:qual", qualBtn, true, func(_, _ float32) {
		a.trackMenuOpen = false
		a.episodeMenuOpen = false
		a.qualityMenuOpen = !a.qualityMenuOpen
		if a.qualityMenuOpen {
			a.qualityMenuVersion = ""
		}
	})

	// Floating Audio Track & Speed Popover / Quality Popover / Episodes Popover
	if a.trackMenuOpen {
		a.renderTrackPopover(trkBtn.X+38, cy-14, snap)
	}
	if a.qualityMenuOpen {
		a.renderQualityPopover(qualBtn.X+qualBtn.W, cy-14, snap)
	}
	if a.episodeMenuOpen && len(a.playlist) > 1 {
		a.renderEpisodePopover(epListBtn.X+epListBtn.W, cy-14)
	}
}

type subColorOption struct {
	id    string
	color winui.Color
}

var subtitleColorOptions = []subColorOption{
	{id: "white", color: winui.RGBA(255, 255, 255, 0.98)},
	{id: "yellow", color: winui.RGBA(255, 216, 77, 0.98)},
	{id: "cyan", color: winui.RGBA(103, 232, 249, 0.98)},
	{id: "green", color: winui.RGBA(134, 239, 172, 0.98)},
	{id: "orange", color: winui.RGBA(253, 186, 116, 0.98)},
}

func subtitleColorFromID(id string) winui.Color {
	for _, opt := range subtitleColorOptions {
		if opt.id == id {
			return opt.color
		}
	}
	return subtitleColorOptions[0].color
}

func (a *App) renderSubtitleOverlay(text string, w, h float32, showOSD bool) {
	baseSize := float32(22)
	if w < 700 {
		baseSize = 18
	} else if winui.IsFullscreen() || w >= 1600 {
		baseSize = 26
	}
	subScale := a.settings.SubSize
	if subScale < 0.70 || subScale > 1.75 {
		subScale = 1.0
	}
	fontSize := baseSize * subScale
	maxTextW := w - 120
	if maxTextW > 960 {
		maxTextW = 960
	}
	if maxTextW < 260 {
		maxTextW = 260
	}

	// Measure tight horizontal width across lines so the dark cinema pill hugs the text cleanly
	maxLineW := float32(0)
	for _, ln := range strings.Split(text, "\n") {
		lw := winui.MeasureTextWidth(ln, fontSize, 600)
		if lw > maxLineW {
			maxLineW = lw
		}
	}
	if maxLineW > maxTextW {
		maxLineW = maxTextW
	}
	if maxLineW < 60 {
		maxLineW = 60
	}

	textH := winui.MeasureTextHeight(text, maxTextW, fontSize, 600, true)
	if textH < fontSize*1.4 {
		textH = fontSize * 1.4
	}

	padX := float32(22)
	padY := float32(10)
	boxW := maxLineW + padX*2
	boxH := textH + padY*2
	bottomMargin := float32(38)
	if showOSD {
		bottomMargin = 122
	}

	boxX := (w - boxW) * 0.5
	boxY := h - bottomMargin - boxH
	if boxY < 40 {
		boxY = 40
	}
	boxR := winui.Rect{X: boxX, Y: boxY, W: boxW, H: boxH}
	winui.FillRoundedRect(boxR, 10, winui.RGBA(0, 0, 0, 0.72))

	textR := winui.Rect{X: boxX + padX, Y: boxY + padY, W: maxLineW, H: textH + 2}
	shadowR := winui.Rect{X: textR.X, Y: textR.Y + 1.5, W: textR.W, H: textR.H}
	winui.DrawText(text, shadowR, fontSize, 600, winui.RGBA(0, 0, 0, 0.88), winui.AlignCenter, winui.VAlignCenter, true, true)
	winui.DrawText(text, textR, fontSize, 600, subtitleColorFromID(a.settings.SubColor), winui.AlignCenter, winui.VAlignCenter, true, true)
}

func formatLanguageName(lang string) string {
	code := strings.ToLower(strings.TrimSpace(lang))
	if i := strings.IndexAny(code, "-_"); i > 0 {
		code = code[:i]
	}
	switch code {
	case "fa", "fas", "per":
		return "فارسی"
	case "en", "eng":
		return "انگلیسی"
	case "ar", "ara":
		return "عربی"
	case "fr", "fre", "fra":
		return "فرانسوی"
	case "de", "ger", "deu":
		return "آلمانی"
	case "es", "spa":
		return "اسپانیایی"
	case "tr", "tur":
		return "ترکی"
	case "ru", "rus":
		return "روسی"
	case "ja", "jpn":
		return "ژاپنی"
	case "ko", "kor":
		return "کره‌ای"
	case "it", "ita":
		return "ایتالیایی"
	case "zh", "chi", "zho":
		return "چینی"
	case "pt", "por":
		return "پرتغالی"
	case "hi", "hin":
		return "هندی"
	case "nl", "dut", "nld":
		return "هلندی"
	case "sv", "swe":
		return "سوئدی"
	case "pl", "pol":
		return "لهستانی"
	case "ku", "kur":
		return "کردی"
	case "ur", "urd":
		return "اردو"
	case "und", "":
		return ""
	default:
		return strings.ToUpper(code)
	}
}

func isPersianSubTrack(trk player.Track) bool {
	lang := strings.ToLower(strings.TrimSpace(trk.Language))
	title := strings.ToLower(trk.Title)
	return lang == "fa" || lang == "fas" || lang == "per" ||
		strings.Contains(title, "persian") || strings.Contains(title, "farsi") || strings.Contains(trk.Title, "فارسی")
}

func isEnglishSubTrack(trk player.Track) bool {
	lang := strings.ToLower(strings.TrimSpace(trk.Language))
	title := strings.ToLower(trk.Title)
	return lang == "en" || lang == "eng" ||
		strings.Contains(title, "english") || strings.Contains(trk.Title, "انگلیسی")
}

func formatTrackLabel(trk player.Track, prefix string, idx int) string {
	title := strings.TrimSpace(trk.Title)
	langName := formatLanguageName(trk.Language)
	var base string
	switch {
	case title != "" && langName != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(langName)):
		base = fmt.Sprintf("%s (%s)", title, langName)
	case title != "":
		base = title
	case langName != "":
		base = langName
	default:
		base = fmt.Sprintf("%s %d", prefix, idx+1)
	}
	if trk.Forced {
		base += " • اجباری"
	}
	if prefix == "زیرنویس" && player.IsBitmapSubCodec(trk.Codec) {
		base += " • تصویری"
	}
	return base
}

func (a *App) renderTrackPopover(rightEdgeX, bottomY float32, snap player.Snapshot) {
	accent := a.theme.Preset.Accent
	popW := float32(328)
	if float32(a.width)-32 < popW {
		popW = float32(a.width) - 32
	}
	speeds := []float64{0.5, 0.75, 1.0, 1.25, 1.5, 2.0}

	// Build sorted display copy of ALL subtitle tracks (Persian first, then English, then original order),
	// preserving each track's real RelativeIndex and disambiguating duplicate labels.
	type subDisplay struct {
		track player.Track
		label string
	}
	sortedRaw := append([]player.Track(nil), snap.SubTracks...)
	sort.SliceStable(sortedRaw, func(i, j int) bool {
		rank := func(t player.Track) int {
			if isPersianSubTrack(t) {
				return 0
			}
			if isEnglishSubTrack(t) {
				return 1
			}
			return 2
		}
		return rank(sortedRaw[i]) < rank(sortedRaw[j])
	})
	lblCounts := make(map[string]int, len(sortedRaw))
	for i, trk := range sortedRaw {
		lbl := formatTrackLabel(trk, "زیرنویس", i)
		lblCounts[lbl]++
	}
	seenLbl := make(map[string]int, len(sortedRaw))
	subList := make([]subDisplay, len(sortedRaw))
	for i, trk := range sortedRaw {
		lbl := formatTrackLabel(trk, "زیرنویس", i)
		if lblCounts[lbl] > 1 {
			seenLbl[lbl]++
			lbl = fmt.Sprintf("%s %d", lbl, seenLbl[lbl])
		}
		subList[i] = subDisplay{track: trk, label: lbl}
	}

	const rowH = float32(26)
	const rowStep = float32(30)
	subRows := 0
	if len(subList) > 0 || snap.ExtSubName != "" {
		subRows = 1 // "Off" row
	}
	if snap.ExtSubName != "" {
		subRows++ // External subtitle row
	}
	subRows += len(subList)
	totalSubH := float32(subRows) * rowStep
	if subRows == 0 {
		totalSubH = 30
	}

	audList := snap.AudioTracks
	if len(audList) > 12 {
		audList = audList[:12]
	}
	audioRows := len(audList)
	if audioRows == 0 {
		audioRows = 1
	}

	const tabBarH = float32(42)
	const maxSubViewH = float32(210)
	fixedChrome := tabBarH + float32(40) + float32(38) + float32(44) + float32(audioRows)*32 + float32(66)
	availSubH := bottomY - 16 - fixedChrome
	if availSubH < 90 {
		availSubH = 90
	}
	if availSubH > maxSubViewH {
		availSubH = maxSubViewH
	}
	subViewH := totalSubH
	if subViewH > availSubH {
		subViewH = availSubH
	}

	var popH float32
	if a.onlineSubOpen {
		popH = 382
		if popH > bottomY-20 {
			popH = bottomY - 20
		}
		if popH < 240 {
			popH = 240
		}
		a.subMenuMaxScroll = 0
	} else if a.trackMenuTab == 1 {
		popH = tabBarH + 286
		a.subMenuMaxScroll = 0
		a.onlineSubMaxScr = 0
	} else {
		popH = fixedChrome + subViewH
		a.onlineSubMaxScr = 0
	}
	popX := rightEdgeX - popW
	if popX+popW > float32(a.width)-16 {
		popX = float32(a.width) - 16 - popW
	}
	if popX < 16 {
		popX = 16
	}
	popY := bottomY - popH
	if popY < 16 {
		popY = 16
	}
	popR := winui.Rect{X: popX, Y: popY, W: popW, H: popH}

	winui.FillRoundedRect(popR, 14, ColDrawer)
	winui.StrokeRoundedRect(popR, 14, 1.0, ColBorderHi)
	a.registerHit("pl:pop", popR, false, func(_, _ float32) {})

	if a.onlineSubOpen {
		a.renderOnlineSubPopover(popR, accent)
		return
	}

	// Compact 2-Tab Switcher
	tabW := (popW - 28) * 0.5
	tabTrackR := winui.Rect{X: popX + 14 + tabW + 4, Y: popY + 12, W: tabW - 2, H: 28}
	tabSubR := winui.Rect{X: popX + 14, Y: popY + 12, W: tabW - 2, H: 28}
	a.drawPillButton(tabTrackR, "صدا و زیرنویس", -1, 11.5, a.getHover("pl:pop:tab0"), a.trackMenuTab == 0, accent)
	a.drawPillButton(tabSubR, "تنظیمات زیرنویس", -1, 11.5, a.getHover("pl:pop:tab1"), a.trackMenuTab == 1, accent)
	a.registerHit("pl:pop:tab0", tabTrackR, true, func(_, _ float32) {
		a.trackMenuTab = 0
		a.subMenuScrollY = 0
		a.onlineSubOpen = false
	})
	a.registerHit("pl:pop:tab1", tabSubR, true, func(_, _ float32) {
		a.trackMenuTab = 1
		a.subMenuScrollY = 0
		a.onlineSubOpen = false
	})

	y := popY + tabBarH + 10
	winui.FillRect(winui.Rect{X: popX + 14, Y: y - 4, W: popW - 28, H: 1}, ColBorder)
	y += 8

	if a.trackMenuTab == 1 {
		// 1. Subtitle Size
		szHdr := "سایز زیرنویس"
		winui.DrawText(szHdr, winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 18}, 11.5, 700, ColTextMuted, alignRightEdge(szHdr), winui.VAlignCenter, false, true)
		y += 24
		curSz := a.settings.SubSize
		if curSz < 0.70 || curSz > 1.75 {
			curSz = 1.0
		}
		btnSzW := float32(44)
		valW := popW - 32 - btnSzW*2 - 16
		minusR := winui.Rect{X: popX + 16, Y: y, W: btnSzW, H: 30}
		valR := winui.Rect{X: minusR.X + btnSzW + 8, Y: y, W: valW, H: 30}
		plusR := winui.Rect{X: valR.X + valW + 8, Y: y, W: btnSzW, H: 30}
		a.drawPillButton(minusR, "−", -1, 16, a.getHover("pl:sub:sz-"), false, accent)
		a.drawPillButton(valR, fmt.Sprintf("%d%%", int(curSz*100+0.5)), -1, 12.5, a.getHover("pl:sub:sz0"), false, accent)
		a.drawPillButton(plusR, "+", -1, 16, a.getHover("pl:sub:sz+"), false, accent)
		a.registerHit("pl:sub:sz-", minusR, true, func(_, _ float32) {
			next := curSz - 0.10
			if next < 0.70 {
				next = 0.70
			}
			s := a.settings
			s.SubSize = float32(int(next*100+0.5)) / 100.0
			a.applySettings(s)
		})
		a.registerHit("pl:sub:sz0", valR, true, func(_, _ float32) {
			s := a.settings
			s.SubSize = 1.0
			a.applySettings(s)
		})
		a.registerHit("pl:sub:sz+", plusR, true, func(_, _ float32) {
			next := curSz + 0.10
			if next > 1.70 {
				next = 1.70
			}
			s := a.settings
			s.SubSize = float32(int(next*100+0.5)) / 100.0
			a.applySettings(s)
		})
		y += 42

		// 2. Subtitle Color Swatches
		colHdr := "رنگ زیرنویس"
		winui.DrawText(colHdr, winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 18}, 11.5, 700, ColTextMuted, alignRightEdge(colHdr), winui.VAlignCenter, false, true)
		y += 26
		swSz := float32(30)
		gap := (popW - 32 - float32(len(subtitleColorOptions))*swSz) / float32(len(subtitleColorOptions)-1)
		if gap > 18 {
			gap = 18
		}
		totalSwW := float32(len(subtitleColorOptions))*swSz + float32(len(subtitleColorOptions)-1)*gap
		sx := popX + (popW-totalSwW)*0.5
		curCol := a.settings.SubColor
		if curCol == "" {
			curCol = "white"
		}
		for _, opt := range subtitleColorOptions {
			swR := winui.Rect{X: sx, Y: y, W: swSz, H: swSz}
			swCX := swR.X + swSz*0.5
			swCY := swR.Y + swSz*0.5
			active := opt.id == curCol
			hov := a.getHover("pl:sub:col:" + opt.id)
			if active || hov > 0.05 {
				ringCol := accent.WithAlpha(0.95)
				if !active {
					ringCol = ColBorderHi
				}
				winui.FillCircle(swCX, swCY, swSz*0.5+3, ringCol)
			}
			winui.FillCircle(swCX, swCY, swSz*0.5-1, opt.color)
			if active {
				winui.DrawIcon(winui.IconCheck, swCX, swCY, 12, 2.2, winui.RGBA(15, 15, 20, 0.92))
			}
			id := opt.id
			a.registerHit("pl:sub:col:"+id, swR, true, func(_, _ float32) {
				s := a.settings
				s.SubColor = id
				a.applySettings(s)
			})
			sx += swSz + gap
		}
		y += 44

		// 3. Subtitle Timing Offset
		tmHdr := "زمان‌بندی زیرنویس (G / H)"
		winui.DrawText(tmHdr, winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 18}, 11.5, 700, ColTextMuted, alignRightEdge(tmHdr), winui.VAlignCenter, false, true)
		y += 24
		tmBtnW := float32(62)
		tmValW := popW - 32 - tmBtnW*2 - 16
		tmMinusR := winui.Rect{X: popX + 16, Y: y, W: tmBtnW, H: 30}
		tmValR := winui.Rect{X: tmMinusR.X + tmBtnW + 8, Y: y, W: tmValW, H: 30}
		tmPlusR := winui.Rect{X: tmValR.X + tmValW + 8, Y: y, W: tmBtnW, H: 30}
		a.drawPillButton(tmMinusR, "−0.5s", -1, 11.5, a.getHover("pl:sub:tm-"), false, accent)
		a.drawPillButton(tmValR, fmt.Sprintf("%+.1fs", snap.SubOffset), -1, 12.5, a.getHover("pl:sub:tm0"), false, accent)
		a.drawPillButton(tmPlusR, "+0.5s", -1, 11.5, a.getHover("pl:sub:tm+"), false, accent)
		a.registerHit("pl:sub:tm-", tmMinusR, true, func(_, _ float32) {
			a.player.AdjustSubtitleOffset(-0.5)
		})
		a.registerHit("pl:sub:tm0", tmValR, true, func(_, _ float32) {
			a.player.SetSubtitleOffset(0)
		})
		a.registerHit("pl:sub:tm+", tmPlusR, true, func(_, _ float32) {
			a.player.AdjustSubtitleOffset(0.5)
		})
		y += 42

		// 4. Playback Speed (also available here for quick access)
		winui.FillRect(winui.Rect{X: popX + 16, Y: y - 4, W: popW - 32, H: 1}, ColBorder)
		y += 6
		spdHdr := "سرعت پخش"
		winui.DrawText(spdHdr, winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 16}, 11, 700, ColTextMuted, alignRightEdge(spdHdr), winui.VAlignCenter, false, true)
		y += 22
		segW := (popW - 32 - float32(len(speeds)-1)*5) / float32(len(speeds))
		for i, s := range speeds {
			sr := winui.Rect{X: popX + 16 + float32(i)*(segW+5), Y: y, W: segW, H: 26}
			active := absf(s-snap.Speed) < 0.04
			a.drawPillButton(sr, fmt.Sprintf("%.2gx", s), -1, 11, a.getHover(fmt.Sprintf("pl:pop:spd2:%d", i)), active, accent)
			spd := s
			a.registerHit(fmt.Sprintf("pl:pop:spd2:%d", i), sr, true, func(_, _ float32) {
				a.player.SetSpeed(spd)
			})
		}
		return
	}

	// Tab 0: SUBTITLES section (scrollable so ALL embedded tracks are accessible)
	subHdr := "زیرنویس (C)"
	if len(snap.SubTracks) > 0 {
		subHdr = fmt.Sprintf("زیرنویس (%d) — کلید C", len(snap.SubTracks))
	}
	winui.DrawText(subHdr, winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 18}, 11, 700, ColTextMuted, alignRightEdge(subHdr), winui.VAlignCenter, false, true)
	y += 22

	if len(snap.SubTracks) == 0 && snap.ExtSubName == "" {
		a.subMenuMaxScroll = 0
		a.subMenuScrollY = 0
		a.subMenuRect = winui.Rect{}
		noSub := "زیرنویس داخلی ندارد"
		winui.DrawText(noSub, winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 26}, 12.5, 500, ColTextDim, alignRightEdge(noSub), winui.VAlignCenter, false, true)
		y += subViewH
	} else {
		listClip := winui.Rect{X: popX + 8, Y: y, W: popW - 16, H: subViewH}
		a.subMenuRect = listClip
		maxScroll := totalSubH - subViewH
		if maxScroll < 0 {
			maxScroll = 0
		}
		a.subMenuMaxScroll = maxScroll
		if a.subMenuScrollY < 0 {
			a.subMenuScrollY = 0
		} else if a.subMenuScrollY > maxScroll {
			a.subMenuScrollY = maxScroll
		}

		sbPad := float32(0)
		if maxScroll > 0 {
			sbPad = 7
		}
		rowW := popW - 20 - sbPad

		winui.PushRectClip(listClip)
		ry := y - a.subMenuScrollY

		registerClippedRow := func(id string, fullR winui.Rect, fn func(_, _ float32)) {
			top := fullR.Y
			if top < listClip.Y {
				top = listClip.Y
			}
			bot := fullR.Y + fullR.H
			if bot > listClip.Y+listClip.H {
				bot = listClip.Y + listClip.H
			}
			if bot > top {
				a.registerHit(id, winui.Rect{X: fullR.X, Y: top, W: fullR.W, H: bot - top}, true, fn)
			}
		}

		// Off row
		offR := winui.Rect{X: popX + 10, Y: ry, W: rowW, H: rowH}
		offHov := a.getHover("pl:pop:sub:off")
		offActive := snap.SubIndex < 0 && !snap.ExtSubActive
		if offActive || offHov > 0.05 {
			bg := winui.RGBA(255, 255, 255, 0.08*offHov)
			if offActive {
				bg = accent.WithAlpha(0.18)
			}
			winui.FillRoundedRect(offR, 8, bg)
		}
		if offActive {
			winui.DrawIcon(winui.IconCheck, offR.X+16, offR.Y+13, 12, 2.0, accent)
		}
		winui.DrawText("خاموش", winui.Rect{X: offR.X + 32, Y: offR.Y, W: offR.W - 40, H: rowH}, 12.5, 500, ColText, alignRightEdge("خاموش"), winui.VAlignCenter, false, true)
		registerClippedRow("pl:pop:sub:off", offR, func(_, _ float32) {
			a.player.SetSubtitleTrack(-1)
			a.trackMenuOpen = false
		})
		ry += rowStep

		// External loaded subtitle row (if any)
		if snap.ExtSubName != "" {
			extR := winui.Rect{X: popX + 10, Y: ry, W: rowW, H: rowH}
			extHov := a.getHover("pl:pop:sub:ext")
			if snap.ExtSubActive || extHov > 0.05 {
				bg := winui.RGBA(255, 255, 255, 0.08*extHov)
				if snap.ExtSubActive {
					bg = accent.WithAlpha(0.18)
				}
				winui.FillRoundedRect(extR, 8, bg)
			}
			if snap.ExtSubActive {
				winui.DrawIcon(winui.IconCheck, extR.X+16, extR.Y+13, 12, 2.0, accent)
			}
			extLbl := "فایل: " + snap.ExtSubName
			winui.DrawText(extLbl, winui.Rect{X: extR.X + 32, Y: extR.Y, W: extR.W - 40, H: rowH}, 12, 500, ColText, alignRightEdge(extLbl), winui.VAlignCenter, false, true)
			registerClippedRow("pl:pop:sub:ext", extR, func(_, _ float32) {
				a.player.SelectExternalSubtitle()
				a.trackMenuOpen = false
			})
			ry += rowStep
		}

		for _, sd := range subList {
			trk := sd.track
			rowR := winui.Rect{X: popX + 10, Y: ry, W: rowW, H: rowH}
			rowID := fmt.Sprintf("pl:pop:sub:%d", trk.RelativeIndex)
			if ry+rowH >= listClip.Y-4 && ry <= listClip.Y+listClip.H+4 {
				hov := a.getHover(rowID)
				active := !snap.ExtSubActive && trk.RelativeIndex == snap.SubIndex
				if active || hov > 0.05 {
					bg := winui.RGBA(255, 255, 255, 0.08*hov)
					if active {
						bg = accent.WithAlpha(0.18)
					}
					winui.FillRoundedRect(rowR, 8, bg)
				}
				if active {
					winui.DrawIcon(winui.IconCheck, rowR.X+16, rowR.Y+13, 12, 2.0, accent)
				}
				winui.DrawText(sd.label, winui.Rect{X: rowR.X + 32, Y: rowR.Y, W: rowR.W - 40, H: rowH}, 12, 500, ColText, alignRightEdge(sd.label), winui.VAlignCenter, false, true)
				idx := trk.RelativeIndex
				registerClippedRow(rowID, rowR, func(_, _ float32) {
					a.player.SetSubtitleTrack(idx)
					a.trackMenuOpen = false
				})
			}
			ry += rowStep
		}
		winui.PopRectClip()

		// Sleek 3px scrollbar indicator when list overflows
		if maxScroll > 0 {
			trackX := popX + popW - 11
			trackH := subViewH - 4
			trackY := y + 2
			winui.FillRoundedRect(winui.Rect{X: trackX, Y: trackY, W: 3, H: trackH}, 1.5, winui.RGBA(255, 255, 255, 0.08))
			thumbH := trackH * (subViewH / totalSubH)
			if thumbH < 22 {
				thumbH = 22
			}
			thumbY := trackY + (trackH-thumbH)*(a.subMenuScrollY/maxScroll)
			winui.FillRoundedRect(winui.Rect{X: trackX, Y: thumbY, W: 3, H: thumbH}, 1.5, accent.WithAlpha(0.75))
		}
		y += subViewH
	}

	// Online Search + Local .srt/.vtt file picker buttons
	halfBtnW := (popW - 28 - 8) * 0.5
	loadSubR := winui.Rect{X: popX + 14, Y: y + 2, W: halfBtnW, H: 30}
	onlineBtnR := winui.Rect{X: loadSubR.X + halfBtnW + 8, Y: y + 2, W: halfBtnW, H: 30}
	a.drawPillButton(onlineBtnR, "جستجوی آنلاین", winui.IconSearch, 11.5, a.getHover("pl:pop:sub:online"), true, accent)
	a.drawPillButton(loadSubR, "فایل (.srt)", -1, 11.5, a.getHover("pl:pop:sub:load"), false, accent)
	a.registerHit("pl:pop:sub:online", onlineBtnR, true, func(_, _ float32) {
		a.openOnlineSubtitleSearch(false)
	})
	a.registerHit("pl:pop:sub:load", loadSubR, true, func(_, _ float32) {
		a.trackMenuOpen = false
		a.pickAndLoadExternalSubtitle()
	})
	y += 38

	y += 6
	winui.FillRect(winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 1}, ColBorder)
	y += 10

	// 2. AUDIO TRACKS section
	audHdr := "صدا"
	winui.DrawText(audHdr, winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 18}, 11, 700, ColTextMuted, alignRightEdge(audHdr), winui.VAlignCenter, false, true)
	y += 22

	if len(audList) == 0 {
		defAud := "صدای پیش‌فرض"
		winui.DrawText(defAud, winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 28}, 13, 500, ColTextDim, alignRightEdge(defAud), winui.VAlignCenter, false, true)
		y += 32
	} else {
		for i, trk := range audList {
			lbl := formatTrackLabel(trk, "Audio Track", i)
			rowR := winui.Rect{X: popX + 10, Y: y, W: popW - 20, H: 28}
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
				winui.DrawIcon(winui.IconCheck, rowR.X+16, rowR.Y+14, 12, 2.0, accent)
			}
			winui.DrawText(lbl, winui.Rect{X: rowR.X + 32, Y: rowR.Y, W: rowR.W - 40, H: 28}, 13, 500, ColText, winui.AlignLeading, winui.VAlignCenter, false, true)
			idx := i
			a.registerHit(rowID, rowR, true, func(_, _ float32) {
				a.player.SetAudioTrack(idx)
				a.trackMenuOpen = false
			})
			y += 32
		}
	}

	y += 6
	winui.FillRect(winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 1}, ColBorder)
	y += 10
	spdHdr := "سرعت پخش"
	winui.DrawText(spdHdr, winui.Rect{X: popX + 16, Y: y, W: popW - 32, H: 16}, 11, 700, ColTextMuted, alignRightEdge(spdHdr), winui.VAlignCenter, false, true)
	y += 22

	segW := (popW - 32 - float32(len(speeds)-1)*5) / float32(len(speeds))
	for i, s := range speeds {
		sr := winui.Rect{X: popX + 16 + float32(i)*(segW+5), Y: y, W: segW, H: 26}
		active := absf(s-snap.Speed) < 0.04
		a.drawPillButton(sr, fmt.Sprintf("%.2gx", s), -1, 11, a.getHover(fmt.Sprintf("pl:pop:spd:%d", i)), active, accent)
		spd := s
		a.registerHit(fmt.Sprintf("pl:pop:spd:%d", i), sr, true, func(_, _ float32) {
			a.player.SetSpeed(spd)
		})
	}
}

func (a *App) renderOnlineSubPopover(popR winui.Rect, accent winui.Color) {
	popX, popY, popW, popH := popR.X, popR.Y, popR.W, popR.H

	// Header: Back pill (left) + Title (right)
	backR := winui.Rect{X: popX + 12, Y: popY + 12, W: 76, H: 28}
	a.drawPillButton(backR, "بازگشت", winui.IconBack, 11, a.getHover("pl:osub:back"), false, accent)
	a.registerHit("pl:osub:back", backR, true, func(_, _ float32) {
		a.onlineSubOpen = false
	})
	hdrText := "زیرنویس آنلاین (Subf2m + OpenSub)"
	winui.DrawText(hdrText, winui.Rect{X: backR.X + backR.W + 8, Y: popY + 12, W: popW - backR.W - 32, H: 28}, 11.5, 700, ColText, alignRightEdge(hdrText), winui.VAlignCenter, false, true)

	sepY := popY + 48
	winui.FillRect(winui.Rect{X: popX + 14, Y: sepY, W: popW - 28, H: 1}, ColBorder)

	a.dataMu.Lock()
	loading := a.onlineSubLoading
	errMsg := a.onlineSubErr
	results := a.onlineSubResults
	busyURL := a.onlineSubBusyURL
	a.dataMu.Unlock()

	contentY := sepY + 10
	contentH := popY + popH - contentY - 12

	if loading {
		a.onlineSubMaxScr = 0
		a.onlineSubRect = winui.Rect{}
		cx := popX + popW*0.5
		cy := contentY + contentH*0.5 - 12
		winui.DrawSpinner(cx, cy, 16, 2.8, a.spinAngle, accent)
		msg := "در حال جستجوی زیرنویس فارسی و انگلیسی..."
		winui.DrawText(msg, winui.Rect{X: popX + 16, Y: cy + 24, W: popW - 32, H: 24}, 12, 500, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, true)
		return
	}

	if errMsg != "" || len(results) == 0 {
		a.onlineSubMaxScr = 0
		a.onlineSubRect = winui.Rect{}
		msg := errMsg
		if msg == "" {
			msg = "زیرنویسی برای این عنوان پیدا نشد"
		}
		winui.DrawText(msg, winui.Rect{X: popX + 16, Y: contentY + contentH*0.5 - 32, W: popW - 32, H: 28}, 12, 500, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, true, true)
		retryR := winui.Rect{X: popX + (popW-120)*0.5, Y: contentY + contentH*0.5 + 8, W: 120, H: 32}
		a.drawPillButton(retryR, "تلاش مجدد", winui.IconRefresh, 11.5, a.getHover("pl:osub:retry"), true, accent)
		a.registerHit("pl:osub:retry", retryR, true, func(_, _ float32) {
			a.openOnlineSubtitleSearch(true)
		})
		return
	}

	const itemH = float32(46)
	const itemStep = float32(52)
	totalH := float32(len(results)) * itemStep
	listClip := winui.Rect{X: popX + 8, Y: contentY, W: popW - 16, H: contentH}
	a.onlineSubRect = listClip
	maxScr := totalH - contentH
	if maxScr < 0 {
		maxScr = 0
	}
	a.onlineSubMaxScr = maxScr
	if a.onlineSubScrollY < 0 {
		a.onlineSubScrollY = 0
	} else if a.onlineSubScrollY > maxScr {
		a.onlineSubScrollY = maxScr
	}

	sbPad := float32(0)
	if maxScr > 0 {
		sbPad = 7
	}
	rowW := popW - 22 - sbPad

	winui.PushRectClip(listClip)
	ry := contentY - a.onlineSubScrollY
	for i, res := range results {
		rowR := winui.Rect{X: popX + 11, Y: ry, W: rowW, H: itemH}
		if ry+itemH >= listClip.Y-4 && ry <= listClip.Y+listClip.H+4 {
			rowID := fmt.Sprintf("pl:osub:r:%d", i)
			hov := a.getHover(rowID)
			isBusy := busyURL == res.DownloadURL
			bg := lerpColor(winui.RGBA(255, 255, 255, 0.045), winui.RGBA(255, 255, 255, 0.11), hov)
			if isBusy {
				bg = accent.WithAlpha(0.22)
			}
			winui.FillRoundedRect(rowR, 10, bg)
			border := ColBorder
			if res.Language == "fa" && hov > 0.05 {
				border = accent.WithAlpha(0.55)
			} else if isBusy {
				border = accent.WithAlpha(0.85)
			}
			winui.StrokeRoundedRect(rowR, 10, 1.0, border)

			// Language badge on left
			badgeBg := winui.RGBA(255, 255, 255, 0.12)
			badgeFg := ColTextMuted
			if res.Language == "fa" {
				badgeBg = accent.WithAlpha(0.24)
				badgeFg = ColText
			}
			badgeR := winui.Rect{X: rowR.X + 8, Y: rowR.Y + 6, W: 52, H: 18}
			winui.FillRoundedRect(badgeR, 9, badgeBg)
			winui.DrawText(res.LangLabel, badgeR, 10, 700, badgeFg, winui.AlignCenter, winui.VAlignCenter, false, true)

			// Provider label bottom-left
			provShort := res.Provider
			if provShort == "OpenSubtitles" {
				provShort = "OpenSub"
			}
			winui.DrawText(provShort, winui.Rect{X: rowR.X + 8, Y: rowR.Y + 25, W: 58, H: 16}, 9.5, 500, ColTextDim, winui.AlignLeading, winui.VAlignCenter, false, false)

			// Release title on right
			relText := res.Release
			if isBusy {
				relText = "در حال دانلود و فعال‌سازی..."
				winui.DrawSpinner(rowR.X+rowW-18, rowR.Y+itemH*0.5, 7, 1.8, a.spinAngle, accent)
			}
			textW := rowW - 76
			if isBusy {
				textW -= 24
			}
			winui.DrawText(relText, winui.Rect{X: rowR.X + 68, Y: rowR.Y + 6, W: textW, H: itemH - 12}, 11, 500, ColText, alignRightEdge(relText), winui.VAlignCenter, false, true)

			top := rowR.Y
			if top < listClip.Y {
				top = listClip.Y
			}
			bot := rowR.Y + rowR.H
			if bot > listClip.Y+listClip.H {
				bot = listClip.Y + listClip.H
			}
			if bot > top {
				rCopy := res
				a.registerHit(rowID, winui.Rect{X: rowR.X, Y: top, W: rowR.W, H: bot - top}, true, func(_, _ float32) {
					a.applyOnlineSubtitle(rCopy)
				})
			}
		}
		ry += itemStep
	}
	winui.PopRectClip()

	if maxScr > 0 {
		trackX := popX + popW - 11
		trackH := contentH - 4
		trackY := contentY + 2
		winui.FillRoundedRect(winui.Rect{X: trackX, Y: trackY, W: 3, H: trackH}, 1.5, winui.RGBA(255, 255, 255, 0.08))
		thumbH := trackH * (contentH / totalH)
		if thumbH < 24 {
			thumbH = 24
		}
		thumbY := trackY + (trackH-thumbH)*(a.onlineSubScrollY/maxScr)
		winui.FillRoundedRect(winui.Rect{X: trackX, Y: thumbY, W: 3, H: thumbH}, 1.5, accent.WithAlpha(0.75))
	}
}

func versionShortLabelFA(kind string) string {
	switch kind {
	case "dubbed":
		return "دوبله"
	case "hardsub":
		return "زیرنویس"
	case "original":
		return "زبان اصلی"
	default:
		return "سایر"
	}
}

func versionTabLabelFA(kind string) string {
	switch kind {
	case "dubbed":
		return "دوبله فارسی"
	case "hardsub":
		return "زیرنویس چسبیده"
	case "original":
		return "زبان اصلی"
	default:
		return "سایر"
	}
}

func (a *App) activeQualityPillLabel(snap player.Snapshot) string {
	resText := ""
	verText := ""
	if a.qualityIdx >= 0 && a.qualityIdx < len(a.qualityOptions) {
		opt := a.qualityOptions[a.qualityIdx]
		if opt.Resolution == 2160 {
			resText = "4K"
		} else if opt.Resolution > 0 {
			resText = fmt.Sprintf("%dp", opt.Resolution)
		} else if opt.ShortLabel != "" {
			resText = opt.ShortLabel
		}
		if opt.AudioKind != "" {
			verText = versionShortLabelFA(opt.AudioKind)
		}
	}
	if resText == "" {
		h := snap.SourceHeight
		if h == 0 {
			h = snap.VideoHeight
		}
		if h >= 2000 || snap.SourceWidth >= 3600 {
			resText = "4K"
		} else if h > 0 {
			resText = fmt.Sprintf("%dp", h)
		}
	}
	switch {
	case resText != "" && verText != "":
		return resText + " · " + verText
	case resText != "":
		return resText
	case verText != "":
		return verText
	default:
		return "کیفیت"
	}
}

func stripVersionSuffixFromOptionLabel(lbl string) string {
	for _, suf := range []string{" — دوبله", " — زیرنویس", " — زبان اصلی"} {
		lbl = strings.Replace(lbl, suf, "", 1)
	}
	return strings.TrimSpace(lbl)
}

func (a *App) renderQualityPopover(rightEdgeX, bottomY float32, snap player.Snapshot) {
	accent := a.theme.Preset.Accent
	popW := float32(320)
	if float32(a.width)-32 < popW {
		popW = float32(a.width) - 32
	}

	opts := a.qualityOptions

	// Collect distinct version kinds in canonical order (dubbed, hardsub, original, other)
	hasKind := make(map[string]bool)
	for _, o := range opts {
		k := o.AudioKind
		if k == "" {
			k = "other"
		}
		hasKind[k] = true
	}
	var versions []string
	for _, k := range []string{"dubbed", "hardsub", "original", "other"} {
		if hasKind[k] {
			versions = append(versions, k)
		}
	}
	showVersionTabs := len(versions) > 1

	activeVer := a.qualityMenuVersion
	if showVersionTabs {
		valid := false
		for _, v := range versions {
			if v == activeVer {
				valid = true
				break
			}
		}
		if !valid {
			if a.qualityIdx >= 0 && a.qualityIdx < len(opts) {
				ak := opts[a.qualityIdx].AudioKind
				if ak == "" {
					ak = "other"
				}
				activeVer = ak
			} else {
				activeVer = versions[0]
			}
			a.qualityMenuVersion = activeVer
		}
	}

	var filteredIdxs []int
	for i, o := range opts {
		if !showVersionTabs {
			filteredIdxs = append(filteredIdxs, i)
			continue
		}
		k := o.AudioKind
		if k == "" {
			k = "other"
		}
		if k == activeVer {
			filteredIdxs = append(filteredIdxs, i)
		}
	}

	tabBarH := float32(0)
	if showVersionTabs {
		tabBarH = 38
	}

	maxRows := int((bottomY - 76 - tabBarH) / 36)
	if maxRows < 3 {
		maxRows = 3
	} else if maxRows > 10 {
		maxRows = 10
	}

	startPos := 0
	endPos := len(filteredIdxs)
	if len(filteredIdxs) > maxRows {
		endPos = maxRows
		for p, origIdx := range filteredIdxs {
			if origIdx == a.qualityIdx && p >= maxRows {
				startPos = p - maxRows + 1
				endPos = p + 1
				break
			}
		}
	}
	visCount := endPos - startPos
	hasOnlyOne := len(opts) <= 1

	popH := float32(44) + tabBarH + float32(visCount)*36 + float32(16)
	if hasOnlyOne {
		popH += 26
	}
	popX := rightEdgeX - popW
	if popX+popW > float32(a.width)-16 {
		popX = float32(a.width) - 16 - popW
	}
	if popX < 16 {
		popX = 16
	}
	popY := bottomY - popH
	if popY < 16 {
		popY = 16
	}
	popR := winui.Rect{X: popX, Y: popY, W: popW, H: popH}

	winui.FillRoundedRect(popR, 14, ColDrawer)
	winui.StrokeRoundedRect(popR, 14, 1.0, ColBorderHi)
	a.registerHit("pl:qpop", popR, false, func(_, _ float32) {})

	y := popY + 14
	hdr := "کیفیت و نسخه (Q)"
	srcW, srcH := snap.SourceWidth, snap.SourceHeight
	if srcW == 0 && srcH == 0 {
		srcW, srcH = snap.VideoWidth, snap.VideoHeight
	}
	if srcW > 0 && srcH > 0 {
		resTag := fmt.Sprintf("%d×%d", srcW, srcH)
		winui.DrawText(resTag, winui.Rect{X: popX + 16, Y: y, W: 88, H: 20}, 11, 600, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)
	}
	winui.DrawText(hdr, winui.Rect{X: popX + 106, Y: y, W: popW - 122, H: 20}, 12, 700, ColTextMuted, alignRightEdge(hdr), winui.VAlignCenter, false, true)
	y += 28

	if showVersionTabs {
		const tabGap = float32(6)
		tabW := (popW - 24 - float32(len(versions)-1)*tabGap) / float32(len(versions))
		// RTL order: first version (e.g. دوبله فارسی) on right
		for ti, ver := range versions {
			tx := popX + popW - 12 - float32(ti+1)*tabW - float32(ti)*tabGap
			tabR := winui.Rect{X: tx, Y: y, W: tabW, H: 28}
			tabLbl := versionTabLabelFA(ver)
			if len(versions) >= 3 {
				tabLbl = versionShortLabelFA(ver)
			}
			a.drawPillButton(tabR, tabLbl, -1, 11.5, a.getHover("pl:qver:"+ver), ver == activeVer, accent)
			vCopy := ver
			a.registerHit("pl:qver:"+vCopy, tabR, true, func(_, _ float32) {
				a.qualityMenuVersion = vCopy
			})
		}
		y += tabBarH
	}

	for p := startPos; p < endPos; p++ {
		i := filteredIdxs[p]
		opt := opts[i]
		rowR := winui.Rect{X: popX + 10, Y: y, W: popW - 20, H: 32}
		rowID := fmt.Sprintf("pl:qpop:%d", i)
		hov := a.getHover(rowID)
		active := i == a.qualityIdx

		if active {
			if a.theme.Preset.UseGradient {
				a.fillPresetGradient(rowR, 8, hov, 0.92)
				winui.StrokeRoundedRect(rowR, 8, 1.0, winui.RGBA(120, 148, 224, 0.45))
			} else {
				winui.FillRoundedRect(rowR, 8, accent.WithAlpha(0.18))
			}
		} else if hov > 0.05 {
			winui.FillRoundedRect(rowR, 8, winui.RGBA(255, 255, 255, 0.08*hov))
		}

		if active {
			chkCol := accent
			if a.theme.Preset.UseGradient {
				chkCol = ColText
			}
			winui.DrawIcon(winui.IconCheck, rowR.X+16, rowR.Y+16, 12, 2.0, chkCol)
		}
		rowLbl := opt.Label
		if showVersionTabs {
			rowLbl = stripVersionSuffixFromOptionLabel(rowLbl)
		}
		winui.DrawText(rowLbl, winui.Rect{X: rowR.X + 32, Y: rowR.Y, W: rowR.W - 44, H: 32},
			13, 600, ColText, alignRightEdge(rowLbl), winui.VAlignCenter, false, true)

		idx := i
		a.registerHit(rowID, rowR, true, func(_, _ float32) {
			a.switchQuality(idx)
		})
		y += 36
	}

	if hasOnlyOne {
		note := "کیفیت یا نسخه دیگری برای این مورد ثبت نشده"
		winui.DrawText(note, winui.Rect{X: popX + 16, Y: y + 2, W: popW - 32, H: 20},
			11, 400, ColTextDim, alignRightEdge(note), winui.VAlignCenter, false, true)
	}
}

func (a *App) scrollEpisodeMenuToActive() {
	const rowStep = float32(38)
	target := float32(a.playlistIdx)*rowStep - rowStep*2
	if target < 0 {
		target = 0
	}
	a.epMenuScrollY = target
}

func (a *App) renderEpisodePopover(rightEdgeX, bottomY float32) {
	accent := a.theme.Preset.Accent
	popW := float32(308)
	if float32(a.width)-32 < popW {
		popW = float32(a.width) - 32
	}

	const rowH = float32(34)
	const rowStep = float32(38)
	totalH := float32(len(a.playlist)) * rowStep
	maxListH := bottomY - 90
	if maxListH > 342 {
		maxListH = 342
	}
	if maxListH < 120 {
		maxListH = 120
	}
	listH := totalH
	if listH > maxListH {
		listH = maxListH
	}

	popH := float32(48) + listH + 14
	popX := rightEdgeX - popW
	if popX+popW > float32(a.width)-16 {
		popX = float32(a.width) - 16 - popW
	}
	if popX < 16 {
		popX = 16
	}
	popY := bottomY - popH
	if popY < 16 {
		popY = 16
	}
	popR := winui.Rect{X: popX, Y: popY, W: popW, H: popH}

	winui.FillRoundedRect(popR, 14, ColDrawer)
	winui.StrokeRoundedRect(popR, 14, 1.0, ColBorderHi)
	a.registerHit("pl:eppop", popR, false, func(_, _ float32) {})

	y := popY + 14
	countTag := fmt.Sprintf("%d قسمت", len(a.playlist))
	winui.DrawText(countTag, winui.Rect{X: popX + 16, Y: y, W: 76, H: 20}, 11.5, 600, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, true)
	hdr := "لیست قسمت‌ها (E)"
	winui.DrawText(hdr, winui.Rect{X: popX + 94, Y: y, W: popW - 110, H: 20}, 12, 700, ColTextMuted, alignRightEdge(hdr), winui.VAlignCenter, false, true)
	y += 30

	listClip := winui.Rect{X: popX + 8, Y: y, W: popW - 16, H: listH}
	a.epMenuRect = listClip
	maxScroll := totalH - listH
	if maxScroll < 0 {
		maxScroll = 0
	}
	a.epMenuMaxScroll = maxScroll
	if a.epMenuScrollY < 0 {
		a.epMenuScrollY = 0
	} else if a.epMenuScrollY > maxScroll {
		a.epMenuScrollY = maxScroll
	}

	sbPad := float32(0)
	if maxScroll > 0 {
		sbPad = 7
	}
	rowW := popW - 20 - sbPad

	winui.PushRectClip(listClip)
	ry := y - a.epMenuScrollY
	for i, ep := range a.playlist {
		rowR := winui.Rect{X: popX + 10, Y: ry, W: rowW, H: rowH}
		if rowR.Y+rowR.H >= listClip.Y-4 && rowR.Y <= listClip.Y+listClip.H+4 {
			rowID := fmt.Sprintf("pl:ep:%d", i)
			hov := a.getHover(rowID)
			active := i == a.playlistIdx

			if active {
				if a.theme.Preset.UseGradient {
					a.fillPresetGradient(rowR, 8, hov, 0.92)
					winui.StrokeRoundedRect(rowR, 8, 1.0, winui.RGBA(120, 148, 224, 0.45))
				} else {
					winui.FillRoundedRect(rowR, 8, accent.WithAlpha(0.18))
				}
			} else if hov > 0.05 {
				winui.FillRoundedRect(rowR, 8, winui.RGBA(255, 255, 255, 0.08*hov))
			}

			if active {
				chkCol := accent
				if a.theme.Preset.UseGradient {
					chkCol = ColText
				}
				winui.DrawIcon(winui.IconCheck, rowR.X+16, rowR.Y+rowH*0.5, 12, 2.0, chkCol)
				winui.DrawText("در حال پخش", winui.Rect{X: rowR.X + 28, Y: rowR.Y, W: 76, H: rowH}, 10.5, 600, winui.RGBA(235, 240, 255, 0.85), winui.AlignLeading, winui.VAlignCenter, false, true)
			}

			epLbl := ep.Label
			if epLbl == "" {
				epLbl = fmt.Sprintf("قسمت %02d", i+1)
			}
			textX := rowR.X + 16
			textW := rowR.W - 28
			if active {
				textX = rowR.X + 106
				textW = rowR.W - 118
			}
			winui.DrawText(epLbl, winui.Rect{X: textX, Y: rowR.Y, W: textW, H: rowH}, 13, 600, ColText, alignRightEdge(epLbl), winui.VAlignCenter, false, true)

			top := rowR.Y
			if top < listClip.Y {
				top = listClip.Y
			}
			bot := rowR.Y + rowR.H
			if bot > listClip.Y+listClip.H {
				bot = listClip.Y + listClip.H
			}
			if bot > top {
				idx := i
				a.registerHit(rowID, winui.Rect{X: rowR.X, Y: top, W: rowR.W, H: bot - top}, true, func(_, _ float32) {
					a.episodeMenuOpen = false
					if idx != a.playlistIdx {
						a.startPlayback(a.playlist, idx, "")
					}
				})
			}
		}
		ry += rowStep
	}
	winui.PopRectClip()

	if maxScroll > 0 {
		trackX := popX + popW - 11
		trackH := listH - 4
		trackY := y + 2
		winui.FillRoundedRect(winui.Rect{X: trackX, Y: trackY, W: 3, H: trackH}, 1.5, winui.RGBA(255, 255, 255, 0.08))
		thumbH := trackH * (listH / totalH)
		if thumbH < 24 {
			thumbH = 24
		}
		thumbY := trackY + (trackH-thumbH)*(a.epMenuScrollY/maxScroll)
		winui.FillRoundedRect(winui.Rect{X: trackX, Y: thumbY, W: 3, H: thumbH}, 1.5, accent.WithAlpha(0.75))
	}
}

func (a *App) renderAutoNextCard(w, h float32, showOSD bool, remSec, windowSec float64, curURL string) {
	if a.playlistIdx+1 >= len(a.playlist) {
		return
	}
	nextEp := a.playlist[a.playlistIdx+1]
	accent := a.theme.Preset.Accent

	cardW := float32(304)
	if w-32 < cardW {
		cardW = w - 32
	}
	cardH := float32(114)
	bottomMargin := float32(28)
	if showOSD {
		bottomMargin = 118
	}
	cardR := winui.Rect{X: w - cardW - 24, Y: h - bottomMargin - cardH, W: cardW, H: cardH}
	if cardR.Y < 20 {
		cardR.Y = 20
	}

	winui.FillRoundedRect(cardR, 14, winui.RGBA(18, 18, 22, 0.94))
	winui.StrokeRoundedRect(cardR, 14, 1.0, ColBorderHi)
	a.registerHit("pl:autonext:card", cardR, false, func(_, _ float32) {})

	secs := int(remSec + 0.99)
	if secs < 1 {
		secs = 1
	}
	eyebrow := fmt.Sprintf("قسمت بعدی · پخش خودکار تا %d ثانیه", secs)
	winui.DrawText(eyebrow, winui.Rect{X: cardR.X + 16, Y: cardR.Y + 12, W: cardR.W - 32, H: 18}, 11.5, 600, ColTextMuted, alignRightEdge(eyebrow), winui.VAlignCenter, false, true)

	nextTitle := nextEp.Label
	if nextTitle == "" {
		nextTitle = fmt.Sprintf("قسمت %02d", a.playlistIdx+2)
	}
	winui.DrawText(nextTitle, winui.Rect{X: cardR.X + 16, Y: cardR.Y + 34, W: cardR.W - 32, H: 24}, 14.5, 700, ColText, alignRightEdge(nextTitle), winui.VAlignCenter, false, true)

	playW := float32(126)
	cancelW := float32(76)
	btnY := cardR.Y + 66
	playR := winui.Rect{X: cardR.X + cardR.W - 16 - playW, Y: btnY, W: playW, H: 32}
	cancelR := winui.Rect{X: playR.X - 8 - cancelW, Y: btnY, W: cancelW, H: 32}

	a.drawPillButton(playR, "پخش الان", winui.IconPlay, 12, a.getHover("pl:autonext:play"), true, accent)
	a.drawPillButton(cancelR, "لغو", -1, 12, a.getHover("pl:autonext:cancel"), false, accent)

	a.registerHit("pl:autonext:play", playR, true, func(_, _ float32) {
		a.autoNextTriggered = curURL
		a.startPlayback(a.playlist, a.playlistIdx+1, "")
	})
	a.registerHit("pl:autonext:cancel", cancelR, true, func(_, _ float32) {
		a.autoNextDismissed = curURL
	})

	// Subtle progress bar at the bottom edge of the card
	if windowSec > 0 {
		frac := float32(1.0 - remSec/windowSec)
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		barR := winui.Rect{X: cardR.X + 14, Y: cardR.Y + cardR.H - 6, W: cardR.W - 28, H: 3}
		winui.FillRoundedRect(barR, 1.5, winui.RGBA(255, 255, 255, 0.14))
		if fw := barR.W * frac; fw > 1 {
			winui.FillRoundedRect(winui.Rect{X: barR.X, Y: barR.Y, W: fw, H: barR.H}, 1.5, accent)
		}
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
