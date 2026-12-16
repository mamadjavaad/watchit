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

	a.dataMu.Lock()
	hp := a.home
	loading := a.homeLoading
	errMsg := a.homeErr
	a.dataMu.Unlock()

	if loading && hp == nil {
		winui.DrawRadialGlow(w*0.5, h*0.5, 180, 180, ColAccent, 0.12)
		winui.DrawSpinner(w*0.5, h*0.46, 26, 3.5, a.spinAngle, ColAccent)
		winui.DrawText("Loading cinema catalog...", winui.Rect{X: 0, Y: h*0.5 + 14, W: w, H: 28}, 14, 500, ColTextMuted, winui.AlignCenter, false, false)
		a.maxScrollY = 0
		return
	}

	if errMsg != "" && hp == nil {
		card := winui.Rect{X: w*0.5 - 230, Y: h*0.36, W: 460, H: 160}
		drawGlassPanel(card, 16, 0.4, ColCrimson)
		winui.DrawText("Unable to load myf2mi.top", winui.Rect{X: card.X + 20, Y: card.Y + 24, W: card.W - 40, H: 28}, 16, 700, ColText, winui.AlignCenter, false, false)
		winui.DrawText(errMsg, winui.Rect{X: card.X + 20, Y: card.Y + 58, W: card.W - 40, H: 40}, 12.5, 400, ColTextMuted, winui.AlignCenter, true, false)
		retryR := winui.Rect{X: card.X + card.W*0.5 - 70, Y: card.Y + 106, W: 140, H: 36}
		drawGlowButton(retryR, "Retry", 13.5, a.getHover("home:retry"), true, ColAccent)
		a.registerHit("home:retry", retryR, true, func(_, _ float32) {
			a.loadHome(true)
		})
		a.maxScrollY = 0
		return
	}

	if hp == nil {
		return
	}

	winui.PushRectClip(winui.Rect{X: 0, Y: headerHeight, W: w, H: h - headerHeight})
	defer winui.PopRectClip()

	padX := float32(32)
	contentW := w - padX*2
	y := headerHeight + 22 - a.scrollY

	// 1. Hero Spotlight Banner
	if len(hp.Hero) > 0 {
		if a.heroIdx >= len(hp.Hero) {
			a.heroIdx = 0
		}
		hero := hp.Hero[a.heroIdx]
		heroH := float32(340)
		if w < 900 {
			heroH = 280
		}
		heroR := winui.Rect{X: padX, Y: y, W: contentW, H: heroH}
		heroHover := a.getHover("home:hero")

		// Ambient cinema glow around hero
		winui.DrawRadialGlow(heroR.X+heroR.W*0.35, heroR.Y+heroR.H*0.55, heroR.W*0.55, heroH*0.75, ColAccent, 0.14+0.08*heroHover)
		winui.DrawRadialGlow(heroR.X+heroR.W*0.75, heroR.Y+heroR.H*0.45, heroR.W*0.40, heroH*0.65, ColCyan, 0.11)

		if heroR.Y+heroR.H > headerHeight && heroR.Y < h {
			a.drawCachedImage(hero.BannerURL, heroR, 18, true, 1.0)
			// Cinematic left + bottom gradient scrims
			winui.FillLinearGradRect(heroR, 18, false,
				winui.RGBA(8, 10, 16, 0.90),
				winui.RGBA(8, 10, 16, 0.18),
			)
			winui.FillLinearGradRect(heroR, 18, true,
				winui.RGBA(8, 10, 16, 0.0),
				winui.RGBA(8, 10, 16, 0.86),
			)
			winui.StrokeRoundedRect(heroR, 18, 1.2, lerpColor(ColBorderHi, ColAccent.WithAlpha(0.7), heroHover))

			// Hero metadata & title
			infoX := heroR.X + 34
			infoY := heroR.Y + heroH - 170
			bx := infoX
			bx += drawPillBadge(bx, infoY, "FEATURED", ColAccent.WithAlpha(0.22), ColAccent, 11) + 8
			if hero.Year != "" {
				bx += drawPillBadge(bx, infoY, hero.Year, winui.RGBA(255, 255, 255, 0.12), ColText, 11.5) + 8
			}
			if hero.Rating != "" {
				drawPillBadge(bx, infoY, "★ IMDb "+hero.Rating, ColGold.WithAlpha(0.20), ColGold, 11.5)
			}

			winui.DrawText(hero.Title, winui.Rect{X: infoX, Y: infoY + 34, W: contentW * 0.62, H: 46}, 28, 700, ColText, winui.AlignLeading, false, true)

			watchBtn := winui.Rect{X: infoX, Y: infoY + 92, W: 168, H: 42}
			drawGlowButton(watchBtn, "▶  Watch / Details", 14, a.getHover("home:hero_btn"), true, ColAccent)

			a.registerHit("home:hero", heroR, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})
			a.registerHit("home:hero_btn", watchBtn, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})

			// Hero Prev / Next buttons
			if len(hp.Hero) > 1 {
				prevR := winui.Rect{X: heroR.X + heroR.W - 96, Y: heroR.Y + heroH - 54, W: 36, H: 36}
				nextR := winui.Rect{X: heroR.X + heroR.W - 52, Y: heroR.Y + heroH - 54, W: 36, H: 36}
				drawGlowButton(prevR, "‹", 18, a.getHover("home:hero_prev"), false, ColCyan)
				drawGlowButton(nextR, "›", 18, a.getHover("home:hero_next"), false, ColCyan)
				a.registerHit("home:hero_prev", prevR, true, func(_, _ float32) {
					a.heroIdx = (a.heroIdx - 1 + len(hp.Hero)) % len(hp.Hero)
				})
				a.registerHit("home:hero_next", nextR, true, func(_, _ float32) {
					a.heroIdx = (a.heroIdx + 1) % len(hp.Hero)
				})

				// Dots
				dotStartX := heroR.X + heroR.W*0.5 - float32(len(hp.Hero)*14)*0.5
				for i := range hp.Hero {
					dw := float32(8)
					col := winui.RGBA(255, 255, 255, 0.30)
					if i == a.heroIdx {
						dw = 22
						col = ColAccent
					}
					winui.FillRoundedRect(winui.Rect{X: dotStartX, Y: heroR.Y + heroH - 18, W: dw, H: 6}, 3, col)
					dotStartX += dw + 6
				}
			}
		}
		y += heroH + 34
	}

	// 2. Movie & TV Showcase Rows
	const (
		cardW   = float32(168)
		cardH   = float32(248)
		cardGap = float32(18)
		rowH    = float32(356)
	)

	for sIdx, sec := range hp.Sections {
		if y+rowH > headerHeight && y < h {
			a.renderSectionRow(sIdx, sec, padX, y, contentW, cardW, cardH, cardGap)
		}
		y += rowH
	}

	totalH := (y + a.scrollY) - headerHeight + 36
	if totalH > h-headerHeight {
		a.maxScrollY = totalH - (h - headerHeight)
	} else {
		a.maxScrollY = 0
	}
}

func (a *App) renderSectionRow(sIdx int, sec model.Section, padX, y, contentW, cardW, cardH, cardGap float32) {
	rowID := fmt.Sprintf("row:%d", sIdx)
	// Header bar: Persian title + scroll arrows
	winui.FillRoundedRect(winui.Rect{X: padX, Y: y + 5, W: 4, H: 22}, 2, ColAccent)
	winui.DrawText(sec.Title, winui.Rect{X: padX + 14, Y: y, W: contentW - 110, H: 32}, 19, 700, ColText, winui.AlignLeading, false, true)

	scrollX := a.rowScrollX[rowID]
	maxRowScroll := float32(len(sec.Items))*(cardW+cardGap) - cardGap - contentW
	if maxRowScroll < 0 {
		maxRowScroll = 0
	}

	if maxRowScroll > 10 {
		leftR := winui.Rect{X: padX + contentW - 78, Y: y, W: 34, H: 30}
		rightR := winui.Rect{X: padX + contentW - 38, Y: y, W: 34, H: 30}
		drawGlowButton(leftR, "‹", 16, a.getHover(rowID+":l"), false, ColAccent)
		drawGlowButton(rightR, "›", 16, a.getHover(rowID+":r"), false, ColAccent)
		step := (cardW + cardGap) * 3
		a.registerHit(rowID+":l", leftR, true, func(_, _ float32) {
			t := a.rowTargetX[rowID] - step
			if t < 0 {
				t = 0
			}
			a.rowTargetX[rowID] = t
			winui.SetAnimTimer(true)
		})
		a.registerHit(rowID+":r", rightR, true, func(_, _ float32) {
			t := a.rowTargetX[rowID] + step
			if t > maxRowScroll {
				t = maxRowScroll
			}
			a.rowTargetX[rowID] = t
			winui.SetAnimTimer(true)
		})
	}

	rowView := winui.Rect{X: padX - 8, Y: y + 36, W: contentW + 16, H: cardH + 74}
	winui.PushRectClip(rowView)
	defer winui.PopRectClip()

	cx := padX - scrollX
	for cIdx, card := range sec.Items {
		if cx+cardW >= padX-40 && cx <= padX+contentW+40 {
			cardID := fmt.Sprintf("card:%d:%d", sIdx, cIdx)
			a.renderMediaCard(cardID, card, cx, y+44, cardW, cardH)
		}
		cx += cardW + cardGap
	}
}

func (a *App) renderMediaCard(id string, card model.MediaCard, x, y, cardW, cardH float32) {
	hov := a.getHover(id)
	lift := -6.0 * hov
	posterR := winui.Rect{X: x, Y: y + lift, W: cardW, H: cardH}
	hitR := winui.Rect{X: x, Y: y, W: cardW, H: cardH + 56}

	// Neon glow halo behind hovered card
	if hov > 0.02 {
		glowCol := ColAccent
		if card.Type == "series" {
			glowCol = ColCyan
		}
		winui.DrawRadialGlow(posterR.X+cardW*0.5, posterR.Y+cardH*0.5, cardW*0.72, cardH*0.64, glowCol, 0.28*hov)
	}

	a.drawCachedImage(card.PosterURL, posterR, 12, true, 1.0)
	// Bottom dark vignette on poster for badge readability
	winui.FillLinearGradRect(
		winui.Rect{X: posterR.X, Y: posterR.Y + cardH - 72, W: cardW, H: 72},
		12, true,
		winui.RGBA(8, 10, 16, 0.0),
		winui.RGBA(8, 10, 16, 0.85),
	)

	strokeCol := lerpColor(ColBorder, ColAccent.WithAlpha(0.85), hov)
	if card.Type == "series" {
		strokeCol = lerpColor(ColBorder, ColCyan.WithAlpha(0.85), hov)
	}
	winui.StrokeRoundedRect(posterR, 12, 1.0+0.8*hov, strokeCol)

	// Top-left type / audio badges
	bx := posterR.X + 8
	by := posterR.Y + 8
	if card.IsDubbed {
		bx += drawPillBadge(bx, by, "دوبله", winui.RGBA(18, 32, 10, 0.85), ColAccent, 10.5) + 5
	}
	if card.IsHardsub {
		drawPillBadge(bx, by, "زیرنویس", winui.RGBA(10, 28, 38, 0.85), ColCyan, 10.5)
	}
	if card.Rating != "" {
		drawPillBadge(posterR.X+8, posterR.Y+cardH-28, "★ "+card.Rating, winui.RGBA(12, 14, 20, 0.88), ColGold, 10.5)
	}

	// Title & subtitle below poster
	titleCol := lerpColor(ColText, ColAccent, hov*0.35)
	winui.DrawText(card.Title, winui.Rect{X: x + 2, Y: y + cardH + 8 + lift*0.3, W: cardW - 4, H: 22}, 13.5, 600, titleCol, winui.AlignLeading, false, true)
	sub := card.Subtitle
	if sub == "" && len(card.Genres) > 0 {
		sub = card.Genres[0]
		if len(card.Genres) > 1 {
			sub += " · " + card.Genres[1]
		}
	}
	if sub != "" {
		winui.DrawText(sub, winui.Rect{X: x + 2, Y: y + cardH + 30 + lift*0.3, W: cardW - 4, H: 18}, 11.5, 400, ColTextMuted, winui.AlignLeading, false, true)
	}

	a.registerHit(id, hitR, true, func(_, _ float32) {
		a.openDetail(card.URL)
	})
}
