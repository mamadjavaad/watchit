//go:build windows

package app

import (
	"fmt"
	"time"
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

	emptyCatalog := hp == nil || (len(hp.Hero) == 0 && len(hp.Sections) == 0)
	if loading && emptyCatalog {
		a.drawScaledGlow(w*0.5, h*0.5, 200, 200, a.theme.Preset.Glow, 0.14)
		winui.DrawSpinner(w*0.5, h*0.46, 26, 3.5, a.spinAngle, accent)
		winui.DrawText("در حال بارگذاری...", winui.Rect{X: 0, Y: h*0.5 + 14, W: w, H: 28}, 14, 500, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, true)
		a.maxScrollY = 0
		return
	}

	if (errMsg != "" && hp == nil) || (hp != nil && emptyCatalog) {
		title := "خطا در اتصال به سایت"
		detail := errMsg
		if detail == "" {
			title = "محتوایی دریافت نشد"
			detail = "عنوانی از سایت دریافت نشد. اتصال خود را بررسی کنید و دوباره تلاش کنید."
		}
		card := winui.Rect{X: w*0.5 - 230, Y: h*0.36, W: 460, H: 176}
		a.drawGlassPanel(card, 16, 0.4, ColCrimson)
		winui.DrawText(title, winui.Rect{X: card.X + 24, Y: card.Y + 24, W: card.W - 48, H: 28}, 16, 700, ColText, winui.AlignCenter, winui.VAlignCenter, false, true)
		winui.DrawText(detail, winui.Rect{X: card.X + 24, Y: card.Y + 56, W: card.W - 48, H: 46}, 12.5, 400, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, true, true)
		retryR := winui.Rect{X: card.X + card.W*0.5 - 74, Y: card.Y + 116, W: 148, H: 38}
		a.drawPillButton(retryR, "تلاش مجدد", winui.IconRefresh, 13.5, a.getHover("home:retry"), true, accent)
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
			// Soft ambient cinema glow radiating behind the inset rounded card
			if a.theme.Preset.UseGradient {
				a.drawScaledGlow(heroR.X+heroR.W*0.24, heroR.Y+heroR.H*0.28, heroR.W*0.50, heroH*0.64, a.theme.Preset.Glow, 0.24+0.06*heroHover)
				a.drawScaledGlow(heroR.X+heroR.W*0.72, heroR.Y+heroR.H*0.72, heroR.W*0.48, heroH*0.60, a.theme.Preset.Secondary, 0.18+0.05*heroHover)
			} else {
				a.drawScaledGlow(heroR.X+heroR.W*0.30, heroR.Y+heroR.H*0.58, heroR.W*0.55, heroH*0.72, a.theme.Preset.Glow, 0.20+0.06*heroHover)
			}

			a.drawCachedImage(hero.BannerURL, heroR, 20, true, 1.0)

			// Light right & bottom 4-stop vignettes preserving full brightness across hero artwork
			winui.FillGrad4Rect(
				heroR, 20, false, 0.50, 0.75,
				winui.RGBA(10, 10, 14, 0.00),
				winui.RGBA(10, 10, 14, 0.00),
				winui.RGBA(10, 10, 14, 0.22),
				winui.RGBA(10, 10, 14, 0.56),
			)
			winui.FillGrad4Rect(
				winui.Rect{X: heroR.X, Y: heroR.Y + heroH*0.54, W: heroR.W, H: heroH * 0.46},
				20, true, 0.40, 0.78,
				winui.RGBA(10, 10, 14, 0.00),
				winui.RGBA(10, 10, 14, 0.14),
				winui.RGBA(10, 10, 14, 0.56),
				winui.RGBA(10, 10, 14, 0.80),
			)
			winui.StrokeRoundedRect(heroR, 20, 1.0, winui.RGBA(255, 255, 255, 0.13))

			// Bottom-right RTL editorial stack (consistent across all slides: Title + Watch/Info CTAs)
			inPad := float32(40)
			rightEdge := heroR.X + heroR.W - inPad
			blockW := heroR.W * 0.58
			blockX := rightEdge - blockW
			btnY := heroR.Y + heroH - 80
			titleY := btnY - 68

			drawShadowText(hero.Title, winui.Rect{X: blockX, Y: titleY, W: blockW, H: 52},
				36, 700, ColText, alignRightEdge(hero.Title), winui.VAlignCenter, false, true)

			watchBtn := winui.Rect{X: rightEdge - 158, Y: btnY, W: 158, H: 44}
			infoBtn := winui.Rect{X: watchBtn.X - 12 - 146, Y: btnY, W: 146, H: 44}
			a.drawPillButton(watchBtn, "تماشا کنید", winui.IconPlay, 14, a.getHover("home:hero_btn"), true, accent)
			a.drawPillButton(infoBtn, "جزئیات بیشتر", -1, 14, a.getHover("home:hero_info"), false, accent)

			a.registerHit("home:hero", heroR, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})
			a.registerHit("home:hero_btn", watchBtn, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})
			a.registerHit("home:hero_info", infoBtn, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})

			// Hero RTL vertical edge pills (< left Next / > right Prev) centered vertically on hero edges
			if len(hp.Hero) > 1 {
				const (
					pillW = float32(32)
					pillH = float32(56)
					pillR = float32(10)
				)
				pillY := heroR.Y + (heroH-pillH)*0.5
				navBtns := []struct {
					id   string
					x    float32
					icon int
					step int
				}{
					{"home:hero_next", heroR.X + 16, winui.IconChevronLeft, 1},
					{"home:hero_prev", heroR.X + heroR.W - 48, winui.IconChevronRight, -1},
				}
				for _, nb := range navBtns {
					r := winui.Rect{X: nb.x, Y: pillY, W: pillW, H: pillH}
					hov := a.getHover(nb.id)
					cx, cy := r.X+pillW*0.5, r.Y+pillH*0.5
					winui.FillRoundedRect(winui.Rect{X: r.X, Y: r.Y + 2, W: pillW, H: pillH}, pillR, winui.RGBA(0, 0, 0, 0.42))
					if hov > 0.02 {
						a.drawScaledGlow(cx, cy, 32, 38, a.theme.Preset.Glow, 0.22*hov)
					}
					fill := lerpColor(winui.RGBA(18, 18, 22, 0.80), winui.RGBA(44, 44, 52, 0.95), hov)
					if a.theme.Preset.UseGradient {
						fill = lerpColor(winui.RGBA(16, 18, 26, 0.80), winui.RGBA(34, 44, 72, 0.95), hov)
					}
					winui.FillRoundedRect(r, pillR, fill)
					winui.StrokeRoundedRect(r, pillR, 1.2, lerpColor(winui.RGBA(255, 255, 255, 0.26), accent.WithAlpha(0.92), hov))
					winui.DrawIcon(nb.icon, cx, cy, 16, 2.2, winui.RGBA(255, 255, 255, 0.96))

					stepDelta := nb.step
					a.registerHit(nb.id, r, true, func(_, _ float32) {
						a.heroIdx = (a.heroIdx + stepDelta + len(hp.Hero)) % len(hp.Hero)
						a.heroAutoAt = time.Now().Add(7 * time.Second)
					})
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
		rowH    = float32(396)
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

	// Right-aligned section heading for RTL Persian rows
	winui.DrawText(sec.Title, winui.Rect{X: padX, Y: y, W: contentW, H: 32}, 20, 700, ColText, alignRightEdge(sec.Title), winui.VAlignCenter, false, true)

	scrollX := a.rowScrollX[rowID]
	maxRowScroll := float32(len(sec.Items))*(cardW+cardGap) - cardGap - contentW
	if maxRowScroll < 0 {
		maxRowScroll = 0
	}

	rowView := winui.Rect{X: padX - 16, Y: y + 36, W: contentW + 32, H: cardH + 88}
	a.registerRowRegion(rowID, rowView, maxRowScroll)

	winui.PushRectClip(rowView)
	cx := padX + contentW - cardW + scrollX
	for cIdx, card := range sec.Items {
		if cx+cardW >= padX-48 && cx <= padX+contentW+48 {
			cardID := fmt.Sprintf("card:%d:%d", sIdx, cIdx)
			a.renderMediaCard(cardID, card, cx, y+48, cardW, cardH)
		}
		cx -= cardW + cardGap
	}
	winui.PopRectClip()

	// Ref #1 vertical pill rail chevrons (RTL: left scrolls deeper into items, right returns to start)
	if maxRowScroll > 8 {
		a.renderRailChevronsRTL(rowID, padX, contentW, y+48, cardH, 74, (cardW+cardGap)*3, scrollX, maxRowScroll)
	}
}

func (a *App) renderRailChevronsRTL(rowID string, padX, contentW, cardY, cardH, pillH, step, scrollX, maxRowScroll float32) {
	pillY := cardY + (cardH-pillH)*0.5
	if scrollX < maxRowScroll-4 {
		leftR := winui.Rect{X: padX - 10, Y: pillY, W: 28, H: pillH}
		lh := a.getHover(rowID + ":l")
		winui.FillRoundedRect(leftR, 14, lerpColor(winui.RGBA(28, 28, 32, 0.86), winui.RGBA(46, 46, 52, 0.96), lh))
		winui.StrokeRoundedRect(leftR, 14, 1.0, ColBorderHi)
		winui.DrawIcon(winui.IconChevronLeft, leftR.X+14, leftR.Y+pillH*0.5, 14, 2.0, ColText)
		a.registerHit(rowID+":l", leftR, true, func(_, _ float32) {
			t := a.rowTargetX[rowID] + step
			if t > maxRowScroll {
				t = maxRowScroll
			}
			a.rowTargetX[rowID] = t
			winui.SetAnimTimer(true)
		})
	}
	if scrollX > 4 {
		rightR := winui.Rect{X: padX + contentW - 18, Y: pillY, W: 28, H: pillH}
		rh := a.getHover(rowID + ":r")
		winui.FillRoundedRect(rightR, 14, lerpColor(winui.RGBA(28, 28, 32, 0.86), winui.RGBA(46, 46, 52, 0.96), rh))
		winui.StrokeRoundedRect(rightR, 14, 1.0, ColBorderHi)
		winui.DrawIcon(winui.IconChevronRight, rightR.X+14, rightR.Y+pillH*0.5, 14, 2.0, ColText)
		a.registerHit(rowID+":r", rightR, true, func(_, _ float32) {
			t := a.rowTargetX[rowID] - step
			if t < 0 {
				t = 0
			}
			a.rowTargetX[rowID] = t
			winui.SetAnimTimer(true)
		})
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
	hitR := winui.Rect{X: x, Y: y, W: cardW, H: cardH + 66}

	if hov > 0.02 {
		a.drawScaledGlow(posterR.X+dw*0.5, posterR.Y+dh*0.5, dw*0.70, dh*0.60, a.theme.Preset.Glow, 0.24*hov)
	}

	a.drawCachedImage(card.PosterURL, posterR, 12, true, 1.0)

	winui.FillLinearGradRect(
		winui.Rect{X: posterR.X, Y: posterR.Y + dh - 72, W: dw, H: 72},
		12, true,
		winui.RGBA(12, 12, 15, 0.0),
		winui.RGBA(12, 12, 15, 0.88),
	)

	strokeCol := lerpColor(ColBorder, accent.WithAlpha(0.85), hov)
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
		bx += drawBadge(bx, by, "دوبله", winui.RGBA(15, 15, 18, 0.82), ColText, 10) + 5
	}
	if card.IsHardsub {
		drawBadge(bx, by, "زیرنویس", winui.RGBA(15, 15, 18, 0.82), ColTextMuted, 10)
	}
	if hasMeta(card.Rating) {
		drawBadge(posterR.X+8, posterR.Y+dh-30, "★ "+card.Rating, winui.RGBA(15, 15, 18, 0.86), ColGold, 10)
	}

	titleCol := lerpColor(ColText, accent, hov*0.28)
	winui.DrawText(card.Title, winui.Rect{X: x + 2, Y: y + cardH + 12, W: cardW - 4, H: 24}, 13.5, 600, titleCol, alignRightEdge(card.Title), winui.VAlignCenter, false, true)
	sub := card.Subtitle
	if sub == "" && len(card.Genres) > 0 {
		sub = card.Genres[0]
		if len(card.Genres) > 1 {
			sub += " · " + card.Genres[1]
		}
	}
	if sub != "" {
		winui.DrawText(sub, winui.Rect{X: x + 2, Y: y + cardH + 40, W: cardW - 4, H: 22}, 11.5, 400, ColTextMuted, alignRightEdge(sub), winui.VAlignCenter, false, true)
	}

	a.registerHit(id, hitR, true, func(_, _ float32) {
		a.openDetail(card.URL)
	})
}
