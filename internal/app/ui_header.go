//go:build windows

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

	padX := float32(44)
	if w < 960 {
		padX = 28
	}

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

	// Left: Audiowide WATCHIT wordmark acts directly as Home button
	x := padX
	brandRect := winui.Rect{X: x, Y: 14, W: 162, H: 44}
	brandHover := a.getHover("hdr:brand")
	a.drawScaledGlow(brandRect.X+68, 36, 86, 24, a.theme.Preset.Glow, 0.16+0.14*brandHover)
	brandCol := lerpColor(accent, a.theme.Preset.Hover, brandHover)
	if a.theme.Preset.UseGradient {
		brandCol = lerpColor(winui.RGBA(244, 246, 252, 1.0), winui.RGBA(255, 255, 255, 1.0), brandHover)
	}
	winui.DrawBrandText("WATCHIT", winui.Rect{X: brandRect.X, Y: brandRect.Y + 1.5, W: brandRect.W, H: brandRect.H}, 22, 2.0, winui.RGBA(0, 0, 0, 0.62))
	winui.DrawBrandText("WATCHIT", brandRect, 22, 2.0, brandCol)
	a.registerHit("hdr:brand", brandRect, true, func(_, _ float32) {
		a.view = ViewHome
		a.scrollY = 0
		a.targetScrollY = 0
		a.settingsOpen = false
	})
	x += 170

	// Right: Icon-only Settings Gear circle button
	gearSz := float32(38)
	gearRect := winui.Rect{X: w - padX - gearSz, Y: 17, W: gearSz, H: gearSz}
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
		winui.DrawIcon(winui.IconGear, gearCX, gearCY, 18, 1.65, a.theme.Preset.OnAccent)
	} else {
		if thHover > 0.02 {
			a.drawScaledGlow(gearCX, gearCY, gearSz*0.85, gearSz*0.85, a.theme.Preset.Glow, 0.16*thHover)
		}
		bg := lerpColor(ColPillBg, winui.RGBA(44, 44, 50, 0.96), thHover)
		winui.FillRoundedRect(gearRect, gearSz*0.5, bg)
		winui.StrokeRoundedRect(gearRect, gearSz*0.5, 1.0, lerpColor(ColBorderHi, accent.WithAlpha(0.75), thHover))
		winui.DrawIcon(winui.IconGear, gearCX, gearCY, 18, 1.65, lerpColor(ColTextMuted, ColText, thHover))
	}
	a.registerHit("hdr:settings", gearRect, true, func(_, _ float32) {
		a.settingsOpen = !a.settingsOpen
		winui.SetAnimTimer(true)
	})

	// Center: Floating Dark Pill Search Bar
	maxRight := gearRect.X - 16
	availW := maxRight - x - 16
	sbW := availW
	if sbW > 480 {
		sbW = 480
	}
	if sbW < 180 {
		sbW = 180
	}
	sbX := (w - sbW) * 0.5
	if sbX < x+8 {
		sbX = x + 8
	}
	if sbX+sbW > maxRight {
		sbX = maxRight - sbW
	}
	sbRect := winui.Rect{X: sbX, Y: 15, W: sbW, H: 42}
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
	winui.FillRoundedRect(sbRect, 21, sbBg)
	winui.StrokeRoundedRect(sbRect, 21, 1.0+0.5*focusAmt, lerpColor(ColBorderHi, accent.WithAlpha(0.85), focusAmt))

	winui.DrawIcon(winui.IconSearch, sbRect.X+22, sbRect.Y+21, 15, 1.8, lerpColor(ColTextMuted, accent, focusAmt))

	textRect := winui.Rect{X: sbRect.X + 40, Y: sbRect.Y, W: sbRect.W - 76, H: sbRect.H}
	if a.searchQuery == "" {
		ph := "جستجوی فیلم و سریال... (Ctrl+F)"
		winui.DrawText(ph, textRect, 13.5, 400, ColTextDim, alignRightEdge(ph), winui.VAlignCenter, false, true)
	} else {
		winui.DrawText(a.searchQuery, textRect, 13.5, 500, ColText, alignRightEdge(a.searchQuery), winui.VAlignCenter, false, true)
		if a.searchFocused && (time.Now().UnixMilli()/500)%2 == 0 {
			tw := winui.MeasureTextWidth(a.searchQuery, 13.5, 500)
			cx := textRect.X + textRect.W - 2
			if hasRTL(a.searchQuery) {
				cx = textRect.X + textRect.W - tw - 2
				if cx < textRect.X+4 {
					cx = textRect.X + 4
				}
			}
			winui.FillRect(winui.Rect{X: cx, Y: sbRect.Y + 12, W: 1.5, H: 18}, accent)
		}
	}
	a.registerHit("hdr:search", sbRect, true, func(_, _ float32) {
		a.searchFocused = true
	})

	if a.searchQuery != "" {
		clrRect := winui.Rect{X: sbRect.X + sbRect.W - 34, Y: sbRect.Y + 7, W: 28, H: 28}
		a.drawIconCircle(clrRect, winui.IconClose, 11, a.getHover("hdr:search_clear"), ColTextMuted, winui.RGBA(0, 0, 0, 0))
		a.registerHit("hdr:search_clear", clrRect, true, func(_, _ float32) {
			a.searchQuery = ""
			a.triggerSearch(true)
		})
	}
}
