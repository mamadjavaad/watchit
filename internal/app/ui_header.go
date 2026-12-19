//go:build windows || darwin

package app

import (
	"time"
	"watchit/internal/winui"
)

const headerHeight float32 = 72

func (a *App) renderHeader() {
	w := float32(a.width)
	hr := winui.Rect{X: 0, Y: 0, W: w, H: headerHeight}
	accent := a.theme.Preset.Accent

	padX := layoutPadX(w)

	// Transparent at top over #0F0F0F, smoothly solidifying on scroll
	solidT := float32(1.0)
	if a.view == ViewHome || a.view == ViewDetail {
		solidT = a.scrollY / 80.0
		if solidT < 0 {
			solidT = 0
		} else if solidT > 1 {
			solidT = 1
		}
	}
	if solidT > 0.01 {
		winui.FillRect(hr, ColBgHeader.WithAlpha(0.94*solidT))
		winui.FillRect(winui.Rect{X: 0, Y: headerHeight - 1, W: w, H: 1}, ColBorder.WithAlpha(0.10*solidT))
	}

	// Left: Back button on detail page, otherwise Audiowide WATCHIT wordmark (Home button)
	x := padX
	if a.view == ViewDetail {
		backH := float32(38)
		backY := float32(17)
		if w < 600 {
			backH = 34
			backY = 19
		}
		backW := float32(104)
		iconOnly := w < 540
		if iconOnly {
			backW = backH
		}
		backRect := winui.Rect{X: x, Y: backY, W: backW, H: backH}
		bkHover := a.getHover("hdr:back")
		if bkHover > 0.02 {
			a.drawScaledGlow(backRect.X+backW*0.5, backRect.Y+backH*0.5, backW*0.65, backH*0.9, a.theme.Preset.Glow, 0.16*bkHover)
		}
		bg := lerpColor(ColPillBg, winui.RGBA(44, 44, 50, 0.96), bkHover)
		winui.FillRoundedRect(backRect, backH*0.5, bg)
		winui.StrokeRoundedRect(backRect, backH*0.5, 1.0, lerpColor(ColBorderHi, accent.WithAlpha(0.75), bkHover))
		fg := lerpColor(ColTextMuted, ColText, bkHover)
		if iconOnly {
			winui.DrawIcon(winui.IconBack, backRect.X+backW*0.5, backRect.Y+backH*0.5, 16, 1.85, fg)
		} else {
			winui.DrawIcon(winui.IconBack, backRect.X+20, backRect.Y+backH*0.5, 15, 1.85, fg)
			winui.DrawText("بازگشت", winui.Rect{X: backRect.X + 34, Y: backRect.Y, W: backRect.W - 44, H: backRect.H}, 13, 600, fg, winui.AlignCenter, winui.VAlignCenter, false, true)
		}
		a.registerHit("hdr:back", backRect, true, func(_, _ float32) {
			a.settingsOpen = false
			a.goBack()
		})
		x += backW + 10
	} else {
		brandW := float32(162)
		brandFont := float32(22)
		brandSpacing := float32(2.0)
		brandAdvance := float32(170)
		if w < 680 {
			brandW = 126
			brandFont = 18
			brandSpacing = 1.4
			brandAdvance = 132
		}
		brandRect := winui.Rect{X: x, Y: 14, W: brandW, H: 44}
		brandHover := a.getHover("hdr:brand")
		a.drawScaledGlow(brandRect.X+brandW*0.42, 36, brandW*0.52, 24, a.theme.Preset.Glow, 0.16+0.14*brandHover)
		brandCol := lerpColor(accent, a.theme.Preset.Hover, brandHover)
		if a.theme.Preset.UseGradient {
			brandCol = lerpColor(winui.RGBA(244, 246, 252, 1.0), winui.RGBA(255, 255, 255, 1.0), brandHover)
		}
		winui.DrawBrandText("WATCHIT", winui.Rect{X: brandRect.X, Y: brandRect.Y + 1.5, W: brandRect.W, H: brandRect.H}, brandFont, brandSpacing, winui.RGBA(0, 0, 0, 0.62))
		winui.DrawBrandText("WATCHIT", brandRect, brandFont, brandSpacing, brandCol)
		a.registerHit("hdr:brand", brandRect, true, func(_, _ float32) {
			a.view = ViewHome
			a.scrollY = 0
			a.targetScrollY = 0
			a.settingsOpen = false
		})
		x += brandAdvance
	}

	// Right: Icon-only Settings Gear circle button
	gearSz := float32(38)
	gearY := float32(17)
	if w < 600 {
		gearSz = 34
		gearY = 19
	}
	gearRect := winui.Rect{X: w - padX - gearSz, Y: gearY, W: gearSz, H: gearSz}
	gearCX := gearRect.X + gearSz*0.5
	gearCY := gearRect.Y + gearSz*0.5

	thHover := a.getHover("hdr:settings")
	if a.settingsOpen {
		a.drawScaledGlow(gearCX, gearCY, gearSz*0.9, gearSz*0.9, a.theme.Preset.Glow, 0.24+0.14*thHover)
		if a.theme.Preset.UseGradient {
			a.fillPresetGradient(gearRect, gearSz*0.5, thHover, 1.0)
			winui.StrokeRoundedRect(gearRect, gearSz*0.5, 1.0, winui.RGBA(120, 148, 224, 0.55))
		} else {
			winui.FillRoundedRect(gearRect, gearSz*0.5, lerpColor(accent, a.theme.Preset.Hover, thHover))
		}
		winui.DrawIcon(winui.IconGear, gearCX, gearCY, gearSz*0.47, 1.65, a.theme.Preset.OnAccent)
	} else {
		if thHover > 0.02 {
			a.drawScaledGlow(gearCX, gearCY, gearSz*0.85, gearSz*0.85, a.theme.Preset.Glow, 0.16*thHover)
		}
		bg := lerpColor(ColPillBg, winui.RGBA(44, 44, 50, 0.96), thHover)
		winui.FillRoundedRect(gearRect, gearSz*0.5, bg)
		winui.StrokeRoundedRect(gearRect, gearSz*0.5, 1.0, lerpColor(ColBorderHi, accent.WithAlpha(0.75), thHover))
		winui.DrawIcon(winui.IconGear, gearCX, gearCY, gearSz*0.47, 1.65, lerpColor(ColTextMuted, ColText, thHover))
	}
	a.registerHit("hdr:settings", gearRect, true, func(_, _ float32) {
		a.settingsOpen = !a.settingsOpen
		winui.SetAnimTimer(true)
	})

	// Center: Floating Dark Pill Search Bar
	maxRight := gearRect.X - 12
	availW := maxRight - x - 12
	if availW < 40 {
		availW = 40
	}
	sbW := availW
	if sbW > 480 {
		sbW = 480
	}
	if availW >= 96 && sbW < 96 {
		sbW = 96
	}
	sbX := (w - sbW) * 0.5
	if sbX < x+8 {
		sbX = x + 8
	}
	if sbX+sbW > maxRight {
		sbX = maxRight - sbW
	}
	sbH := float32(42)
	sbY := float32(15)
	if w < 600 {
		sbH = 38
		sbY = 17
	}
	sbRect := winui.Rect{X: sbX, Y: sbY, W: sbW, H: sbH}
	a.searchRect = sbRect

	focusAmt := float32(0)
	if a.searchFocused {
		focusAmt = 1
	}
	hoverAmt := a.getHover("hdr:search")
	glowAmt := focusAmt
	if hoverAmt*0.45 > glowAmt {
		glowAmt = hoverAmt * 0.45
	}
	if glowAmt > 0.02 {
		a.drawScaledGlow(sbRect.X+sbRect.W*0.5, sbRect.Y+sbRect.H*0.5, sbRect.W*0.55, 30, a.theme.Preset.Glow, 0.14*glowAmt)
	}
	sbBg := lerpColor(ColPillBg, winui.RGBA(32, 32, 36, 0.96), glowAmt)
	winui.FillRoundedRect(sbRect, sbH*0.5, sbBg)
	winui.StrokeRoundedRect(sbRect, sbH*0.5, 1.0+0.5*focusAmt, lerpColor(ColBorderHi, accent.WithAlpha(0.85), focusAmt))

	winui.DrawIcon(winui.IconSearch, sbRect.X+20, sbRect.Y+sbH*0.5, 15, 1.8, lerpColor(ColTextMuted, accent, focusAmt))

	textRect := winui.Rect{X: sbRect.X + 38, Y: sbRect.Y, W: sbRect.W - 70, H: sbRect.H}
	if textRect.W < 20 {
		textRect.W = 20
	}
	if a.searchQuery == "" {
		ph := "جستجوی فیلم و سریال... (Ctrl+F)"
		if sbW < 240 {
			ph = "جستجو..."
		}
		winui.DrawText(ph, textRect, 13, 400, ColTextDim, alignRightEdge(ph), winui.VAlignCenter, false, true)
	} else {
		winui.DrawText(a.searchQuery, textRect, 13, 500, ColText, alignRightEdge(a.searchQuery), winui.VAlignCenter, false, true)
		if a.searchFocused && (time.Now().UnixMilli()/500)%2 == 0 {
			tw := winui.MeasureTextWidth(a.searchQuery, 13, 500)
			cx := textRect.X + textRect.W - 2
			if hasRTL(a.searchQuery) {
				cx = textRect.X + textRect.W - tw - 2
				if cx < textRect.X+4 {
					cx = textRect.X + 4
				}
			}
			winui.FillRect(winui.Rect{X: cx, Y: sbRect.Y + (sbH-18)*0.5, W: 1.5, H: 18}, accent)
		}
	}
	a.registerHit("hdr:search", sbRect, true, func(_, _ float32) {
		a.searchFocused = true
	})

	if a.searchQuery != "" {
		clrRect := winui.Rect{X: sbRect.X + sbRect.W - 33, Y: sbRect.Y + (sbH-28)*0.5, W: 28, H: 28}
		a.drawIconCircle(clrRect, winui.IconClose, 11, a.getHover("hdr:search_clear"), ColTextMuted, winui.RGBA(0, 0, 0, 0))
		a.registerHit("hdr:search_clear", clrRect, true, func(_, _ float32) {
			a.searchQuery = ""
			a.triggerSearch(true)
		})
	}
}
