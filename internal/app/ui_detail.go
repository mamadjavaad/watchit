//go:build windows || darwin

package app

import (
	"fmt"
	"strings"
	"unicode/utf8"
	"watchit/internal/model"
	"watchit/internal/winui"
)

func (a *App) renderDetail() {
	w := float32(a.width)
	h := float32(a.height)
	accent := a.theme.Preset.Accent

	padX := layoutPadX(w)
	contentW := w - padX*2

	a.dataMu.Lock()
	d := a.detail
	loading := a.detailLoading
	errMsg := a.detailErr
	a.dataMu.Unlock()

	if loading && d == nil {
		a.drawScaledGlow(w*0.5, h*0.5, 180, 180, a.theme.Preset.Glow, 0.14)
		winui.DrawSpinner(w*0.5, h*0.47, 26, 3.4, a.spinAngle, accent)
		winui.DrawText("در حال دریافت اطلاعات...", winui.Rect{X: 0, Y: h*0.5 + 16, W: w, H: 28}, 14, 500, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, true)
		a.maxScrollY = 0
		return
	}

	if errMsg != "" && d == nil {
		errW := float32(480)
		if contentW < errW {
			errW = contentW
		}
		errY := h * 0.34
		if errY < 76 {
			errY = 76
		}
		card := winui.Rect{X: (w - errW) * 0.5, Y: errY, W: errW, H: 184}
		a.drawGlassPanel(card, 16, 0.4, ColCrimson)
		winui.DrawText("خطا در بارگذاری صفحه", winui.Rect{X: card.X + 24, Y: card.Y + 24, W: card.W - 48, H: 28}, 16, 700, ColText, winui.AlignCenter, winui.VAlignCenter, false, true)
		winui.DrawText(errMsg, winui.Rect{X: card.X + 24, Y: card.Y + 56, W: card.W - 48, H: 52}, 12.5, 400, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, true, true)
		retryR := winui.Rect{X: card.X + card.W*0.5 - 74, Y: card.Y + 124, W: 148, H: 38}
		a.drawPillButton(retryR, "تلاش مجدد", winui.IconRefresh, 13.5, a.getHover("det:retry"), true, accent)
		a.registerHit("det:retry", retryR, true, func(_, _ float32) {
			a.reloadDetail()
		})
		a.maxScrollY = 0
		return
	}

	if d == nil {
		return
	}

	y := -a.scrollY

	// 1. Unified Full-Bleed Cinema Hero Banner (Right-to-Left Accent Glow + Right Poster, Meta, Genres, Plot & Watch CTA)
	y = a.renderUnifiedDetailHero(d, padX, y, w, h, accent)

	// 2. Cast Rail (بازیگران) with photos from website
	if len(d.Cast) > 0 {
		y = a.renderCastRail(d.Cast, padX, y, contentW, h, accent)
	}

	// 3. #downloads Section (RTL heading)
	dlTitle := "باکس دانلود و پخش آنلاین"
	winui.DrawText(dlTitle, winui.Rect{X: padX, Y: y, W: contentW, H: 30}, 20, 700, ColText, alignRightEdge(dlTitle), winui.VAlignCenter, false, true)
	y += 42

	if !d.IsSeries || len(d.MovieGroups) > 0 {
		if len(d.MovieGroups) > 0 {
			y = a.renderMovieDownloads(d, padX, y, contentW, h)
		}
	}

	if len(d.Seasons) > 0 {
		for sIdx := range d.Seasons {
			y = a.renderSeasonBlock(d, sIdx, padX, y, contentW, h)
		}
	}

	if len(d.MovieGroups) == 0 && len(d.Seasons) == 0 {
		emptyR := winui.Rect{X: padX, Y: y, W: contentW, H: 64}
		a.drawGlassPanel(emptyR, 14, 0.08, ColBorder)
		winui.DrawText("لینک قابل پخشی در باکس دانلود یافت نشد.", emptyR, 14, 500, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, true)
		y += 80
	}

	// 4. Suggested / Related Section (پیشنهادی)
	if len(d.Related) > 0 {
		y += 14
		y = a.renderRelatedRail(d.RelatedTitle, d.Related, padX, y, contentW, h)
	}

	totalH := (y + a.scrollY) + 40
	if totalH > h {
		a.maxScrollY = totalH - h
	} else {
		a.maxScrollY = 0
	}
}

func buildDetailMetaChips(d *model.MediaDetail) string {
	var chips []string
	if d.IsSeries {
		chips = append(chips, "سریال")
	} else {
		chips = append(chips, "فیلم")
	}
	if hasMeta(d.Year) {
		chips = append(chips, d.Year)
	}
	if hasMeta(d.Rating) {
		chips = append(chips, "IMDb "+d.Rating+"/10")
	}
	if hasMeta(d.Runtime) {
		chips = append(chips, d.Runtime)
	}
	if hasMeta(d.AgeRating) {
		chips = append(chips, d.AgeRating)
	}
	if hasMeta(d.Satisfaction) {
		chips = append(chips, "رضایت "+d.Satisfaction)
	}
	return strings.Join(chips, "   ·   ")
}

func measureDetailGenreRows(genres []string, maxW float32) int {
	if len(genres) == 0 {
		return 0
	}
	curW := float32(0)
	rows := 1
	for _, g := range genres {
		pw := winui.MeasureTextWidth(g, 11.5, 600) + 20
		if curW > 0 && curW+pw > maxW {
			if rows >= 2 {
				break
			}
			rows++
			curW = pw + 8
		} else {
			curW += pw + 8
		}
	}
	return rows
}

func drawDetailGenrePills(genres []string, minX, rightX, y float32) float32 {
	if len(genres) == 0 {
		return y
	}
	gxRight := rightX
	row := 1
	for _, g := range genres {
		pw := winui.MeasureTextWidth(g, 11.5, 600) + 20
		if gxRight-pw < minX && gxRight < rightX {
			if row >= 2 {
				break
			}
			row++
			y += 32
			gxRight = rightX
		}
		drawBadge(gxRight-pw, y, g, winui.RGBA(12, 12, 18, 0.68), ColText, 11.5)
		gxRight -= pw + 8
	}
	return y + 38
}

func (a *App) drawDetailCTAs(d *model.MediaDetail, firstURL string, firstList []model.DownloadItem, firstIdx int, rightEdge, y, playW, btnH, fontSz float32, accent winui.Color) {
	if firstURL == "" {
		return
	}
	playR := winui.Rect{X: rightEdge - playW, Y: y, W: playW, H: btnH}
	a.drawPillButton(playR, "تماشا کنید", winui.IconPlay, fontSz, a.getHover("det:quickplay"), true, accent)
	a.registerHit("det:quickplay", playR, true, func(_, _ float32) {
		a.startPlayback(firstList, firstIdx, d.Title)
	})
}

func (a *App) renderUnifiedDetailHero(d *model.MediaDetail, padX, y, w, viewH float32, accent winui.Color) float32 {
	compact := w < 720
	contentW := w - padX*2
	firstURL, firstList, firstIdx := findFirstPlayable(d)

	var (
		posterW, posterH float32
		posterX, posterY float32
		infoX, infoW     float32
		titleSize        float32
		plotSize         float32
		playW            float32
		btnH, btnFont    float32
		topH             float32
		plotH            float32
		stackH           float32
		innerH           float32
		bannerH          float32
	)

	if compact {
		posterW, posterH = 112, 166
		posterX = w - padX - posterW
		infoX = padX
		infoW = contentW - posterW - 16
		if infoW < 120 {
			infoW = 120
		}
		titleSize = 24
		plotSize = 14
		playW, btnH, btnFont = 152, 40, 13.5

		genreRows := measureDetailGenreRows(d.Genres, infoW)
		hdrH := float32(24 + 42)
		if genreRows > 0 {
			hdrH += float32(genreRows)*32 + 6
		}
		topH = hdrH
		if posterH > topH {
			topH = posterH
		}

		if d.Plot != "" {
			plotH = winui.MeasureTextHeight(d.Plot, contentW, plotSize, 400, true)
			if plotH > 220 {
				plotH = 220
			}
		}
		belowH := float32(0)
		if plotH > 0 {
			belowH += plotH + 18
		}
		if firstURL != "" {
			belowH += btnH + 8
		}
		bannerH = 64 + topH + 16 + belowH + 28
		targetH := w / 1.85
		if targetH < 360 {
			targetH = 360
		} else if targetH > 440 {
			targetH = 440
		}
		if bannerH < targetH {
			bannerH = targetH
		}
	} else {
		posterW, posterH = 192, 284
		gap := float32(28)
		if w < 1060 {
			posterW, posterH = 152, 224
			gap = 20
		}
		posterX = w - padX - posterW
		maxAvailInfo := posterX - gap - padX
		infoW = w*0.60 - posterW - padX - gap
		if infoW > 620 {
			infoW = 620
		}
		if infoW > maxAvailInfo {
			infoW = maxAvailInfo
		}
		if infoW < 120 {
			infoW = 120
		}
		infoX = posterX - gap - infoW

		titleSize = 34
		if w < 1000 {
			titleSize = 26
		}
		plotSize = 15.5
		if w < 900 {
			plotSize = 14
		}
		playW, btnH, btnFont = 168, 44, 14.5
		if infoW < 320 {
			playW, btnH, btnFont = 148, 40, 13.5
		}

		genreRows := measureDetailGenreRows(d.Genres, infoW)
		if d.Plot != "" {
			plotH = winui.MeasureTextHeight(d.Plot, infoW, plotSize, 400, true)
			if plotH > 230 {
				plotH = 230
			}
		}

		stackH = float32(22 + 52)
		if genreRows > 0 {
			stackH += float32(genreRows)*32 + 10
		}
		if plotH > 0 {
			stackH += plotH + 20
		}
		if firstURL != "" {
			stackH += btnH + 8
		}
		innerH = stackH
		if posterH > innerH {
			innerH = posterH
		}
		bannerH = 40 + innerH + 44
		targetH := w / 2.18
		if w >= 960 {
			if targetH < 420 {
				targetH = 420
			} else if targetH > 580 {
				targetH = 580
			}
		} else {
			if targetH < 380 {
				targetH = 380
			} else if targetH > 480 {
				targetH = 480
			}
		}
		if bannerH < targetH {
			bannerH = targetH
		}
	}

	bannerR := winui.Rect{X: 0, Y: y, W: w, H: bannerH}
	if bannerR.Y+bannerR.H > -80 && bannerR.Y < viewH+80 {
		bannerImg := d.BannerURL
		if bannerImg == "" {
			bannerImg = d.PosterURL
		}

		// Full-bleed cinema banner (top-aligned crop so heads/subjects remain visible)
		a.drawCachedImageAligned(bannerImg, bannerR, 0, true, 0.08, 0.90)
		winui.FillRect(bannerR, winui.RGBA(10, 10, 14, 0.14))

		if compact {
			winui.FillGrad4Rect(
				bannerR, 0, true, 0.25, 0.65,
				winui.RGBA(12, 12, 18, 0.35),
				winui.RGBA(12, 12, 18, 0.68),
				winui.RGBA(12, 12, 18, 0.90),
				ColBg,
			)
		} else if a.theme.Preset.UseGradient {
			winui.FillGrad4Rect(
				bannerR, 0, false, 0.26, 0.50,
				winui.RGBA(15, 18, 30, 0.00),
				winui.RGBA(17, 22, 42, 0.16),
				winui.RGBA(21, 24, 46, 0.78),
				winui.RGBA(24, 14, 20, 0.96),
			)
		} else {
			winui.FillGrad4Rect(
				bannerR, 0, false, 0.26, 0.50,
				winui.RGBA(12, 12, 15, 0.00),
				winui.RGBA(12, 12, 15, 0.16),
				winui.RGBA(12, 12, 15, 0.78),
				winui.RGBA(12, 12, 15, 0.96),
			)
		}

		// Soft elliptical radial glows that feather smoothly to 0.0 inside banner bounds
		if a.theme.GlowScale > 0.01 {
			a.drawScaledGlow(w*0.86, y+bannerH*0.44, w*0.32, bannerH*0.40, a.theme.Preset.Glow, 0.12)
			a.drawScaledGlow(w*0.82, y+bannerH*0.64, w*0.26, bannerH*0.32, a.theme.Preset.Secondary, 0.08)
		}

		// Soft top scrim for floating back button readability while keeping upper artwork clear
		winui.FillGrad4Rect(
			winui.Rect{X: 0, Y: y, W: w, H: 76},
			0, true, 0.36, 0.74,
			winui.RGBA(15, 15, 15, 0.42),
			winui.RGBA(15, 15, 15, 0.16),
			winui.RGBA(15, 15, 15, 0.03),
			winui.RGBA(15, 15, 15, 0.00),
		)

		// Smooth 4-stop bottom fade seamlessly into #0F0F0F canvas
		winui.FillGrad4Rect(
			winui.Rect{X: 0, Y: y + bannerH*0.36, W: w, H: bannerH * 0.64},
			0, true, 0.38, 0.72,
			ColBg.WithAlpha(0.00),
			ColBg.WithAlpha(0.14),
			ColBg.WithAlpha(0.68),
			ColBg,
		)

		var cy float32
		if compact {
			posterY = y + 64
			cy = posterY
		} else {
			contentTopY := y + 36 + (innerH-stackH)*0.4
			posterY = y + 36 + (innerH-posterH)*0.4
			if posterY < y+24 {
				posterY = y + 24
			}
			cy = contentTopY
			if cy < y+24 {
				cy = y + 24
			}
		}

		posterR := winui.Rect{X: posterX, Y: posterY, W: posterW, H: posterH}
		a.drawScaledGlow(posterR.X+posterW*0.5, posterR.Y+posterH*0.5, posterW*0.85, posterH*0.68, a.theme.Preset.Glow, 0.24)
		a.drawCachedImage(d.PosterURL, posterR, 14, true, 1.0)
		winui.StrokeRoundedRect(posterR, 14, 1.0, ColBorderHi)

		// 1) Eyebrow metadata strip
		metaStr := buildDetailMetaChips(d)
		winui.FillCircle(infoX+infoW-4, cy+10, 4, accent)
		drawShadowText(metaStr, winui.Rect{X: infoX, Y: cy, W: infoW - 16, H: 20},
			12, 600, ColTextMuted, alignRightEdge(metaStr), winui.VAlignCenter, false, true)
		cy += 24

		// 2) Title
		titleH := float32(46)
		if compact {
			titleH = 38
		}
		drawShadowText(d.Title, winui.Rect{X: infoX, Y: cy, W: infoW, H: titleH},
			titleSize, 700, ColText, alignRightEdge(d.Title), winui.VAlignCenter, false, true)
		cy += titleH + 6

		// 3) Compact RTL Genre Pills
		cy = drawDetailGenrePills(d.Genres, infoX, infoX+infoW, cy)

		// 4) Plot + 5) CTAs (full contentW below top row on compact, inside infoW on desktop)
		plotX := infoX
		plotW := infoW
		ctaRightEdge := infoX + infoW
		if compact {
			cy = posterY + topH + 16
			plotX = padX
			plotW = contentW
			ctaRightEdge = w - padX
		}
		if plotH > 0 {
			drawShadowText(d.Plot, winui.Rect{X: plotX, Y: cy, W: plotW, H: plotH + 6},
				plotSize, 400, winui.RGBA(244, 246, 250, 0.96), alignRightEdge(d.Plot), winui.VAlignTop, true, true)
			cy += plotH + 20
		}
		a.drawDetailCTAs(d, firstURL, firstList, firstIdx, ctaRightEdge, cy, playW, btnH, btnFont, accent)
	}

	return y + bannerH + 18
}

func (a *App) renderCastRail(cast []model.Person, padX, y, contentW, viewH float32, accent winui.Color) float32 {
	heading := "بازیگران"
	winui.DrawText(heading, winui.Rect{X: padX, Y: y, W: contentW, H: 32}, 20, 700, ColText, alignRightEdge(heading), winui.VAlignCenter, false, true)

	cardW, cardH, cardGap, photoSz := float32(132), float32(182), float32(14), float32(78)
	if float32(a.width) < 680 {
		cardW, cardH, cardGap, photoSz = 114, 166, 10, 66
	}
	rowID := "det:cast"
	scrollX := a.rowScrollX[rowID]
	maxRowScroll := float32(len(cast))*(cardW+cardGap) - cardGap - contentW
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

	rowView := winui.Rect{X: padX - 16, Y: y + 38, W: contentW + 32, H: cardH + 12}
	a.registerRowRegion(rowID, rowView, maxRowScroll)

	if rowView.Y+rowView.H > 0 && rowView.Y < viewH {
		winui.PushRectClip(rowView)
		cx := padX + contentW - cardW + scrollX
		for i, p := range cast {
			if cx+cardW >= padX-40 && cx <= padX+contentW+40 {
				cid := fmt.Sprintf("cast:%d", i)
				hov := a.getHover(cid)
				cardR := winui.Rect{X: cx, Y: y + 44, W: cardW, H: cardH}
				a.drawGlassPanel(cardR, 14, hov, accent)

				// Monogram fallback circle behind actor photo
				photoX := cx + (cardW-photoSz)*0.5
				photoY := cardR.Y + 14
				photoR := winui.Rect{X: photoX, Y: photoY, W: photoSz, H: photoSz}

				winui.FillCircle(photoX+photoSz*0.5, photoY+photoSz*0.5, photoSz*0.5, winui.RGBA(34, 36, 44, 1.0))
				initial := "?"
				if r, size := utf8.DecodeRuneInString(p.Name); size > 0 {
					initial = strings.ToUpper(string(r))
				}
				winui.DrawText(initial, photoR, 24, 700, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, false)

				if p.PhotoURL != "" {
					a.drawCachedImage(p.PhotoURL, photoR, photoSz*0.5, true, 1.0)
				}
				winui.StrokeRoundedRect(photoR, photoSz*0.5, 1.2+0.6*hov, lerpColor(ColBorderHi, accent.WithAlpha(0.85), hov))

				winui.DrawText(p.Name, winui.Rect{X: cx + 8, Y: photoY + photoSz + 12, W: cardW - 16, H: 22},
					12.5, 600, ColText, winui.AlignCenter, winui.VAlignCenter, false, true)
				if p.Role != "" {
					winui.DrawText(p.Role, winui.Rect{X: cx + 8, Y: photoY + photoSz + 36, W: cardW - 16, H: 20},
						11, 400, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, true)
				}
				a.registerHit(cid, cardR, false, nil)
			}
			cx -= cardW + cardGap
		}
		winui.PopRectClip()

		if maxRowScroll > 8 {
			a.renderRailChevronsRTL(rowID, padX, contentW, y+44, cardH, 64, (cardW+cardGap)*3, scrollX, maxRowScroll)
		}
	}

	return y + 44 + cardH + 38
}

func (a *App) renderRelatedRail(title string, items []model.MediaCard, padX, y, contentW, viewH float32) float32 {
	if title == "" {
		title = "پیشنهادی"
	}
	winui.DrawText(title, winui.Rect{X: padX, Y: y, W: contentW, H: 32}, 20, 700, ColText, alignRightEdge(title), winui.VAlignCenter, false, true)

	cardW, cardH, cardGap, _ := cardMetrics(float32(a.width))
	rowID := "det:related"
	scrollX := a.rowScrollX[rowID]
	maxRowScroll := float32(len(items))*(cardW+cardGap) - cardGap - contentW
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

	if rowView.Y+rowView.H > 0 && rowView.Y < viewH {
		winui.PushRectClip(rowView)
		cx := padX + contentW - cardW + scrollX
		for cIdx, card := range items {
			if cx+cardW >= padX-48 && cx <= padX+contentW+48 {
				cardID := fmt.Sprintf("rel:%d", cIdx)
				a.renderMediaCard(cardID, card, cx, y+48, cardW, cardH)
			}
			cx -= cardW + cardGap
		}
		winui.PopRectClip()

		if maxRowScroll > 8 {
			a.renderRailChevronsRTL(rowID, padX, contentW, y+48, cardH, 74, (cardW+cardGap)*3, scrollX, maxRowScroll)
		}
	}

	return y + 48 + cardH + 80
}

func (a *App) renderMovieDownloads(d *model.MediaDetail, padX, y, contentW, viewH float32) float32 {
	accent := a.theme.Preset.Accent
	groups := d.MovieGroups
	if len(groups) == 0 {
		return y
	}
	if a.detailMovieTab < 0 || a.detailMovieTab >= len(groups) {
		a.detailMovieTab = 0
	}

	// Clean RTL version tabs when multiple groups exist (e.g. دوبله فارسی | زیرنویس چسبیده)
	if len(groups) > 1 {
		const tabH = float32(34)
		const tabGap = float32(8)
		curRight := padX + contentW
		firstInRow := true
		for gIdx, grp := range groups {
			lbl := grp.Title
			if lbl == "" {
				lbl = fmt.Sprintf("نسخه %d", gIdx+1)
			}
			tw := winui.MeasureTextWidth(lbl, 12.5, 600) + 28
			if tw < 88 {
				tw = 88
			}
			if tw > contentW {
				tw = contentW
			}
			if !firstInRow && curRight-tw < padX {
				y += tabH + 8
				curRight = padX + contentW
				firstInRow = true
			}
			tx := curRight - tw
			if y+tabH > 0 && y < viewH {
				tabID := fmt.Sprintf("dlmtab:%d", gIdx)
				tabR := winui.Rect{X: tx, Y: y, W: tw, H: tabH}
				a.drawPillButton(tabR, lbl, -1, 12.5, a.getHover(tabID), gIdx == a.detailMovieTab, accent)
				idxCopy := gIdx
				a.registerHit(tabID, tabR, true, func(_, _ float32) {
					a.detailMovieTab = idxCopy
				})
			}
			curRight = tx - tabGap
			firstInRow = false
		}
		y += tabH + 14
	} else if groups[0].Title != "" {
		if y+24 > 0 && y < viewH {
			winui.DrawText(groups[0].Title, winui.Rect{X: padX, Y: y, W: contentW, H: 22}, 14, 600, ColTextMuted, alignRightEdge(groups[0].Title), winui.VAlignCenter, false, true)
		}
		y += 30
	}

	grp := groups[a.detailMovieTab]
	const (
		rowH   = float32(52)
		rowGap = float32(8)
	)
	for i, item := range grp.Items {
		ry := y + float32(i)*(rowH+rowGap)
		if ry+rowH > 0 && ry < viewH {
			rowR := winui.Rect{X: padX, Y: ry, W: contentW, H: rowH}
			rowID := fmt.Sprintf("dlm:%d:%d", a.detailMovieTab, i)
			hov := a.getHover(rowID)
			a.drawGlassPanel(rowR, 12, hov, accent)

			// Left: compact Play pill + subtle Copy icon circle
			copySz := float32(32)
			playW := float32(88)
			btnY := ry + (rowH-32)*0.5
			playR := winui.Rect{X: rowR.X + 12, Y: btnY, W: playW, H: 32}
			copyR := winui.Rect{X: playR.X + playW + 8, Y: btnY, W: copySz, H: copySz}

			a.drawPillButton(playR, "تماشا", winui.IconPlay, 12, a.getHover(rowID+":pl"), true, accent)
			cpHov := a.getHover(rowID + ":cp")
			a.drawIconCircle(copyR, winui.IconCopy, 14, cpHov, lerpColor(ColTextMuted, ColText, cpHov), winui.RGBA(255, 255, 255, 0.06+0.08*cpHov))

			// Right: Quality label, Middle: clean size / encoder tag
			qText := item.Quality
			if qText == "" {
				qText = item.Label
			}
			meta := ""
			if hasMeta(item.Size) && hasMeta(item.Encoder) {
				meta = item.Size + "  ·  " + item.Encoder
			} else if hasMeta(item.Size) {
				meta = item.Size
			} else if hasMeta(item.Encoder) {
				meta = item.Encoder
			}

			leftUsed := copyR.X + copySz + 14
			availW := (rowR.X + rowR.W - 16) - leftUsed
			if meta != "" && availW > 220 {
				metaW := winui.MeasureTextWidth(meta, 12, 500) + 12
				if metaW > availW*0.42 {
					metaW = availW * 0.42
				}
				winui.DrawText(meta, winui.Rect{X: leftUsed, Y: ry, W: metaW, H: rowH}, 12, 500, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, true)
				winui.DrawText(qText, winui.Rect{X: leftUsed + metaW + 10, Y: ry, W: availW - metaW - 10, H: rowH}, 14, 700, ColText, winui.AlignTrailing, winui.VAlignCenter, false, false)
			} else {
				winui.DrawText(qText, winui.Rect{X: leftUsed, Y: ry, W: availW, H: rowH}, 14, 700, ColText, winui.AlignTrailing, winui.VAlignCenter, false, false)
			}

			itemsSlice := grp.Items
			idxCopy := i
			urlCopy := item.URL
			// Register row click FIRST (plays directly), then copy icon LAST so copy intercepts cleanly
			a.registerHit(rowID, rowR, true, func(_, _ float32) {
				a.startPlayback(itemsSlice, idxCopy, d.Title)
			})
			a.registerHit(rowID+":pl", playR, true, func(_, _ float32) {
				a.startPlayback(itemsSlice, idxCopy, d.Title)
			})
			a.registerHit(rowID+":cp", copyR, true, func(_, _ float32) {
				winui.SetClipboard(urlCopy)
				a.showToast("لینک پخش کپی شد!")
			})
		}
	}

	return y + float32(len(grp.Items))*(rowH+rowGap) + 14
}

func (a *App) renderSeasonBlock(d *model.MediaDetail, sIdx int, padX, y, contentW, viewH float32) float32 {
	sb := &d.Seasons[sIdx]
	accent := a.theme.Preset.Accent

	hdrR := winui.Rect{X: padX, Y: y, W: contentW, H: 52}
	hdrID := fmt.Sprintf("seas:%d", sIdx)
	hov := a.getHover(hdrID)

	if hdrR.Y+hdrR.H > 0 && hdrR.Y < viewH {
		a.drawGlassPanel(hdrR, 12, hov, accent)
		// RTL Season Header: chevron on right, title right-aligned, status badge on left
		chev := winui.IconChevronLeft
		if sb.Expanded {
			chev = winui.IconChevronDown
		}
		winui.DrawIcon(chev, hdrR.X+hdrR.W-24, hdrR.Y+26, 13, 2.0, accent)
		badgeW := float32(0)
		if sb.Badge != "" {
			badgeW = drawBadge(hdrR.X+18, hdrR.Y+14, sb.Badge, accent.WithAlpha(0.18), accent, 11.5) + 16
		}
		winui.DrawText(sb.Title, winui.Rect{X: hdrR.X + 20 + badgeW, Y: hdrR.Y, W: contentW - 64 - badgeW, H: hdrR.H},
			15, 700, ColText, alignRightEdge(sb.Title), winui.VAlignCenter, false, true)

		a.registerHit(hdrID, hdrR, true, func(_, _ float32) {
			sb.Expanded = !sb.Expanded
		})
	}
	y += 60

	if !sb.Expanded {
		return y + 6
	}

	for gIdx, grp := range sb.Groups {
		tiers := model.GroupItemsByQualityTier(grp.Items, "", grp.Kind)
		if len(tiers) == 0 {
			continue
		}
		if grp.Title != "" {
			if y+28 > 0 && y < viewH {
				winui.DrawText(grp.Title, winui.Rect{X: padX + 8, Y: y, W: contentW - 16, H: 24}, 14, 600, ColTextMuted, alignRightEdge(grp.Title), winui.VAlignCenter, false, true)
			}
			y += 30
		}
		y = a.renderSeriesTierSection(d.Title, fmt.Sprintf("s:%d:g:%d", sIdx, gIdx), tiers, padX, y, contentW, viewH, accent)
		y += 10
	}

	var directItems []model.DownloadItem
	for _, link := range sb.FolderLinks {
		if !link.IsFolder && link.URL != "" {
			directItems = append(directItems, link)
		}
	}
	if len(directItems) > 0 {
		tiers := model.GroupItemsByQualityTier(directItems, sb.Title, "")
		if len(tiers) > 0 {
			y = a.renderSeriesTierSection(d.Title, fmt.Sprintf("s:%d:direct", sIdx), tiers, padX, y, contentW, viewH, accent)
			y += 10
		}
	}

	for fIdx, folder := range sb.FolderLinks {
		if !folder.IsFolder {
			continue
		}
		fID := fmt.Sprintf("fld:%d:%d", sIdx, fIdx)
		btnR := winui.Rect{X: padX, Y: y, W: contentW, H: 46}

		a.dataMu.Lock()
		eps := a.folderItems[folder.URL]
		fLoading := a.folderLoading[folder.URL]
		fErr := a.folderErr[folder.URL]
		fExp := a.folderExpanded[folder.URL]
		a.dataMu.Unlock()

		var tiers []model.QualityTier
		if len(eps) > 0 {
			tiers = model.GroupItemsByQualityTier(eps, folder.Label, folder.AudioKind)
		}

		if btnR.Y+btnR.H > 0 && btnR.Y < viewH {
			fHov := a.getHover(fID)
			a.drawGlassPanel(btnR, 12, fHov, accent)
			chev := winui.IconChevronLeft
			if fExp && len(eps) > 0 {
				chev = winui.IconChevronDown
			}
			winui.DrawIcon(chev, btnR.X+btnR.W-22, btnR.Y+btnR.H*0.5, 13, 2.0, accent)

			statusText := "مشاهده قسمت‌ها"
			statusCol := ColTextMuted
			if fLoading {
				statusText = "در حال دریافت..."
				statusCol = accent
			} else if len(tiers) > 1 {
				statusText = fmt.Sprintf("\u200F%d قسمت · \u200F%d کیفیت", len(eps), len(tiers))
			} else if len(eps) > 0 {
				statusText = fmt.Sprintf("\u200F%d قسمت", len(eps))
			}
			statusW := drawBadge(btnR.X+14, btnR.Y+(btnR.H-24)*0.5, statusText, winui.RGBA(255, 255, 255, 0.06), statusCol, 11) + 16
			if fLoading {
				winui.DrawSpinner(btnR.X+14+statusW+6, btnR.Y+btnR.H*0.5, 7, 1.8, a.spinAngle, accent)
				statusW += 22
			}
			winui.DrawText(folder.Label, winui.Rect{X: btnR.X + 16 + statusW, Y: btnR.Y, W: btnR.W - 56 - statusW, H: btnR.H},
				14, 600, ColText, alignRightEdge(folder.Label), winui.VAlignCenter, false, true)

			fURL := folder.URL
			a.registerHit(fID, btnR, true, func(_, _ float32) {
				a.toggleFolder(fURL)
			})
		}
		y += 54

		if fErr != "" {
			if y+32 > 0 && y < viewH {
				winui.DrawText(fErr, winui.Rect{X: padX + 12, Y: y, W: contentW - 24, H: 28}, 12.5, 500, ColCrimson, alignRightEdge(fErr), winui.VAlignCenter, true, true)
			}
			y += 32
		}
		if len(tiers) > 0 && fExp {
			y = a.renderSeriesTierSection(d.Title, fmt.Sprintf("f:%d:%d", sIdx, fIdx), tiers, padX, y, contentW, viewH, accent)
			y += 10
		}
	}

	return y + 10
}

func (a *App) renderSeriesTierSection(seriesTitle, tierKey string, tiers []model.QualityTier, padX, y, contentW, viewH float32, accent winui.Color) float32 {
	if len(tiers) == 0 {
		return y
	}
	sel := a.selectedTier[tierKey]
	if sel < 0 || sel >= len(tiers) {
		sel = 0
		a.selectedTier[tierKey] = 0
	}

	// RTL wrapping Quality Selector pills when multiple qualities exist
	if len(tiers) > 1 {
		const (
			pillH   = float32(34)
			pillGap = float32(8)
			rowGap  = float32(8)
		)
		curRight := padX + contentW
		firstInRow := true
		for i, tier := range tiers {
			pw := winui.MeasureTextWidth(tier.Label, 12.5, 600) + 28
			if pw < 76 {
				pw = 76
			}
			if pw > contentW {
				pw = contentW
			}
			if !firstInRow && curRight-pw < padX {
				y += pillH + rowGap
				curRight = padX + contentW
				firstInRow = true
			}
			px := curRight - pw
			if y+pillH > 0 && y < viewH {
				pillID := fmt.Sprintf("qpill:%s:%d", tierKey, i)
				pillR := winui.Rect{X: px, Y: y, W: pw, H: pillH}
				a.drawPillButton(pillR, tier.Label, -1, 12.5, a.getHover(pillID), i == sel, accent)
				idxCopy := i
				a.registerHit(pillID, pillR, true, func(_, _ float32) {
					a.selectedTier[tierKey] = idxCopy
				})
			}
			curRight = px - pillGap
			firstInRow = false
		}
		y += pillH + 10
	}

	// Active tier metadata bar + Copy All Season Links button
	active := tiers[sel]
	qualText := active.Quality
	if qualText == "" {
		qualText = active.ShortLabel
	}
	if active.Encoder != "" && !strings.Contains(strings.ToLower(qualText), strings.ToLower(active.Encoder)) {
		qualText = strings.TrimSpace(qualText + " " + active.Encoder)
	}
	infoStr := fmt.Sprintf("\u200Fکیفیت : \u200E%s\u200F   ·   تعداد قسمت : %d", qualText, len(active.Items))
	if qualText == "" {
		infoStr = fmt.Sprintf("\u200Fتعداد قسمت : %d", len(active.Items))
	}

	const copyAllW = float32(146)
	const copyAllH = float32(30)
	copyAllID := fmt.Sprintf("cpall:%s:t%d", tierKey, sel)
	copySeason := func() {
		var urls []string
		for _, it := range active.Items {
			if it.URL != "" {
				urls = append(urls, it.URL)
			}
		}
		if len(urls) > 0 {
			winui.SetClipboard(strings.Join(urls, "\r\n"))
			a.showToast(fmt.Sprintf("لینک %d قسمت کپی شد!", len(urls)))
		}
	}

	if contentW >= 420 {
		if y+copyAllH > 0 && y < viewH {
			copyAllR := winui.Rect{X: padX, Y: y, W: copyAllW, H: copyAllH}
			a.drawPillButton(copyAllR, "کپی لینک‌های فصل", winui.IconCopy, 11.5, a.getHover(copyAllID), false, accent)
			a.registerHit(copyAllID, copyAllR, true, func(_, _ float32) { copySeason() })
			winui.DrawText(infoStr, winui.Rect{X: padX + copyAllW + 12, Y: y, W: contentW - copyAllW - 20, H: copyAllH},
				12, 500, ColTextDim, alignRightEdge(infoStr), winui.VAlignCenter, false, true)
		}
		y += copyAllH + 8
	} else {
		if y+24 > 0 && y < viewH {
			winui.DrawText(infoStr, winui.Rect{X: padX + 8, Y: y, W: contentW - 16, H: 20},
				12, 500, ColTextDim, alignRightEdge(infoStr), winui.VAlignCenter, false, true)
		}
		y += 24
		if y+copyAllH > 0 && y < viewH {
			copyAllR := winui.Rect{X: padX + contentW - copyAllW, Y: y, W: copyAllW, H: copyAllH}
			a.drawPillButton(copyAllR, "کپی لینک‌های فصل", winui.IconCopy, 11.5, a.getHover(copyAllID), false, accent)
			a.registerHit(copyAllID, copyAllR, true, func(_, _ float32) { copySeason() })
		}
		y += copyAllH + 8
	}

	return a.renderEpisodeGrid(seriesTitle, fmt.Sprintf("%s:t%d", tierKey, sel), active.Items, padX, y, contentW, viewH, accent)
}

func (a *App) renderEpisodeGrid(seriesTitle, prefix string, items []model.DownloadItem, x, y, w, viewH float32, accent winui.Color) float32 {
	const (
		minBtnW = float32(168)
		gap     = float32(10)
		btnH    = float32(40)
		copyW   = float32(36)
	)
	cols := int((w + gap) / (minBtnW + gap))
	if w >= 340 && cols < 2 {
		cols = 2
	} else if cols < 1 {
		cols = 1
	}
	btnW := (w - float32(cols-1)*gap) / float32(cols)

	for i, ep := range items {
		col := i % cols
		row := i / cols
		// RTL episode layout: Episode 1 starts on the right edge and flows leftward
		bx := x + w - btnW - float32(col)*(btnW+gap)
		by := y + float32(row)*(btnH+gap)

		if by+btnH > 0 && by < viewH {
			epID := fmt.Sprintf("%s:%d", prefix, i)
			cpID := epID + ":cp"
			playHov := a.getHover(epID)
			cpHov := a.getHover(cpID)
			anyHov := playHov
			if cpHov > anyHov {
				anyHov = cpHov
			}

			cardR := winui.Rect{X: bx, Y: by, W: btnW, H: btnH}
			copyR := winui.Rect{X: bx, Y: by, W: copyW, H: btnH}
			playR := winui.Rect{X: bx + copyW, Y: by, W: btnW - copyW, H: btnH}

			if anyHov > 0.02 {
				a.drawScaledGlow(bx+btnW*0.5, by+btnH*0.5, btnW*0.55, btnH*0.85, a.theme.Preset.Glow, 0.14*anyHov)
			}
			winui.FillRoundedRect(cardR, 12, lerpColor(winui.RGBA(32, 32, 38, 0.88), winui.RGBA(46, 46, 54, 0.96), playHov))

			winui.PushRoundedClip(cardR, 12)
			if cpHov > 0.02 {
				winui.FillRect(copyR, accent.WithAlpha(0.22*cpHov))
			}
			winui.PopRoundedClip()

			winui.FillRect(winui.Rect{X: bx + copyW, Y: by + 8, W: 1, H: btnH - 16}, ColBorder)
			winui.StrokeRoundedRect(cardR, 12, 1.0, lerpColor(ColBorderHi, accent.WithAlpha(0.80), anyHov))

			cpIconCol := lerpColor(ColTextMuted, accent, cpHov)
			if a.theme.Preset.UseGradient && cpHov > 0.05 {
				cpIconCol = lerpColor(ColTextMuted, ColText, cpHov)
			}
			winui.DrawIcon(winui.IconCopy, copyR.X+copyW*0.5, copyR.Y+btnH*0.5, 13.5, 1.7, cpIconCol)

			playIconCol := lerpColor(ColTextMuted, accent, playHov)
			if a.theme.Preset.UseGradient && playHov > 0.05 {
				playIconCol = lerpColor(ColTextMuted, ColText, playHov)
			}
			iconX := playR.X + playR.W - 18
			winui.DrawIcon(winui.IconPlay, iconX, playR.Y+btnH*0.5, 12, 1.8, playIconCol)
			winui.DrawText(ep.Label, winui.Rect{X: playR.X + 8, Y: playR.Y, W: playR.W - 36, H: btnH},
				13, 600, lerpColor(ColText, winui.RGBA(255, 255, 255, 1.0), playHov), alignRightEdge(ep.Label), winui.VAlignCenter, false, true)

			itemsSlice := items
			idx := i
			epURL := ep.URL
			epLabel := ep.Label
			a.registerHit(epID, playR, true, func(_, _ float32) {
				a.startPlayback(itemsSlice, idx, seriesTitle)
			})
			a.registerHit(cpID, copyR, true, func(_, _ float32) {
				winui.SetClipboard(epURL)
				a.showToast("لینک " + epLabel + " کپی شد!")
			})
		}
	}

	rows := (len(items) + cols - 1) / cols
	return y + float32(rows)*(btnH+gap)
}

func findFirstPlayable(d *model.MediaDetail) (string, []model.DownloadItem, int) {
	for _, g := range d.MovieGroups {
		if len(g.Items) > 0 {
			return g.Items[0].URL, g.Items, 0
		}
	}
	for _, s := range d.Seasons {
		for _, g := range s.Groups {
			if tiers := model.GroupItemsByQualityTier(g.Items, "", g.Kind); len(tiers) > 0 && len(tiers[0].Items) > 0 {
				return tiers[0].Items[0].URL, tiers[0].Items, 0
			}
		}
		var direct []model.DownloadItem
		for _, f := range s.FolderLinks {
			if !f.IsFolder && f.URL != "" {
				direct = append(direct, f)
			}
		}
		if len(direct) > 0 {
			if tiers := model.GroupItemsByQualityTier(direct, s.Title, ""); len(tiers) > 0 && len(tiers[0].Items) > 0 {
				return tiers[0].Items[0].URL, tiers[0].Items, 0
			}
		}
	}
	return "", nil, 0
}
