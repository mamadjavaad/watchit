//go:build windows

package app

import (
	"time"
	"watchit/internal/winui"
)

const headerHeight float32 = 64

func (a *App) renderHeader() {
	w := float32(a.width)
	hr := winui.Rect{X: 0, Y: 0, W: w, H: headerHeight}
	accent := a.theme.Preset.Accent

	// Netflix-style transparent top-gradient over hero/banner, solidifying into Fluent glass on scroll
	solidT := float32(1.0)
	if a.view == ViewHome || a.view == ViewDetail {
		solidT = a.scrollY / 110.0
		if solidT < 0 {
			solidT = 0
		} else if solidT > 1 {
			solidT = 1
		}
	}

	if solidT < 0.99 {
		winui.FillLinearGradRect(hr, 0, true,
			winui.RGBA(10, 11, 15, 0.78*(1.0-solidT)),
			winui.RGBA(10, 11, 15, 0.0),
		)
	}
	if solidT > 0.01 {
		winui.FillRect(hr, ColBgHeader.WithAlpha(0.92*solidT))
		winui.FillLinearGradRect(hr, 0, true,
			winui.RGBA(255, 255, 255, 0.03*solidT),
			winui.RGBA(0, 0, 0, 0.0),
		)
		winui.FillRect(winui.Rect{X: 0, Y: headerHeight - 1, W: w, H: 1}, ColBorder.WithAlpha(0.10*solidT))
	}

	// Brand logo on left
	x := float32(28)
	brandRect := winui.Rect{X: x, Y: 12, W: 146, H: 40}
	brandHover := a.getHover("hdr:brand")
	a.drawScaledGlow(x+58, 32, 74, 24, a.theme.Preset.Glow, 0.14+0.12*brandHover)
	winui.FillRoundedRect(winui.Rect{X: x, Y: 18, W: 28, H: 28}, 7, accent)
	winui.DrawText("▶", winui.Rect{X: x + 1, Y: 18, W: 28, H: 28}, 13.5, 700, a.theme.Preset.OnAccent, winui.AlignCenter, false, false)
	winui.DrawText("WATCHIT", winui.Rect{X: x + 36, Y: 16, W: 112, H: 32}, 18, 700, ColText, winui.AlignLeading, false, false)
	a.registerHit("hdr:brand", brandRect, true, func(_, _ float32) {
		a.view = ViewHome
		a.scrollY = 0
		a.targetScrollY = 0
	})
	x += 156

	// Home pill + Back button when navigated
	if a.view != ViewHome {
		homeRect := winui.Rect{X: x, Y: 16, W: 72, H: 32}
		a.drawGlowButton(homeRect, "Home", 12.5, a.getHover("hdr:home"), false, accent)
		a.registerHit("hdr:home", homeRect, true, func(_, _ float32) {
			a.view = ViewHome
			a.scrollY = 0
			a.targetScrollY = 0
		})
		x += 80
	}

	if a.view != ViewHome || len(a.history) > 0 {
		backRect := winui.Rect{X: x, Y: 16, W: 78, H: 32}
		a.drawGlowButton(backRect, "← Back", 12.5, a.getHover("hdr:back"), false, a.theme.Preset.Secondary)
		a.registerHit("hdr:back", backRect, true, func(_, _ float32) {
			a.goBack()
		})
		x += 88
	}

	// Right controls: Settings + Refresh
	setW := float32(94)
	refW := float32(38)
	setRect := winui.Rect{X: w - 28 - setW, Y: 16, W: setW, H: 32}
	refRect := winui.Rect{X: setRect.X - 10 - refW, Y: 16, W: refW, H: 32}

	a.drawGlowButton(refRect, "↻", 15, a.getHover("hdr:refresh"), false, a.theme.Preset.Secondary)
	a.registerHit("hdr:refresh", refRect, true, func(_, _ float32) {
		if a.view == ViewDetail && a.detail != nil {
			a.scraper.ClearCache()
			a.openDetail(a.detail.URL)
		} else {
			a.loadHome(true)
		}
	})

	setHover := a.getHover("hdr:settings")
	a.drawGlowButton(setRect, "⚙  Theme", 12.5, setHover, a.settingsOpen, accent)
	a.registerHit("hdr:settings", setRect, true, func(_, _ float32) {
		a.settingsOpen = !a.settingsOpen
		winui.SetAnimTimer(true)
	})

	// Fluent Search Box
	maxSearchRight := refRect.X - 16
	availW := maxSearchRight - x - 16
	sbW := availW
	if sbW > 440 {
		sbW = 440
	}
	if sbW < 180 {
		sbW = 180
	}
	sbX := (w - sbW) * 0.5
	if sbX < x+10 {
		sbX = x + 10
	}
	if sbX+sbW > maxSearchRight {
		sbX = maxSearchRight - sbW
	}
	sbRect := winui.Rect{X: sbX, Y: 14, W: sbW, H: 36}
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
		a.drawScaledGlow(sbRect.X+sbRect.W*0.5, sbRect.Y+sbRect.H*0.5, sbRect.W*0.55, 32, a.theme.Preset.Glow, 0.16*glowAmt)
	}
	sbBg := lerpColor(winui.RGBA(18, 20, 28, 0.78), winui.RGBA(26, 29, 41, 0.96), glowAmt)
	winui.FillRoundedRect(sbRect, 18, sbBg)
	sbBorder := lerpColor(ColBorderHi, accent.WithAlpha(0.88), focusAmt)
	winui.StrokeRoundedRect(sbRect, 18, 1.0+0.6*focusAmt, sbBorder)

	winui.DrawText("⌕", winui.Rect{X: sbRect.X + 11, Y: sbRect.Y + 4, W: 24, H: 28}, 17, 600,
		lerpColor(ColTextMuted, accent, focusAmt), winui.AlignCenter, false, false)

	textRect := winui.Rect{X: sbRect.X + 36, Y: sbRect.Y + 7, W: sbRect.W - 72, H: 22}
	if a.searchQuery == "" {
		winui.DrawText("Titles, series, genres... (Ctrl+F)", textRect, 13, 400, ColTextDim, winui.AlignLeading, false, false)
	} else {
		winui.DrawText(a.searchQuery, textRect, 13.5, 500, ColText, winui.AlignLeading, false, true)
		if a.searchFocused && (time.Now().UnixMilli()/500)%2 == 0 {
			tw := winui.MeasureTextWidth(a.searchQuery, 13.5, 500)
			cx := textRect.X + tw + 2
			if cx < textRect.X+textRect.W-4 {
				winui.FillRect(winui.Rect{X: cx, Y: sbRect.Y + 9, W: 1.5, H: 18}, accent)
			}
		}
	}
	a.registerHit("hdr:search", sbRect, true, func(_, _ float32) {
		a.searchFocused = true
	})

	if a.searchQuery != "" {
		clrRect := winui.Rect{X: sbRect.X + sbRect.W - 32, Y: sbRect.Y + 5, W: 26, H: 26}
		clrHover := a.getHover("hdr:search_clear")
		if clrHover > 0.05 {
			winui.FillRoundedRect(clrRect, 13, winui.RGBA(255, 255, 255, 0.14*clrHover))
		}
		winui.DrawText("×", clrRect, 15, 600, ColTextMuted, winui.AlignCenter, false, false)
		a.registerHit("hdr:search_clear", clrRect, true, func(_, _ float32) {
			a.searchQuery = ""
			a.triggerSearch(true)
		})
	}
}
