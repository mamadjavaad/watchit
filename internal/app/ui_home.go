//go:build windows

package app

import (
	"fmt"
	"strings"
	"watchit/internal/model"
	"watchit/internal/winui"
)

func (a *App) renderHome() {
	w := float32(a.width)
	h := float32(a.height)
	accent := a.theme.Preset.Accent

	padX := float32(44)
	if w < 960 {
		padX = 28
	}
	contentW := w - padX*2

	a.dataMu.Lock()
	hp := a.home
	loading := a.homeLoading
	errMsg := a.homeErr
	a.dataMu.Unlock()

	if loading && hp == nil {
		a.drawScaledGlow(w*0.5, h*0.5, 200, 200, a.theme.Preset.Glow, 0.14)
		winui.DrawSpinner(w*0.5, h*0.46, 26, 3.5, a.spinAngle, accent)
		winui.DrawText("Loading cinema catalog...", winui.Rect{X: 0, Y: h*0.5 + 14, W: w, H: 28}, 14, 500, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, false)
		a.maxScrollY = 0
		return
	}

	if errMsg != "" && hp == nil {
		card := winui.Rect{X: w*0.5 - 230, Y: h*0.36, W: 460, H: 168}
		a.drawGlassPanel(card, 16, 0.4, ColCrimson)
		winui.DrawText("Unable to load myf2mi.top", winui.Rect{X: card.X + 24, Y: card.Y + 24, W: card.W - 48, H: 28}, 16, 700, ColText, winui.AlignCenter, winui.VAlignCenter, false, false)
		winui.DrawText(errMsg, winui.Rect{X: card.X + 24, Y: card.Y + 56, W: card.W - 48, H: 42}, 12.5, 400, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, true, false)
		retryR := winui.Rect{X: card.X + card.W*0.5 - 70, Y: card.Y + 112, W: 140, H: 38}
		a.drawPillButton(retryR, "Retry", -1, 13.5, a.getHover("home:retry"), true, accent)
		a.registerHit("home:retry", retryR, true, func(_, _ float32) {
			a.loadHome(true)
		})
		a.maxScrollY = 0
		return
	}

	if hp == nil {
		return
	}

	y := headerHeight + 10 - a.scrollY

	// 1. Ref #1 Inset Rounded Cinema Hero Card with Soft Ambient Backlight Glow
	if len(hp.Hero) > 0 {
		if a.heroIdx >= len(hp.Hero) {
			a.heroIdx = 0
		}
		hero := hp.Hero[a.heroIdx]
		heroH := float32(468)
		if w < 960 {
			heroH = 380
		}
		heroR := winui.Rect{X: padX, Y: y, W: contentW, H: heroH}
		heroHover := a.getHover("home:hero")

		if heroR.Y+heroR.H > -80 && heroR.Y < h+80 {
			// Soft ambient cinema glow radiating behind the inset rounded card (Ref #1)
			a.drawScaledGlow(heroR.X+heroR.W*0.30, heroR.Y+heroR.H*0.58, heroR.W*0.55, heroH*0.72, a.theme.Preset.Glow, 0.20+0.06*heroHover)
			a.drawScaledGlow(heroR.X+heroR.W*0.72, heroR.Y+heroR.H*0.42, heroR.W*0.45, heroH*0.65, a.theme.Preset.Secondary, 0.12)

			a.drawCachedImage(hero.BannerURL, heroR, 20, true, 1.0)

			// Cinematic left & bottom dark scrim inside rounded card
			winui.FillLinearGradRect(heroR, 20, false,
				winui.RGBA(12, 12, 15, 0.88),
				winui.RGBA(12, 12, 15, 0.08),
			)
			winui.FillLinearGradRect(
				winui.Rect{X: heroR.X, Y: heroR.Y + heroH*0.32, W: heroR.W, H: heroH * 0.68},
				20, true,
				winui.RGBA(12, 12, 15, 0.0),
				winui.RGBA(12, 12, 15, 0.92),
			)
			winui.StrokeRoundedRect(heroR, 20, 1.0, winui.RGBA(255, 255, 255, 0.13))

			// Bottom-left editorial stack with generous 40px padding
			inPad := float32(40)
			infoX := heroR.X + inPad
			infoY := heroR.Y + heroH - 196

			var metaParts []string
			metaParts = append(metaParts, "FEATURED")
			if hero.Year != "" {
				metaParts = append(metaParts, hero.Year)
			}
			if hero.Rating != "" {
				metaParts = append(metaParts, "★ "+hero.Rating+" IMDb")
			}
			winui.FillCircle(infoX+4, infoY+10, 4, accent)
			winui.DrawText(strings.Join(metaParts, "   ·   "), winui.Rect{X: infoX + 16, Y: infoY, W: heroR.W * 0.6, H: 20},
				12.5, 700, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)

			winui.DrawText(hero.Title, winui.Rect{X: infoX, Y: infoY + 30, W: heroR.W * 0.62, H: 52},
				36, 700, ColText, winui.AlignLeading, winui.VAlignCenter, false, true)

			watchBtn := winui.Rect{X: infoX, Y: infoY + 98, W: 164, H: 44}
			infoBtn := winui.Rect{X: infoX + 176, Y: infoY + 98, W: 136, H: 44}
			a.drawPillButton(watchBtn, "Watch Now", winui.IconPlay, 14, a.getHover("home:hero_btn"), true, accent)
			a.drawPillButton(infoBtn, "More Info", -1, 14, a.getHover("home:hero_info"), false, accent)

			a.registerHit("home:hero", heroR, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})
			a.registerHit("home:hero_btn", watchBtn, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})
			a.registerHit("home:hero_info", infoBtn, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})

			// Hero Prev / Next buttons + sleek indicator bars on bottom-right
			if len(hp.Hero) > 1 {
				prevR := winui.Rect{X: heroR.X + heroR.W - 110, Y: heroR.Y + heroH - 76, W: 36, H: 36}
				nextR := winui.Rect{X: heroR.X + heroR.W - 64, Y: heroR.Y + heroH - 76, W: 36, H: 36}
				a.drawIconCircle(prevR, winui.IconChevronLeft, 15, a.getHover("home:hero_prev"), ColText, winui.RGBA(20, 20, 24, 0.72))
				a.drawIconCircle(nextR, winui.IconChevronRight, 15, a.getHover("home:hero_next"), ColText, winui.RGBA(20, 20, 24, 0.72))
				a.registerHit("home:hero_prev", prevR, true, func(_, _ float32) {
					a.heroIdx = (a.heroIdx - 1 + len(hp.Hero)) % len(hp.Hero)
				})
				a.registerHit("home:hero_next", nextR, true, func(_, _ float32) {
					a.heroIdx = (a.heroIdx + 1) % len(hp.Hero)
				})

				barW := float32(16)
				gap := float32(5)
				totalBarsW := float32(len(hp.Hero))*(barW+gap) - gap
				bx := heroR.X + heroR.W - 28 - totalBarsW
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
		y += heroH + 36
	}

	// 2. Netflix Poster Showcase Rails
	const (
		cardW   = float32(166)
		cardH   = float32(246)
		cardGap = float32(14)
		rowH    = float32(348)
	)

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

	// Clean Ref #1 section heading
	winui.DrawText(sec.Title, winui.Rect{X: padX, Y: y, W: contentW, H: 28}, 20, 700, ColText, winui.AlignLeading, winui.VAlignCenter, false, true)

	scrollX := a.rowScrollX[rowID]
	maxRowScroll := float32(len(sec.Items))*(cardW+cardGap) - cardGap - contentW
	if maxRowScroll < 0 {
		maxRowScroll = 0
	}

	rowView := winui.Rect{X: padX - 16, Y: y + 32, W: contentW + 32, H: cardH + 74}
	a.registerRowRegion(rowID, rowView, maxRowScroll)

	winui.PushRectClip(rowView)
	cx := padX - scrollX
	for cIdx, card := range sec.Items {
		if cx+cardW >= padX-48 && cx <= padX+contentW+48 {
			cardID := fmt.Sprintf("card:%d:%d", sIdx, cIdx)
			a.renderMediaCard(cardID, card, cx, y+42, cardW, cardH)
		}
		cx += cardW + cardGap
	}
	winui.PopRectClip()

	// Ref #1 vertical pill rail chevrons (28x74 rounded vertical pills)
	if maxRowScroll > 8 {
		step := (cardW + cardGap) * 3
		pillH := float32(74)
		pillY := y + 42 + (cardH-pillH)*0.5
		if scrollX > 4 {
			leftR := winui.Rect{X: padX - 10, Y: pillY, W: 28, H: pillH}
			lh := a.getHover(rowID + ":l")
			winui.FillRoundedRect(leftR, 14, lerpColor(winui.RGBA(28, 28, 32, 0.86), winui.RGBA(46, 46, 52, 0.96), lh))
			winui.StrokeRoundedRect(leftR, 14, 1.0, ColBorderHi)
			winui.DrawIcon(winui.IconChevronLeft, leftR.X+14, leftR.Y+pillH*0.5, 14, 2.0, ColText)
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
			rightR := winui.Rect{X: padX + contentW - 18, Y: pillY, W: 28, H: pillH}
			rh := a.getHover(rowID + ":r")
			winui.FillRoundedRect(rightR, 14, lerpColor(winui.RGBA(28, 28, 32, 0.86), winui.RGBA(46, 46, 52, 0.96), rh))
			winui.StrokeRoundedRect(rightR, 14, 1.0, ColBorderHi)
			winui.DrawIcon(winui.IconChevronRight, rightR.X+14, rightR.Y+pillH*0.5, 14, 2.0, ColText)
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

	scale := 1.0 + 0.05*hov
	dw := cardW * scale
	dh := cardH * scale
	dx := x - (dw-cardW)*0.5
	dy := y - (dh-cardH)*0.65

	posterR := winui.Rect{X: dx, Y: dy, W: dw, H: dh}
	hitR := winui.Rect{X: x, Y: y, W: cardW, H: cardH + 54}

	if hov > 0.02 {
		glowCol := a.theme.Preset.Glow
		if card.Type == "series" {
			glowCol = a.theme.Preset.Secondary
		}
		a.drawScaledGlow(posterR.X+dw*0.5, posterR.Y+dh*0.5, dw*0.70, dh*0.60, glowCol, 0.24*hov)
	}

	a.drawCachedImage(card.PosterURL, posterR, 12, true, 1.0)

	winui.FillLinearGradRect(
		winui.Rect{X: posterR.X, Y: posterR.Y + dh - 72, W: dw, H: 72},
		12, true,
		winui.RGBA(12, 12, 15, 0.0),
		winui.RGBA(12, 12, 15, 0.88),
	)

	strokeCol := lerpColor(ColBorder, accent.WithAlpha(0.85), hov)
	if card.Type == "series" {
		strokeCol = lerpColor(ColBorder, a.theme.Preset.Secondary.WithAlpha(0.85), hov)
	}
	winui.StrokeRoundedRect(posterR, 12, 1.0+0.6*hov, strokeCol)

	if hov > 0.08 {
		cx := posterR.X + dw*0.5
		cy := posterR.Y + dh*0.5
		winui.FillCircle(cx, cy, 22, winui.RGBA(15, 15, 18, 0.78*hov))
		winui.StrokeRoundedRect(winui.Rect{X: cx - 22, Y: cy - 22, W: 44, H: 44}, 22, 1.4, accent.WithAlpha(0.88*hov))
		winui.DrawIcon(winui.IconPlay, cx+1.5, cy, 18, 0, accent.WithAlpha(hov))
	}

	bx := posterR.X + 8
	by := posterR.Y + 8
	if card.IsDubbed {
		bx += drawBadge(bx, by, "دوبله", winui.RGBA(15, 15, 18, 0.82), accent, 10) + 5
	}
	if card.IsHardsub {
		drawBadge(bx, by, "زیرنویس", winui.RGBA(15, 15, 18, 0.82), a.theme.Preset.Secondary, 10)
	}
	if card.Rating != "" {
		drawBadge(posterR.X+8, posterR.Y+dh-30, "★ "+card.Rating, winui.RGBA(15, 15, 18, 0.86), ColGold, 10)
	}

	titleCol := lerpColor(ColText, accent, hov*0.28)
	winui.DrawText(card.Title, winui.Rect{X: x + 2, Y: y + cardH + 10, W: cardW - 4, H: 20}, 13.5, 600, titleCol, winui.AlignLeading, winui.VAlignCenter, false, true)
	sub := card.Subtitle
	if sub == "" && len(card.Genres) > 0 {
		sub = card.Genres[0]
		if len(card.Genres) > 1 {
			sub += " · " + card.Genres[1]
		}
	}
	if sub != "" {
		winui.DrawText(sub, winui.Rect{X: x + 2, Y: y + cardH + 31, W: cardW - 4, H: 18}, 11.5, 400, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, true)
	}

	a.registerHit(id, hitR, true, func(_, _ float32) {
		a.openDetail(card.URL)
	})
}
