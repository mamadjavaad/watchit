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

	// Left: Clean bold Netflix-style wordmark
	x := padX
	brandRect := winui.Rect{X: x, Y: 16, W: 118, H: 40}
	brandHover := a.getHover("hdr:brand")
	a.drawScaledGlow(brandRect.X+54, 36, 70, 22, a.theme.Preset.Glow, 0.14+0.12*brandHover)
	winui.DrawText("WATCHIT", brandRect, 22, 700, accent, winui.AlignLeading, winui.VAlignCenter, false, false)
	a.registerHit("hdr:brand", brandRect, true, func(_, _ float32) {
		a.view = ViewHome
		a.scrollY = 0
		a.targetScrollY = 0
	})
	x += 126

	if a.view != ViewHome || len(a.history) > 0 {
		backRect := winui.Rect{X: x, Y: 19, W: 34, H: 34}
		a.drawIconCircle(backRect, winui.IconBack, 16, a.getHover("hdr:back"), ColText, ColPillBg)
		a.registerHit("hdr:back", backRect, true, func(_, _ float32) {
			a.goBack()
		})
		x += 42
	}

	if a.view != ViewHome {
		homeRect := winui.Rect{X: x, Y: 19, W: 76, H: 34}
		a.drawPillButton(homeRect, "Home", -1, 13, a.getHover("hdr:home"), false, accent)
		a.registerHit("hdr:home", homeRect, true, func(_, _ float32) {
			a.view = ViewHome
			a.scrollY = 0
			a.targetScrollY = 0
		})
		x += 84
	}

	// Right: Refresh circle + Theme pill button
	themeW := float32(98)
	refSz := float32(34)
	themeRect := winui.Rect{X: w - padX - themeW, Y: 19, W: themeW, H: 34}
	refRect := winui.Rect{X: themeRect.X - 10 - refSz, Y: 19, W: refSz, H: refSz}

	a.drawIconCircle(refRect, winui.IconRefresh, 15, a.getHover("hdr:refresh"), ColTextMuted, ColPillBg)
	a.registerHit("hdr:refresh", refRect, true, func(_, _ float32) {
		if a.view == ViewDetail && a.detail != nil {
			a.scraper.ClearCache()
			a.openDetail(a.detail.URL)
		} else {
			a.loadHome(true)
		}
	})

	thHover := a.getHover("hdr:settings")
	if a.settingsOpen {
		a.drawPillButton(themeRect, "Theme", winui.IconSliders, 12.5, thHover, true, accent)
	} else {
		// Ref #1 clean pill button with colored swatch dot
		bg := lerpColor(winui.RGBA(28, 28, 32, 0.92), winui.RGBA(44, 44, 50, 0.98), thHover)
		winui.FillRoundedRect(themeRect, 17, bg)
		winui.StrokeRoundedRect(themeRect, 17, 1.0, lerpColor(ColBorderHi, accent.WithAlpha(0.75), thHover))
		winui.FillCircle(themeRect.X+19, themeRect.Y+17, 6, accent)
		winui.DrawText("Theme", winui.Rect{X: themeRect.X + 31, Y: themeRect.Y, W: themeRect.W - 38, H: themeRect.H},
			12.5, 600, ColText, winui.AlignLeading, winui.VAlignCenter, false, false)
	}
	a.registerHit("hdr:settings", themeRect, true, func(_, _ float32) {
		a.settingsOpen = !a.settingsOpen
		winui.SetAnimTimer(true)
	})

	// Center: Floating Dark Pill Search Bar
	maxRight := refRect.X - 16
	availW := maxRight - x - 16
	sbW := availW
	if sbW > 460 {
		sbW = 460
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

	// Search vector icon
	winui.DrawIcon(winui.IconSearch, sbRect.X+22, sbRect.Y+21, 15, 1.8, lerpColor(ColTextMuted, accent, focusAmt))

	textRect := winui.Rect{X: sbRect.X + 40, Y: sbRect.Y, W: sbRect.W - 76, H: sbRect.H}
	if a.searchQuery == "" {
		winui.DrawText("Search movies & series... (Ctrl+F)", textRect, 13.5, 400, ColTextDim, winui.AlignLeading, winui.VAlignCenter, false, false)
	} else {
		winui.DrawText(a.searchQuery, textRect, 13.5, 500, ColText, winui.AlignLeading, winui.VAlignCenter, false, true)
		if a.searchFocused && (time.Now().UnixMilli()/500)%2 == 0 {
			tw := winui.MeasureTextWidth(a.searchQuery, 13.5, 500)
			cx := textRect.X + tw + 2
			if cx < textRect.X+textRect.W-4 {
				winui.FillRect(winui.Rect{X: cx, Y: sbRect.Y + 12, W: 1.5, H: 18}, accent)
			}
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
