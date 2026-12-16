//go:build windows

package app

import (
	"time"
	"watchit/internal/winui"
)

const headerHeight float32 = 68

func (a *App) renderHeader() {
	w := float32(a.width)
	hr := winui.Rect{X: 0, Y: 0, W: w, H: headerHeight}

	// Frosted glass backdrop + subtle top glow
	winui.FillRect(hr, ColBgHeader)
	winui.FillLinearGradRect(
		winui.Rect{X: 0, Y: 0, W: w, H: headerHeight},
		0, true,
		winui.RGBA(255, 255, 255, 0.04),
		winui.RGBA(0, 0, 0, 0.0),
	)
	winui.FillRect(winui.Rect{X: 0, Y: headerHeight - 1, W: w, H: 1}, ColBorder)

	// Brand logo on left
	x := float32(22)
	brandRect := winui.Rect{X: x, Y: 14, W: 142, H: 40}
	brandHover := a.getHover("hdr:brand")
	winui.DrawRadialGlow(brandRect.X+56, brandRect.Y+20, 76, 26, ColAccent, 0.16+0.12*brandHover)
	winui.FillRoundedRect(winui.Rect{X: x, Y: 20, W: 28, H: 28}, 8, ColAccent)
	winui.DrawText("▶", winui.Rect{X: x + 1, Y: 20, W: 28, H: 28}, 14, 700, ColDarkText, winui.AlignCenter, false, false)
	winui.DrawText("WATCHIT", winui.Rect{X: x + 36, Y: 18, W: 110, H: 32}, 18, 700, ColText, winui.AlignLeading, false, false)
	a.registerHit("hdr:brand", brandRect, true, func(_, _ float32) {
		a.view = ViewHome
		a.scrollY = 0
		a.targetScrollY = 0
	})
	x += 154

	// Back button when not on Home (or history non-empty)
	if a.view != ViewHome || len(a.history) > 0 {
		backRect := winui.Rect{X: x, Y: 17, W: 76, H: 34}
		drawGlowButton(backRect, "← Back", 13, a.getHover("hdr:back"), false, ColCyan)
		a.registerHit("hdr:back", backRect, true, func(_, _ float32) {
			a.goBack()
		})
		x += 86
	}

	// Centered Fluent Search Box
	rightMargin := float32(130)
	availW := w - x - rightMargin
	sbW := availW
	if sbW > 520 {
		sbW = 520
	}
	if sbW < 220 {
		sbW = 220
	}
	sbX := (w - sbW) * 0.5
	if sbX < x+8 {
		sbX = x + 8
	}
	sbRect := winui.Rect{X: sbX, Y: 14, W: sbW, H: 40}
	a.searchRect = sbRect

	focusAmt := float32(0)
	if a.searchFocused {
		focusAmt = 1
	}
	hoverAmt := a.getHover("hdr:search")
	glowAmt := focusAmt
	if hoverAmt*0.5 > glowAmt {
		glowAmt = hoverAmt * 0.5
	}
	if glowAmt > 0.02 {
		winui.DrawRadialGlow(sbRect.X+sbRect.W*0.5, sbRect.Y+sbRect.H*0.5, sbRect.W*0.55, 34, ColAccent, 0.16*glowAmt)
	}
	sbBg := lerpColor(winui.RGBA(20, 26, 40, 0.85), winui.RGBA(26, 34, 52, 0.96), glowAmt)
	winui.FillRoundedRect(sbRect, 20, sbBg)
	sbBorder := lerpColor(ColBorderHi, ColAccent.WithAlpha(0.85), focusAmt)
	winui.StrokeRoundedRect(sbRect, 20, 1.0+0.6*focusAmt, sbBorder)

	// Search icon
	winui.DrawText("⌕", winui.Rect{X: sbRect.X + 12, Y: sbRect.Y + 6, W: 24, H: 28}, 18, 600,
		lerpColor(ColTextMuted, ColAccent, focusAmt), winui.AlignCenter, false, false)

	textRect := winui.Rect{X: sbRect.X + 38, Y: sbRect.Y + 9, W: sbRect.W - 76, H: 24}
	if a.searchQuery == "" {
		winui.DrawText("Search movies & series... (Ctrl+F)", textRect, 13.5, 400, ColTextDim, winui.AlignLeading, false, false)
	} else {
		winui.DrawText(a.searchQuery, textRect, 14, 500, ColText, winui.AlignLeading, false, true)
		if a.searchFocused && (time.Now().UnixMilli()/500)%2 == 0 {
			tw := winui.MeasureTextWidth(a.searchQuery, 14, 500)
			cx := textRect.X + tw + 2
			if cx < textRect.X+textRect.W-4 {
				winui.FillRect(winui.Rect{X: cx, Y: sbRect.Y + 11, W: 1.5, H: 18}, ColAccent)
			}
		}
	}
	a.registerHit("hdr:search", sbRect, true, func(_, _ float32) {
		a.searchFocused = true
	})

	if a.searchQuery != "" {
		clrRect := winui.Rect{X: sbRect.X + sbRect.W - 34, Y: sbRect.Y + 6, W: 28, H: 28}
		clrHover := a.getHover("hdr:search_clear")
		if clrHover > 0.05 {
			winui.FillRoundedRect(clrRect, 14, winui.RGBA(255, 255, 255, 0.12*clrHover))
		}
		winui.DrawText("×", clrRect, 16, 600, ColTextMuted, winui.AlignCenter, false, false)
		a.registerHit("hdr:search_clear", clrRect, true, func(_, _ float32) {
			a.searchQuery = ""
			a.triggerSearch(true)
		})
	}

	// Refresh button on right
	refRect := winui.Rect{X: w - 108, Y: 17, W: 88, H: 34}
	drawGlowButton(refRect, "↻ Refresh", 12.5, a.getHover("hdr:refresh"), false, ColCyan)
	a.registerHit("hdr:refresh", refRect, true, func(_, _ float32) {
		if a.view == ViewDetail && a.detail != nil {
			a.scraper.ClearCache()
			a.openDetail(a.detail.URL)
		} else {
			a.loadHome(true)
		}
	})
}
