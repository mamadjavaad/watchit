//go:build windows || darwin

package app

import (
	"fmt"
	"strings"
	"time"
	"watchit/internal/history"
	"watchit/internal/model"
	"watchit/internal/winui"
)

func (a *App) renderHome() {
	w := float32(a.width)
	h := float32(a.height)
	accent := a.theme.Preset.Accent

	padX := layoutPadX(w)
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
		errW := float32(460)
		if contentW < errW {
			errW = contentW
		}
		errY := h * 0.36
		if errY < headerHeight+24 {
			errY = headerHeight + 24
		}
		card := winui.Rect{X: (w - errW) * 0.5, Y: errY, W: errW, H: 176}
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

	y := -a.scrollY

	// 1. Full-Bleed Edge-to-Edge Cinema Hero Spotlight (flush to top, left & right)
	if len(hp.Hero) > 0 {
		if a.heroIdx >= len(hp.Hero) {
			a.heroIdx = 0
		}
		hero := hp.Hero[a.heroIdx]
		heroH := w / 2.05
		minHeroH := float32(470)
		switch {
		case w < 560:
			minHeroH = 320
		case w < 760:
			minHeroH = 380
		}
		if heroH < minHeroH {
			heroH = minHeroH
		}
		if heroH > 660 {
			heroH = 660
		}
		if maxHeroH := h * 0.78; heroH > maxHeroH {
			heroH = maxHeroH
		}
		if heroH < 300 {
			heroH = 300
		}
		heroR := winui.Rect{X: 0, Y: y, W: w, H: heroH}
		heroHover := a.getHover("home:hero")

		if heroR.Y+heroR.H > -80 && heroR.Y < h+80 {
			// Edge-to-edge banner image (top-weighted crop so faces/subjects stay framed cleanly)
			a.drawCachedImageAligned(hero.BannerURL, heroR, 0, true, 0.14, 1.0)

			// Subtle ambient cinema glow on the right editorial side
			if a.theme.GlowScale > 0.01 {
				a.drawScaledGlow(w*0.84, heroR.Y+heroH*0.58, w*0.36, heroH*0.48, a.theme.Preset.Glow, 0.14+0.04*heroHover)
				if a.theme.Preset.UseGradient {
					a.drawScaledGlow(w*0.76, heroR.Y+heroH*0.74, w*0.30, heroH*0.40, a.theme.Preset.Secondary, 0.10+0.03*heroHover)
				}
			}

			// Soft top scrim so the floating transparent header stays crisp over bright artwork
			winui.FillGrad4Rect(
				winui.Rect{X: 0, Y: heroR.Y, W: w, H: 108},
				0, true, 0.35, 0.72,
				winui.RGBA(10, 10, 14, 0.72),
				winui.RGBA(10, 10, 14, 0.34),
				winui.RGBA(10, 10, 14, 0.08),
				winui.RGBA(10, 10, 14, 0.00),
			)

			// Gentle right-side editorial vignette for RTL typography contrast
			winui.FillGrad4Rect(
				heroR, 0, false, 0.42, 0.74,
				winui.RGBA(12, 12, 16, 0.00),
				winui.RGBA(12, 12, 16, 0.04),
				winui.RGBA(12, 12, 16, 0.38),
				winui.RGBA(12, 12, 16, 0.78),
			)

			// Seamless bottom fade directly into #0F0F0F canvas (ColBg)
			winui.FillGrad4Rect(
				winui.Rect{X: 0, Y: heroR.Y + heroH*0.40, W: w, H: heroH * 0.60},
				0, true, 0.36, 0.74,
				ColBg.WithAlpha(0.00),
				ColBg.WithAlpha(0.22),
				ColBg.WithAlpha(0.76),
				ColBg,
			)

			// Bottom-right RTL editorial stack (Eyebrow meta chips + Title + Watch/Info CTAs)
			rightEdge := w - padX
			titleSize := float32(42)
			if w < 640 {
				titleSize = 24
			} else if w < 960 {
				titleSize = 32
			}
			watchW, infoW, btnH, btnFont := float32(166), float32(148), float32(44), float32(14)
			if w < 640 {
				watchW, infoW, btnH, btnFont = 136, 120, 38, 12.5
			}
			availTitleW := w - padX*2
			blockW := availTitleW
			if w >= 760 {
				blockW = w * 0.56
				if blockW > 680 {
					blockW = 680
				}
			}
			blockX := rightEdge - blockW
			btnY := heroR.Y + heroH - btnH - 36
			titleH := float32(54)
			if titleSize < 30 {
				titleH = 42
			}
			titleY := btnY - titleH - 14

			// Eyebrow metadata pills (IMDb rating + year) above title
			metaRight := rightEdge
			metaY := titleY - 30
			if hasMeta(hero.Rating) {
				rText := "IMDb " + hero.Rating
				rw := drawBadge(metaRight-winui.MeasureTextWidth(rText, 11.5, 700)-20, metaY, rText, accent.WithAlpha(0.24), ColText, 11.5)
				metaRight -= rw + 8
			}
			if hasMeta(hero.Year) {
				yw := drawBadge(metaRight-winui.MeasureTextWidth(hero.Year, 11.5, 600)-20, metaY, hero.Year, winui.RGBA(255, 255, 255, 0.12), ColText, 11.5)
				metaRight -= yw + 8
			}

			drawShadowText(hero.Title, winui.Rect{X: blockX, Y: titleY, W: blockW, H: titleH},
				titleSize, 700, ColText, alignRightEdge(hero.Title), winui.VAlignCenter, false, true)

			watchBtn := winui.Rect{X: rightEdge - watchW, Y: btnY, W: watchW, H: btnH}
			a.drawPillButton(watchBtn, "تماشا کنید", winui.IconPlay, btnFont, a.getHover("home:hero_btn"), true, accent)

			a.registerHit("home:hero", heroR, true, func(_, _ float32) {
				a.openDetail(hero.URL)
			})
			heroURL := hero.URL
			heroTitle := hero.Title
			a.registerHit("home:hero_btn", watchBtn, true, func(_, _ float32) {
				a.quickPlayFromURL(heroURL, heroTitle)
			})
			if availTitleW >= 270 {
				infoBtn := winui.Rect{X: watchBtn.X - 12 - infoW, Y: btnY, W: infoW, H: btnH}
				a.drawPillButton(infoBtn, "جزئیات بیشتر", -1, btnFont, a.getHover("home:hero_info"), false, accent)
				a.registerHit("home:hero_info", infoBtn, true, func(_, _ float32) {
					a.openDetail(hero.URL)
				})
			}

			// Sleek pagination capsule dots on bottom-left (clickable slide switcher)
			if len(hp.Hero) > 1 {
				const dotH = float32(6)
				const dotGap = float32(7)
				const activeDotW = float32(26)
				const idleDotW = float32(7)
				dx := padX
				dy := btnY + (btnH-dotH)*0.5
				for i := range hp.Hero {
					dw := idleDotW
					col := winui.RGBA(255, 255, 255, 0.34)
					if i == a.heroIdx {
						dw = activeDotW
						col = accent
					}
					dotID := fmt.Sprintf("home:hero_dot:%d", i)
					dhov := a.getHover(dotID)
					if i != a.heroIdx && dhov > 0.05 {
						col = lerpColor(col, winui.RGBA(255, 255, 255, 0.78), dhov)
					}
					if i == a.heroIdx {
						a.drawScaledGlow(dx+dw*0.5, dy+dotH*0.5, 22, 12, a.theme.Preset.Glow, 0.32)
					}
					winui.FillRoundedRect(winui.Rect{X: dx, Y: dy, W: dw, H: dotH}, dotH*0.5, col)
					idxCopy := i
					a.registerHit(dotID, winui.Rect{X: dx - 3, Y: dy - 8, W: dw + 6, H: dotH + 16}, true, func(_, _ float32) {
						a.heroIdx = idxCopy
						a.heroAutoAt = time.Now().Add(7 * time.Second)
					})
					dx += dw + dotGap
				}

				// Refined circular glass edge buttons (< left Next / > right Prev)
				btnSz := float32(42)
				inset := float32(20)
				chevSz := float32(16)
				navY := heroR.Y + headerHeight*0.5 + (heroH-headerHeight*0.5-btnSz)*0.5
				if w < 640 {
					btnSz = 34
					inset = 12
					chevSz = 14
					navY = heroR.Y + heroH*0.40
				}
				navBtns := []struct {
					id   string
					x    float32
					icon int
					step int
				}{
					{"home:hero_next", inset, winui.IconChevronLeft, 1},
					{"home:hero_prev", w - inset - btnSz, winui.IconChevronRight, -1},
				}
				for _, nb := range navBtns {
					r := winui.Rect{X: nb.x, Y: navY, W: btnSz, H: btnSz}
					hov := a.getHover(nb.id)
					cx, cy := r.X+btnSz*0.5, r.Y+btnSz*0.5
					if hov > 0.02 {
						a.drawScaledGlow(cx, cy, btnSz*0.85, btnSz*0.85, a.theme.Preset.Glow, 0.24*hov)
					}
					fill := lerpColor(winui.RGBA(14, 14, 18, 0.52), winui.RGBA(34, 38, 56, 0.88), hov)
					winui.FillRoundedRect(r, btnSz*0.5, fill)
					winui.StrokeRoundedRect(r, btnSz*0.5, 1.0, lerpColor(winui.RGBA(255, 255, 255, 0.20), accent.WithAlpha(0.90), hov))
					winui.DrawIcon(nb.icon, cx, cy, chevSz, 2.0, winui.RGBA(255, 255, 255, 0.94))

					stepDelta := nb.step
					a.registerHit(nb.id, r, true, func(_, _ float32) {
						a.heroIdx = (a.heroIdx + stepDelta + len(hp.Hero)) % len(hp.Hero)
						a.heroAutoAt = time.Now().Add(7 * time.Second)
					})
				}
			}
		}
		y += heroH + 14
	} else {
		y += headerHeight + 10
	}

	// Dismissible update banner below Hero so the hero stays flush to top
	a.dataMu.Lock()
	upd := a.updateResult
	updDismissed := a.updateDismissed
	a.dataMu.Unlock()
	if upd != nil && upd.UpdateAvailable && !updDismissed {
		banH := float32(46)
		banR := winui.Rect{X: padX, Y: y, W: contentW, H: banH}
		a.drawGlassPanel(banR, 14, 0.22, accent)

		closeSz := float32(28)
		closeR := winui.Rect{X: banR.X + 10, Y: banR.Y + (banH-closeSz)*0.5, W: closeSz, H: closeSz}
		a.drawIconCircle(closeR, winui.IconClose, 11, a.getHover("upd:dismiss"), ColTextMuted, winui.RGBA(255, 255, 255, 0.06))
		a.registerHit("upd:dismiss", closeR, true, func(_, _ float32) {
			a.dataMu.Lock()
			a.updateDismissed = true
			a.dataMu.Unlock()
		})

		dlW := float32(124)
		if w < 560 {
			dlW = 104
		}
		dlR := winui.Rect{X: closeR.X + closeSz + 10, Y: banR.Y + 8, W: dlW, H: 30}
		a.drawPillButton(dlR, "دانلود آپدیت", -1, 12, a.getHover("upd:dl"), true, accent)
		targetDL := upd.DownloadURL
		if targetDL == "" {
			targetDL = upd.ReleaseURL
		}
		a.registerHit("upd:dl", dlR, true, func(_, _ float32) {
			_ = openBrowserURL(targetDL)
		})

		msg := fmt.Sprintf("نسخه جدید %s منتشر شد", upd.LatestVersion)
		if w < 540 {
			msg = "آپدیت جدید: " + upd.LatestVersion
		}
		txtX := dlR.X + dlR.W + 14
		txtW := banR.X + banR.W - 18 - txtX
		if txtW > 40 {
			winui.DrawText(msg, winui.Rect{X: txtX, Y: banR.Y, W: txtW, H: banH}, 13, 600, ColText, alignRightEdge(msg), winui.VAlignCenter, false, true)
		}
		y += banH + 18
	}

	// 1.5. Continue Watching RTL Landscape Rail (right below hero spotlight)
	if len(a.watchHistory) > 0 {
		y = a.renderContinueWatchingRow(padX, y, contentW, w, h)
	}

	// 2. Netflix Poster Showcase Rails
	cardW, cardH, cardGap, rowH := cardMetrics(w)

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
	if scrollX > maxRowScroll {
		scrollX = maxRowScroll
		a.rowScrollX[rowID] = maxRowScroll
	}
	if a.rowTargetX[rowID] > maxRowScroll {
		a.rowTargetX[rowID] = maxRowScroll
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

func continueCardMetrics(w float32) (cardW, cardH, cardGap float32) {
	switch {
	case w >= 1000:
		return 292, 164, 14
	case w >= 680:
		return 256, 144, 12
	default:
		return 224, 126, 10
	}
}

func (a *App) renderContinueWatchingRow(padX, y, contentW, w, h float32) float32 {
	cardW, cardH, cardGap := continueCardMetrics(w)
	rowH := float32(46) + cardH + 30
	if y+rowH <= 0 || y >= h {
		return y + rowH
	}

	const rowID = "home:continue"
	heading := "ادامه تماشا"
	winui.DrawText(heading, winui.Rect{X: padX, Y: y, W: contentW, H: 32}, 20, 700, ColText, alignRightEdge(heading), winui.VAlignCenter, false, true)

	scrollX := a.rowScrollX[rowID]
	maxRowScroll := float32(len(a.watchHistory))*(cardW+cardGap) - cardGap - contentW
	if maxRowScroll < 0 {
		maxRowScroll = 0
	}
	if scrollX > maxRowScroll {
		scrollX = maxRowScroll
		a.rowScrollX[rowID] = maxRowScroll
	}
	if a.rowTargetX[rowID] > maxRowScroll {
		a.rowTargetX[rowID] = maxRowScroll
	}

	cardY := y + 46
	rowView := winui.Rect{X: padX - 16, Y: y + 36, W: contentW + 32, H: cardH + 32}
	a.registerRowRegion(rowID, rowView, maxRowScroll)

	winui.PushRectClip(rowView)
	cx := padX + contentW - cardW + scrollX
	for i, entry := range a.watchHistory {
		if cx+cardW >= padX-48 && cx <= padX+contentW+48 {
			a.renderContinueCard(i, entry, cx, cardY, cardW, cardH)
		}
		cx -= cardW + cardGap
	}
	winui.PopRectClip()

	if maxRowScroll > 8 {
		a.renderRailChevronsRTL(rowID, padX, contentW, cardY, cardH, 64, (cardW+cardGap)*2, scrollX, maxRowScroll)
	}
	return y + rowH
}

func formatContinueContext(e history.Entry) string {
	season := strings.TrimSpace(e.SeasonTitle)
	ep := strings.TrimSpace(e.EpisodeLabel)
	switch {
	case season != "" && ep != "":
		if strings.Contains(ep, season) {
			return ep
		}
		return season + " · " + ep
	case ep != "":
		return ep
	case season != "":
		return season
	case strings.TrimSpace(e.Quality) != "":
		return strings.TrimSpace(e.Quality)
	default:
		return ""
	}
}

func formatContinueRemaining(e history.Entry) string {
	if e.Duration > 0 {
		rem := e.Duration - e.Position
		if rem <= 5 {
			return "پخش کامل"
		}
		if rem < 60 {
			return "کمتر از ۱ دقیقه مانده"
		}
		mins := int((rem + 30) / 60)
		return fmt.Sprintf("%d دقیقه مانده", mins)
	}
	if e.Position > 1 {
		return "ادامه تماشا"
	}
	return "شروع تماشا"
}

func (a *App) renderContinueCard(idx int, entry history.Entry, x, y, cardW, cardH float32) {
	cardID := fmt.Sprintf("cw:%d", idx)
	delID := fmt.Sprintf("cw_del:%d", idx)
	hov := a.getHover(cardID)
	delHov := a.getHover(delID)
	vHov := hov
	if delHov*0.55 > vHov {
		vHov = delHov * 0.55
	}

	accent := a.theme.Preset.Accent
	scale := 1.0 + 0.03*vHov
	dw := cardW * scale
	dh := cardH * scale
	dx := x - (dw-cardW)*0.5
	dy := y - (dh-cardH)*0.5

	cardR := winui.Rect{X: dx, Y: dy, W: dw, H: dh}
	hitR := winui.Rect{X: x, Y: y, W: cardW, H: cardH}

	if vHov > 0.02 {
		a.drawScaledGlow(cardR.X+dw*0.5, cardR.Y+dh*0.5, dw*0.64, dh*0.64, a.theme.Preset.Glow, 0.24*vHov)
	}

	thumbURL := entry.ImageURL
	if thumbURL == "" {
		thumbURL = entry.PosterURL
	}
	a.drawCachedImageAligned(thumbURL, cardR, 14, true, 0.20, 1.0)

	// Smooth dark gradient over lower 72% so typography and progress bar remain readable on bright frames
	scrimH := dh * 0.72
	winui.FillGrad4Rect(
		winui.Rect{X: cardR.X, Y: cardR.Y + dh - scrimH, W: dw, H: scrimH},
		14, true, 0.32, 0.68,
		winui.RGBA(10, 10, 14, 0.00),
		winui.RGBA(10, 10, 14, 0.22),
		winui.RGBA(10, 10, 14, 0.70),
		winui.RGBA(10, 10, 14, 0.92),
	)

	strokeCol := lerpColor(ColBorder, accent.WithAlpha(0.90), vHov)
	winui.StrokeRoundedRect(cardR, 14, 1.0+0.6*vHov, strokeCol)

	// Centered Play badge
	playCX := cardR.X + dw*0.5
	playCY := cardR.Y + dh*0.41
	playBg := lerpColor(winui.RGBA(14, 14, 18, 0.52), winui.RGBA(18, 18, 24, 0.86), hov)
	playStroke := lerpColor(winui.RGBA(255, 255, 255, 0.34), accent.WithAlpha(0.95), hov)
	winui.FillCircle(playCX, playCY, 20, playBg)
	winui.StrokeRoundedRect(winui.Rect{X: playCX - 20, Y: playCY - 20, W: 40, H: 40}, 20, 1.3, playStroke)
	playIconCol := lerpColor(winui.RGBA(255, 255, 255, 0.92), accent, hov*0.75)
	if a.theme.Preset.UseGradient {
		playIconCol = lerpColor(winui.RGBA(255, 255, 255, 0.92), a.theme.Preset.Hover, hov*0.75)
	}
	winui.DrawIcon(winui.IconPlay, playCX+1.5, playCY, 16, 0, playIconCol)

	// Top-right episode / season / quality pill
	if ctxBadge := formatContinueContext(entry); ctxBadge != "" {
		maxBadgeW := dw - 58
		if maxBadgeW > 40 {
			tw := winui.MeasureTextWidth(ctxBadge, 10.5, 600)
			pw := tw + 18
			if pw > maxBadgeW {
				pw = maxBadgeW
			}
			pillR := winui.Rect{X: cardR.X + dw - 10 - pw, Y: cardR.Y + 10, W: pw, H: 24}
			winui.FillRoundedRect(pillR, 12, winui.RGBA(12, 12, 18, 0.80))
			winui.StrokeRoundedRect(pillR, 12, 1.0, winui.RGBA(255, 255, 255, 0.16))
			winui.DrawText(ctxBadge, winui.Rect{X: pillR.X + 7, Y: pillR.Y, W: pillR.W - 14, H: pillR.H},
				10.5, 600, ColText, alignRightEdge(ctxBadge), winui.VAlignCenter, false, true)
		}
	}

	// Bottom text overlay: Title + time/remaining status
	padIn := float32(12)
	textW := dw - padIn*2
	barY := cardR.Y + dh - 11
	metaY := barY - 21
	titleY := metaY - 23

	drawShadowText(entry.Title, winui.Rect{X: cardR.X + padIn, Y: titleY, W: textW, H: 22},
		13.5, 700, lerpColor(ColText, winui.RGBA(255, 255, 255, 1.0), vHov), alignRightEdge(entry.Title), winui.VAlignCenter, false, true)

	timeStr := fmtDuration(entry.Position)
	if entry.Duration > 0 {
		timeStr = fmt.Sprintf("%s / %s", fmtDuration(entry.Position), fmtDuration(entry.Duration))
	}
	remStr := formatContinueRemaining(entry)

	timeW := winui.MeasureTextWidth(timeStr, 11, 500) + 6
	if timeW > textW*0.58 {
		timeW = textW * 0.58
	}
	winui.DrawText(timeStr, winui.Rect{X: cardR.X + padIn, Y: metaY, W: timeW, H: 18},
		11, 500, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)
	if textW-timeW > 48 {
		winui.DrawText(remStr, winui.Rect{X: cardR.X + padIn + timeW + 4, Y: metaY, W: textW - timeW - 4, H: 18},
			11, 500, ColTextMuted, alignRightEdge(remStr), winui.VAlignCenter, false, true)
	}

	// Sleek playback progress bar along bottom edge
	trackR := winui.Rect{X: cardR.X + padIn, Y: barY, W: textW, H: 4}
	winui.FillRoundedRect(trackR, 2, winui.RGBA(255, 255, 255, 0.24))

	frac := float32(0)
	if entry.Duration > 0 && entry.Position > 0 {
		frac = float32(entry.Position / entry.Duration)
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
	}
	fillW := trackR.W * frac
	if entry.Position > 1 && fillW < 6 {
		fillW = 6
	}
	if fillW > 0 {
		barCol := accent
		if a.theme.Preset.UseGradient {
			barCol = a.theme.Preset.Hover
		}
		winui.FillRoundedRect(winui.Rect{X: trackR.X, Y: trackR.Y, W: fillW, H: trackR.H}, 2, barCol)
	}

	// Register card click FIRST, then Delete ('×') button LAST so '×' intercepts clicks cleanly
	entryCopy := entry
	a.registerHit(cardID, hitR, true, func(_, _ float32) {
		a.resumeFromHistory(entryCopy)
	})

	delR := winui.Rect{X: cardR.X + 10, Y: cardR.Y + 10, W: 28, H: 28}
	delBg := lerpColor(winui.RGBA(14, 14, 18, 0.80), ColCrimson.WithAlpha(0.94), delHov)
	delBorder := lerpColor(winui.RGBA(255, 255, 255, 0.22), ColCrimson.WithAlpha(0.98), delHov)
	winui.FillCircle(delR.X+14, delR.Y+14, 14, delBg)
	winui.StrokeRoundedRect(delR, 14, 1.0, delBorder)
	winui.DrawIcon(winui.IconClose, delR.X+14, delR.Y+14, 10.5, 2.0, winui.RGBA(255, 255, 255, 0.96))

	delKey := entry.Key
	a.registerHit(delID, delR, true, func(_, _ float32) {
		a.removeFromHistory(delKey)
	})
}
