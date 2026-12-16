//go:build windows

package app

import (
	"fmt"
	"watchit/internal/model"
	"watchit/internal/winui"
)

func (a *App) renderHome() {
	w := float32(a.width)
	h := float32(a.height)
	accent := a.theme.Preset.Accent

	a.dataMu.Lock()
	hp := a.home
	loading := a.homeLoading
	errMsg := a.homeErr
	a.dataMu.Unlock()

	if loading && hp == nil {
		a.drawScaledGlow(w*0.5, h*0.5, 200, 200, a.theme.Preset.Glow, 0.14)
		winui.DrawSpinner(w*0.5, h*0.46, 26, 3.5, a.spinAngle, accent)
		winui.DrawText("Loading cinema catalog...", winui.Rect{X: 0, Y: h*0.5 + 14, W: w, H: 28}, 14, 500, ColTextMuted, winui.AlignCenter, false, false)
		a.maxScrollY = 0
		return
	}

	if errMsg != "" && hp == nil {
		card := winui.Rect{X: w*0.5 - 230, Y: h*0.36, W: 460, H: 164}
		a.drawGlassPanel(card, 16, 0.4, ColCrimson)
		winui.DrawText("Unable to load myf2mi.top", winui.Rect{X: card.X + 20, Y: card.Y + 24, W: card.W - 40, H: 28}, 16, 700, ColText, winui.AlignCenter, false, false)
		winui.DrawText(errMsg, winui.Rect{X: card.X + 20, Y: card.Y + 58, W: card.W - 40, H: 40}, 12.5, 400, ColTextMuted, winui.AlignCenter, true, false)
		retryR := winui.Rect{X: card.X + card.W*0.5 - 70, Y: card.Y + 108, W: 140, H: 36}
		a.drawGlowButton(retryR, "Retry", 13.5, a.getHover("home:retry"), true, accent)
		a.registerHit("home:retry", retryR, true, func(_, _ float32) {
			a.loadHome(true)
		})
		a.maxScrollY = 0
		return
	}

	if hp == nil {
		return
	}

	y := -a.scrollY

	// 1. Full-Bleed Netflix Hero Billboard
	if len(hp.Hero) > 0 {
		if a.heroIdx >= len(hp.Hero) {
			a.heroIdx = 0
		}
		hero := hp.Hero[a.heroIdx]
		heroH := float32(500)
		if w < 960 {
			heroH = 410
		}
		heroR := winui.Rect{X: 0, Y: y, W: w, H: heroH}
		heroHover := a.getHover("home:hero")

		if heroR.Y+heroR.H > 0 && heroR.Y < h {
			a.drawCachedImage(hero.BannerURL, heroR, 0, true, 1.0)

			// Multi-pass Netflix vignette: left editorial scrim + deep bottom merge into ColBg
			winui.FillLinearGradRect(heroR, 0, false,
				winui.RGBA(10, 11, 15, 0.92),
				winui.RGBA(10, 11, 15, 0.08),
			)
			winui.FillLinearGradRect(
				winui.Rect{X: 0, Y: heroR.Y + heroH*0.35, W: w, H: heroH * 0.65},
				0, true,
				winui.RGBA(10, 11, 15, 0.0),
				ColBg,
			)
			a.drawScaledGlow(w*0.24, heroR.Y+heroH*0.68, w*0.35, heroH*0.45, a.theme.Preset.Glow, 0.14+0.08*heroHover)

			padX := float32(36)
			infoY := heroR.Y + heroH - 220

			bx := padX
			bx += drawPillBadge(bx, infoY, "● FEATURED", accent.WithAlpha(0.22), accent, 11.5) + 8
			if hero.Year != "" {
				bx += drawPillBadge(bx, infoY, hero.Year, winui.RGBA(255, 255, 255, 0.13), ColText, 11.5) + 8
			}
			if hero.Rating != "" {
				drawPillBadge(bx, infoY, "★ IMDb "+hero.Rating, ColGold.WithAlpha(0.22), ColGold, 11.5)
			}

			winui.DrawText(hero.Title, winui.Rect{X: padX, Y: infoY + 36, W: w * 0.62, H: 54}, 36, 700, ColText, winui.AlignLeading, false, true)

			watchBtn := winui.Rect{X: padX, Y: infoY + 104, W: 168, H: 44}
			infoBtn := winui.Rect{X: padX + 180, Y: infoY + 104, W: 142, H: 44}
			a.drawGlowButton(watchBtn, "▶  Watch Now", 14.5, a.getHover("home:hero_btn"), true, accent)
			a.drawGlowButton(infoBtn, "ⓘ  More Info", 14, a.getHover("home:hero_info"), false, accent)

			a.registerHit("home:hero", heroR, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})
			a.registerHit("home:hero_btn", watchBtn, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})
			a.registerHit("home:hero_info", infoBtn, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})

			// Hero switcher controls & sleek indicator bars on bottom-right
			if len(hp.Hero) > 1 {
				prevR := winui.Rect{X: w - 122, Y: heroR.Y + heroH - 76, W: 38, H: 38}
				nextR := winui.Rect{X: w - 74, Y: heroR.Y + heroH - 76, W: 38, H: 38}
				a.drawGlowButton(prevR, "‹", 18, a.getHover("home:hero_prev"), false, accent)
				a.drawGlowButton(nextR, "›", 18, a.getHover("home:hero_next"), false, accent)
				a.registerHit("home:hero_prev", prevR, true, func(_, _ float32) {
					a.heroIdx = (a.heroIdx - 1 + len(hp.Hero)) % len(hp.Hero)
				})
				a.registerHit("home:hero_next", nextR, true, func(_, _ float32) {
					a.heroIdx = (a.heroIdx + 1) % len(hp.Hero)
				})

				barW := float32(18)
				gap := float32(6)
				totalBarsW := float32(len(hp.Hero))*(barW+gap) - gap
				bx := w - 36 - totalBarsW
				for i := range hp.Hero {
					col := winui.RGBA(255, 255, 255, 0.25)
					if i == a.heroIdx {
						col = accent
					}
					winui.FillRoundedRect(winui.Rect{X: bx, Y: heroR.Y + heroH - 22, W: barW, H: 4}, 2, col)
					bx += barW + gap
				}
			}
		}
		y += heroH + 14
	} else {
		y += headerHeight + 18
	}

	// 2. Netflix-Style Horizontal Showcase Rails
	const (
		cardW   = float32(172)
		cardH   = float32(256)
		cardGap = float32(16)
		rowH    = float32(364)
	)
	padX := float32(36)
	contentW := w - padX*2

	for sIdx, sec := range hp.Sections {
		if y+rowH > 0 && y < h {
			a.renderSectionRow(sIdx, sec, padX, y, contentW, cardW, cardH, cardGap)
		}
		y += rowH
	}

	totalH := (y + a.scrollY) + 32
	if totalH > h {
		a.maxScrollY = totalH - h
	} else {
		a.maxScrollY = 0
	}
}

func (a *App) renderSectionRow(sIdx int, sec model.Section, padX, y, contentW, cardW, cardH, cardGap float32) {
	rowID := fmt.Sprintf("row:%d", sIdx)
	accent := a.theme.Preset.Accent

	// Row header
	winui.FillRoundedRect(winui.Rect{X: padX, Y: y + 5, W: 4, H: 20}, 2, accent)
	winui.DrawText(sec.Title, winui.Rect{X: padX + 14, Y: y, W: contentW - 40, H: 30}, 19, 700, ColText, winui.AlignLeading, false, true)

	scrollX := a.rowScrollX[rowID]
	maxRowScroll := float32(len(sec.Items))*(cardW+cardGap) - cardGap - contentW
	if maxRowScroll < 0 {
		maxRowScroll = 0
	}

	rowView := winui.Rect{X: padX - 16, Y: y + 34, W: contentW + 32, H: cardH + 78}
	a.registerRowRegion(rowID, rowView, maxRowScroll)

	winui.PushRectClip(rowView)
	cx := padX - scrollX
	for cIdx, card := range sec.Items {
		if cx+cardW >= padX-50 && cx <= padX+contentW+50 {
			cardID := fmt.Sprintf("card:%d:%d", sIdx, cIdx)
			a.renderMediaCard(cardID, card, cx, y+44, cardW, cardH)
		}
		cx += cardW + cardGap
	}
	winui.PopRectClip()

	// Floating Netflix-style edge chevrons when scrollable
	if maxRowScroll > 8 {
		step := (cardW + cardGap) * 3
		if scrollX > 4 {
			leftR := winui.Rect{X: padX - 8, Y: y + 44, W: 42, H: cardH}
			lh := a.getHover(rowID + ":l")
			winui.FillRoundedRect(leftR, 10, winui.RGBA(10, 11, 15, 0.45+0.42*lh))
			winui.DrawText("‹", leftR, 30, 600, lerpColor(ColTextMuted, accent, lh), winui.AlignCenter, false, false)
			a.registerHit(rowID+":l", leftR, true, func(_, _ float32) {
				t := a.rowTargetX[rowID] - step
				if t < 0 {
					t = 0
				}
				a.rowTargetX[rowID] = t
				winui.SetAnimTimer(true)
			})
		}
		if scrollX < maxRowScroll-4 {
			rightR := winui.Rect{X: padX + contentW - 34, Y: y + 44, W: 42, H: cardH}
			rh := a.getHover(rowID + ":r")
			winui.FillRoundedRect(rightR, 10, winui.RGBA(10, 11, 15, 0.45+0.42*rh))
			winui.DrawText("›", rightR, 30, 600, lerpColor(ColTextMuted, accent, rh), winui.AlignCenter, false, false)
			a.registerHit(rowID+":r", rightR, true, func(_, _ float32) {
				t := a.rowTargetX[rowID] + step
				if t > maxRowScroll {
					t = maxRowScroll
				}
				a.rowTargetX[rowID] = t
				winui.SetAnimTimer(true)
			})
		}
	}
}

func (a *App) renderMediaCard(id string, card model.MediaCard, x, y, cardW, cardH float32) {
	hov := a.getHover(id)
	accent := a.theme.Preset.Accent

	// Smooth Netflix-style scale-up on hover
	scale := 1.0 + 0.055*hov
	dw := cardW * scale
	dh := cardH * scale
	dx := x - (dw-cardW)*0.5
	dy := y - (dh-cardH)*0.65

	posterR := winui.Rect{X: dx, Y: dy, W: dw, H: dh}
	hitR := winui.Rect{X: x, Y: y, W: cardW, H: cardH + 56}

	if hov > 0.02 {
		glowCol := a.theme.Preset.Glow
		if card.Type == "series" {
			glowCol = a.theme.Preset.Secondary
		}
		a.drawScaledGlow(posterR.X+dw*0.5, posterR.Y+dh*0.5, dw*0.72, dh*0.64, glowCol, 0.28*hov)
	}

	a.drawCachedImage(card.PosterURL, posterR, 10, true, 1.0)

	// Bottom dark vignette
	winui.FillLinearGradRect(
		winui.Rect{X: posterR.X, Y: posterR.Y + dh - 76, W: dw, H: 76},
		10, true,
		winui.RGBA(10, 11, 15, 0.0),
		winui.RGBA(10, 11, 15, 0.88),
	)

	strokeCol := lerpColor(ColBorder, accent.WithAlpha(0.90), hov)
	if card.Type == "series" {
		strokeCol = lerpColor(ColBorder, a.theme.Preset.Secondary.WithAlpha(0.90), hov)
	}
	winui.StrokeRoundedRect(posterR, 10, 1.0+0.8*hov, strokeCol)

	// Centered translucent Play icon overlay on hover
	if hov > 0.08 {
		cx := posterR.X + dw*0.5
		cy := posterR.Y + dh*0.5
		playCircle := winui.Rect{X: cx - 22, Y: cy - 22, W: 44, H: 44}
		winui.FillRoundedRect(playCircle, 22, winui.RGBA(10, 11, 15, 0.72*hov))
		winui.StrokeRoundedRect(playCircle, 22, 1.4, accent.WithAlpha(0.85*hov))
		winui.DrawText("▶", winui.Rect{X: playCircle.X + 2, Y: playCircle.Y, W: 44, H: 44}, 17, 700, accent.WithAlpha(hov), winui.AlignCenter, false, false)
	}

	// Audio & Rating badges
	bx := posterR.X + 8
	by := posterR.Y + 8
	if card.IsDubbed {
		bx += drawPillBadge(bx, by, "دوبله", winui.RGBA(10, 11, 15, 0.78), accent, 10.5) + 5
	}
	if card.IsHardsub {
		drawPillBadge(bx, by, "زیرنویس", winui.RGBA(10, 11, 15, 0.78), a.theme.Preset.Secondary, 10.5)
	}
	if card.Rating != "" {
		drawPillBadge(posterR.X+8, posterR.Y+dh-28, "★ "+card.Rating, winui.RGBA(10, 11, 15, 0.86), ColGold, 10.5)
	}

	// Title & subtitle below card
	titleCol := lerpColor(ColText, accent, hov*0.30)
	winui.DrawText(card.Title, winui.Rect{X: x + 2, Y: y + cardH + 10, W: cardW - 4, H: 22}, 13.5, 600, titleCol, winui.AlignLeading, false, true)
	sub := card.Subtitle
	if sub == "" && len(card.Genres) > 0 {
		sub = card.Genres[0]
		if len(card.Genres) > 1 {
			sub += " · " + card.Genres[1]
		}
	}
	if sub != "" {
		winui.DrawText(sub, winui.Rect{X: x + 2, Y: y + cardH + 32, W: cardW - 4, H: 18}, 11.5, 400, ColTextMuted, winui.AlignLeading, false, true)
	}

	a.registerHit(id, hitR, true, func(_, _ float32) {
		a.openDetail(card.URL)
	})
}
