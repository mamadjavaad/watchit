//go:build windows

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
	secCol := a.theme.Preset.Secondary

	padX := float32(44)
	if w < 960 {
		padX = 28
	}
	contentW := w - padX*2

	a.dataMu.Lock()
	d := a.detail
	loading := a.detailLoading
	errMsg := a.detailErr
	a.dataMu.Unlock()

	if loading && d == nil {
		a.drawScaledGlow(w*0.5, h*0.5, 180, 180, a.theme.Preset.Glow, 0.14)
		winui.DrawSpinner(w*0.5, h*0.47, 26, 3.4, a.spinAngle, accent)
		winui.DrawText("Loading title details & #downloads...", winui.Rect{X: 0, Y: h*0.5 + 16, W: w, H: 28}, 14, 500, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, false)
		a.maxScrollY = 0
		return
	}

	if errMsg != "" && d == nil {
		card := winui.Rect{X: w*0.5 - 240, Y: h*0.36, W: 480, H: 156}
		a.drawGlassPanel(card, 16, 0.4, ColCrimson)
		winui.DrawText("Failed to load page", winui.Rect{X: card.X + 24, Y: card.Y + 24, W: card.W - 48, H: 28}, 16, 700, ColText, winui.AlignCenter, winui.VAlignCenter, false, false)
		winui.DrawText(errMsg, winui.Rect{X: card.X + 24, Y: card.Y + 58, W: card.W - 48, H: 66}, 12.5, 400, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, true, false)
		a.maxScrollY = 0
		return
	}

	if d == nil {
		return
	}

	y := headerHeight + 10 - a.scrollY

	// 1. Inset Rounded Cinema Hero Banner
	bannerH := float32(410)
	bannerR := winui.Rect{X: padX, Y: y, W: contentW, H: bannerH}
	firstURL, firstList, firstIdx := findFirstPlayable(d)

	bannerImg := d.BannerURL
	if bannerImg == "" {
		bannerImg = d.PosterURL
	}
	if bannerR.Y+bannerR.H > -60 && bannerR.Y < h+60 {
		a.drawScaledGlow(bannerR.X+bannerR.W*0.30, bannerR.Y+bannerH*0.55, bannerR.W*0.52, bannerH*0.72, a.theme.Preset.Glow, 0.20)
		a.drawScaledGlow(bannerR.X+bannerR.W*0.75, bannerR.Y+bannerH*0.45, bannerR.W*0.42, bannerH*0.64, secCol, 0.12)

		a.drawCachedImage(bannerImg, bannerR, 20, true, 0.94)
		winui.FillLinearGradRect(bannerR, 20, false,
			winui.RGBA(12, 12, 15, 0.90),
			winui.RGBA(12, 12, 15, 0.12),
		)
		winui.FillLinearGradRect(
			winui.Rect{X: bannerR.X, Y: bannerR.Y + bannerH*0.32, W: bannerR.W, H: bannerH * 0.68},
			20, true,
			winui.RGBA(12, 12, 15, 0.0),
			winui.RGBA(12, 12, 15, 0.92),
		)
		winui.StrokeRoundedRect(bannerR, 20, 1.0, winui.RGBA(255, 255, 255, 0.13))

		posterW := float32(174)
		posterH := float32(258)
		posterR := winui.Rect{X: bannerR.X + 34, Y: bannerR.Y + bannerH - posterH - 32, W: posterW, H: posterH}
		a.drawCachedImage(d.PosterURL, posterR, 12, true, 1.0)
		winui.StrokeRoundedRect(posterR, 12, 1.0, ColBorderHi)

		metaX := posterR.X + posterW + 28
		metaW := bannerR.X + bannerR.W - metaX - 34
		metaY := posterR.Y + 26

		var chips []string
		if d.IsSeries {
			chips = append(chips, "SERIES")
		} else {
			chips = append(chips, "MOVIE")
		}
		if d.Year != "" {
			chips = append(chips, d.Year)
		}
		if d.Rating != "" {
			chips = append(chips, "★ "+d.Rating+"/10 IMDb")
		}
		if d.AgeRating != "" {
			chips = append(chips, d.AgeRating)
		}
		winui.FillCircle(metaX+4, metaY+10, 4, accent)
		winui.DrawText(strings.Join(chips, "   ·   "), winui.Rect{X: metaX + 16, Y: metaY, W: metaW - 16, H: 20},
			12.5, 700, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)

		winui.DrawText(d.Title, winui.Rect{X: metaX, Y: metaY + 32, W: metaW, H: 48},
			34, 700, ColText, winui.AlignLeading, winui.VAlignCenter, false, true)

		btnY := posterR.Y + posterH - 46
		if firstURL != "" {
			playR := winui.Rect{X: metaX, Y: btnY, W: 176, H: 44}
			a.drawPillButton(playR, "Watch Now", winui.IconPlay, 14.5, a.getHover("det:quickplay"), true, accent)
			a.registerHit("det:quickplay", playR, true, func(_, _ float32) {
				a.startPlayback(firstList, firstIdx, d.Title)
			})

			copyR := winui.Rect{X: metaX + 188, Y: btnY, W: 146, H: 44}
			a.drawPillButton(copyR, "Copy Link", winui.IconCopy, 13.5, a.getHover("det:quickcopy"), false, secCol)
			uCopy := firstURL
			a.registerHit("det:quickcopy", copyR, true, func(_, _ float32) {
				winui.SetClipboard(uCopy)
				a.showToast("Direct stream link copied!")
			})
		}
	}
	y += bannerH + 24

	// 2. RTL Split Overview & Genre/Info Box (#181818)
	// RIGHT column (60%): Title + Metadata + Persian Plot (خلاصه داستان)
	// LEFT column (38%): Genre Box (ژانرها) + Directors (کارگردان) + Audio + Country
	y = a.renderRTLSplitInfoCard(d, padX, y, contentW, h, accent, secCol)

	// 3. Cast Rail (بازیگران) with photos from website
	if len(d.Cast) > 0 {
		y = a.renderCastRail(d.Cast, padX, y, contentW, h, accent)
	}

	// 4. #downloads Section (RTL heading)
	dlTitle := "باکس دانلود و پخش آنلاین"
	winui.DrawText(dlTitle, winui.Rect{X: padX, Y: y, W: contentW, H: 30}, 20, 700, ColText, alignRightEdge(dlTitle), winui.VAlignCenter, false, true)
	y += 42

	if !d.IsSeries || len(d.MovieGroups) > 0 {
		for gIdx, grp := range d.MovieGroups {
			y = a.renderMovieGroup(d, gIdx, grp, padX, y, contentW, h)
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

	// 5. Suggested / Related Section (پیشنهادی)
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

func (a *App) renderRTLSplitInfoCard(d *model.MediaDetail, padX, y, contentW, viewH float32, accent, secCol winui.Color) float32 {
	divX := padX + contentW*0.38
	lx := padX + 24
	lw := divX - lx - 24
	rx := divX + 24
	rw := (padX + contentW) - rx - 28

	// Pre-measure RIGHT column (Plot & Summary)
	plotH := float32(0)
	if d.Plot != "" {
		plotH = winui.MeasureTextHeight(d.Plot, rw, 14, 400, true)
	}
	if plotH < 24 {
		plotH = 24
	}
	rightColH := float32(22) + 26 + 24 + 12 + plotH + 24

	// Pre-measure LEFT column (Genre Box + Directors + Audio + Country)
	leftColH := float32(22)
	genreRows := 0
	if len(d.Genres) > 0 {
		curW := float32(0)
		genreRows = 1
		for _, g := range d.Genres {
			pw := winui.MeasureTextWidth(g, 11.5, 600) + 22
			if curW > 0 && curW+pw > lw {
				genreRows++
				curW = pw + 8
			} else {
				curW += pw + 8
			}
		}
		leftColH += 22 + float32(genreRows)*32 + 12
	}
	var dirNames []string
	for i, dir := range d.Directors {
		if i >= 3 {
			break
		}
		dirNames = append(dirNames, dir.Name)
	}
	if len(dirNames) > 0 {
		leftColH += 46
	}
	if d.IsDubbed || d.IsHardsub {
		leftColH += 46
	}
	if d.Country != "" {
		leftColH += 46
	}
	leftColH += 18

	infoCardH := rightColH
	if leftColH > infoCardH {
		infoCardH = leftColH
	}
	if infoCardH < 158 {
		infoCardH = 158
	}

	infoR := winui.Rect{X: padX, Y: y, W: contentW, H: infoCardH}
	if infoR.Y+infoR.H > 0 && infoR.Y < viewH {
		a.drawGlassPanel(infoR, 16, 0.08, accent)

		// LEFT COLUMN: Genre Box + Structured Metadata (RTL-aligned inside left pane)
		ly := infoR.Y + 22
		if len(d.Genres) > 0 {
			winui.DrawText("ژانرها", winui.Rect{X: lx, Y: ly, W: lw, H: 18}, 12, 700, accent, alignRightEdge("ژانرها"), winui.VAlignCenter, false, true)
			ly += 24
			// Draw wrapped Genre pills aligned from right to left inside [lx, lx+lw]
			gxRight := lx + lw
			for _, g := range d.Genres {
				pw := winui.MeasureTextWidth(g, 11.5, 600) + 20
				if gxRight-pw < lx && gxRight < lx+lw {
					ly += 32
					gxRight = lx + lw
				}
				drawBadge(gxRight-pw, ly, g, winui.RGBA(255, 255, 255, 0.08), ColText, 11.5)
				gxRight -= pw + 8
			}
			ly += 36
		}

		if len(dirNames) > 0 {
			winui.DrawText("کارگردان", winui.Rect{X: lx, Y: ly, W: lw, H: 18}, 11.5, 700, ColTextDim, alignRightEdge("کارگردان"), winui.VAlignCenter, false, true)
			dirStr := strings.Join(dirNames, "، ")
			winui.DrawText(dirStr, winui.Rect{X: lx, Y: ly + 19, W: lw, H: 20}, 12.5, 500, ColText, alignRightEdge(dirStr), winui.VAlignCenter, false, true)
			ly += 46
		}

		if d.IsDubbed || d.IsHardsub {
			winui.DrawText("صدا و زیرنویس", winui.Rect{X: lx, Y: ly, W: lw, H: 18}, 11.5, 700, ColTextDim, alignRightEdge("صدا و زیرنویس"), winui.VAlignCenter, false, true)
			var audioInfo []string
			if d.IsDubbed {
				audioInfo = append(audioInfo, "دوبله فارسی")
			}
			if d.IsHardsub {
				audioInfo = append(audioInfo, "زیرنویس چسبیده")
			}
			audStr := strings.Join(audioInfo, "  ·  ")
			winui.DrawText(audStr, winui.Rect{X: lx, Y: ly + 19, W: lw, H: 20}, 12.5, 500, secCol, alignRightEdge(audStr), winui.VAlignCenter, false, true)
			ly += 46
		}

		if d.Country != "" {
			winui.DrawText("کشور سازنده", winui.Rect{X: lx, Y: ly, W: lw, H: 18}, 11.5, 700, ColTextDim, alignRightEdge("کشور سازنده"), winui.VAlignCenter, false, true)
			winui.DrawText(d.Country, winui.Rect{X: lx, Y: ly + 19, W: lw, H: 20}, 12.5, 500, ColText, alignRightEdge(d.Country), winui.VAlignCenter, false, true)
		}

		// Vertical hairline divider
		winui.FillRect(winui.Rect{X: divX, Y: infoR.Y + 22, W: 1, H: infoCardH - 44}, ColBorder)

		// RIGHT COLUMN: Title + Meta + Persian Plot (خلاصه داستان)
		ry := infoR.Y + 22
		plotHeading := "خلاصه داستان"
		winui.DrawText(plotHeading, winui.Rect{X: rx, Y: ry, W: rw, H: 24}, 16, 700, ColText, alignRightEdge(plotHeading), winui.VAlignCenter, false, true)
		ry += 26

		var subMeta []string
		if d.Year != "" {
			subMeta = append(subMeta, d.Year)
		}
		if d.Runtime != "" {
			subMeta = append(subMeta, d.Runtime)
		}
		if d.Satisfaction != "" {
			subMeta = append(subMeta, "رضایت "+d.Satisfaction)
		}
		if len(subMeta) > 0 {
			metaLine := strings.Join(subMeta, "  ·  ")
			winui.DrawText(metaLine, winui.Rect{X: rx, Y: ry, W: rw, H: 20}, 12, 500, ColTextMuted, alignRightEdge(metaLine), winui.VAlignCenter, false, true)
			ry += 26
		} else {
			ry += 8
		}

		if d.Plot != "" {
			winui.DrawText(d.Plot, winui.Rect{X: rx, Y: ry, W: rw, H: plotH + 8}, 14, 400, ColText, alignRightEdge(d.Plot), winui.VAlignTop, true, true)
		}
	}

	return y + infoCardH + 32
}

func (a *App) renderCastRail(cast []model.Person, padX, y, contentW, viewH float32, accent winui.Color) float32 {
	heading := "بازیگران"
	winui.DrawText(heading, winui.Rect{X: padX, Y: y, W: contentW, H: 28}, 20, 700, ColText, alignRightEdge(heading), winui.VAlignCenter, false, true)

	const (
		cardW   = float32(132)
		cardH   = float32(174)
		cardGap = float32(14)
	)
	rowID := "det:cast"
	scrollX := a.rowScrollX[rowID]
	maxRowScroll := float32(len(cast))*(cardW+cardGap) - cardGap - contentW
	if maxRowScroll < 0 {
		maxRowScroll = 0
	}

	rowView := winui.Rect{X: padX - 16, Y: y + 34, W: contentW + 32, H: cardH + 10}
	a.registerRowRegion(rowID, rowView, maxRowScroll)

	if rowView.Y+rowView.H > 0 && rowView.Y < viewH {
		winui.PushRectClip(rowView)
		cx := padX - scrollX
		for i, p := range cast {
			if cx+cardW >= padX-40 && cx <= padX+contentW+40 {
				cid := fmt.Sprintf("cast:%d", i)
				hov := a.getHover(cid)
				cardR := winui.Rect{X: cx, Y: y + 38, W: cardW, H: cardH}
				a.drawGlassPanel(cardR, 14, hov, accent)

				// Monogram fallback circle behind actor photo
				photoSz := float32(78)
				photoX := cx + (cardW-photoSz)*0.5
				photoY := cardR.Y + 16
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

				winui.DrawText(p.Name, winui.Rect{X: cx + 8, Y: photoY + photoSz + 12, W: cardW - 16, H: 20},
					12.5, 600, ColText, winui.AlignCenter, winui.VAlignCenter, false, true)
				if p.Role != "" {
					winui.DrawText(p.Role, winui.Rect{X: cx + 8, Y: photoY + photoSz + 33, W: cardW - 16, H: 18},
						11, 400, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, true)
				}
				a.registerHit(cid, cardR, false, nil)
			}
			cx += cardW + cardGap
		}
		winui.PopRectClip()

		if maxRowScroll > 8 {
			step := (cardW + cardGap) * 3
			pillH := float32(64)
			pillY := y + 38 + (cardH-pillH)*0.5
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

	return y + 38 + cardH + 34
}

func (a *App) renderRelatedRail(title string, items []model.MediaCard, padX, y, contentW, viewH float32) float32 {
	if title == "" {
		title = "پیشنهادی"
	}
	winui.DrawText(title, winui.Rect{X: padX, Y: y, W: contentW, H: 28}, 20, 700, ColText, alignRightEdge(title), winui.VAlignCenter, false, true)

	const (
		cardW   = float32(166)
		cardH   = float32(246)
		cardGap = float32(14)
	)
	rowID := "det:related"
	scrollX := a.rowScrollX[rowID]
	maxRowScroll := float32(len(items))*(cardW+cardGap) - cardGap - contentW
	if maxRowScroll < 0 {
		maxRowScroll = 0
	}

	rowView := winui.Rect{X: padX - 16, Y: y + 32, W: contentW + 32, H: cardH + 74}
	a.registerRowRegion(rowID, rowView, maxRowScroll)

	if rowView.Y+rowView.H > 0 && rowView.Y < viewH {
		winui.PushRectClip(rowView)
		cx := padX - scrollX
		for cIdx, card := range items {
			if cx+cardW >= padX-48 && cx <= padX+contentW+48 {
				cardID := fmt.Sprintf("rel:%d", cIdx)
				a.renderMediaCard(cardID, card, cx, y+42, cardW, cardH)
			}
			cx += cardW + cardGap
		}
		winui.PopRectClip()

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

	return y + 42 + cardH + 64
}

func (a *App) renderMovieGroup(d *model.MediaDetail, gIdx int, grp model.DownloadGroup, padX, y, contentW, viewH float32) float32 {
	tint := a.theme.Preset.Secondary
	if grp.Kind == "dubbed" {
		tint = a.theme.Preset.Accent
	}
	title := grp.Title
	if title == "" {
		title = "لینک‌های دانلود و پخش"
	}
	if y+28 > 0 && y < viewH {
		winui.DrawText(title, winui.Rect{X: padX, Y: y, W: contentW, H: 24}, 15.5, 600, tint, alignRightEdge(title), winui.VAlignCenter, false, true)
	}
	y += 34

	const (
		minCardW = float32(280)
		gap      = float32(14)
		cardH    = float32(128)
	)
	cols := int((contentW + gap) / (minCardW + gap))
	if cols < 1 {
		cols = 1
	} else if cols > 3 {
		cols = 3
	}
	cardW := (contentW - float32(cols-1)*gap) / float32(cols)

	for i, item := range grp.Items {
		col := i % cols
		row := i / cols
		cx := padX + float32(col)*(cardW+gap)
		cy := y + float32(row)*(cardH+gap)

		if cy+cardH > 0 && cy < viewH {
			cardR := winui.Rect{X: cx, Y: cy, W: cardW, H: cardH}
			rowID := fmt.Sprintf("dlm:%d:%d", gIdx, i)
			hov := a.getHover(rowID)
			a.drawGradientCard(cardR, 14, hov, tint)

			qText := item.Quality
			if qText == "" {
				qText = item.Label
			}
			winui.DrawText(qText, winui.Rect{X: cx + 20, Y: cy + 16, W: cardW - 40, H: 24}, 16, 700, ColText, winui.AlignLeading, winui.VAlignCenter, false, false)

			sub := "Direct MKV / MP4 Stream"
			if item.Encoder != "" && item.Encoder != "unknown" {
				sub = "Encoder: " + item.Encoder
			}
			winui.DrawText(sub, winui.Rect{X: cx + 20, Y: cy + 44, W: cardW - 40, H: 20}, 12.5, 400, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)

			playR := winui.Rect{X: cx + 20, Y: cy + cardH - 48, W: 112, H: 34}
			copyR := winui.Rect{X: cx + 140, Y: cy + cardH - 48, W: 94, H: 34}
			a.drawPillButton(playR, "Watch", winui.IconPlay, 12.5, a.getHover(rowID+":pl"), true, tint)
			a.drawPillButton(copyR, "Copy", winui.IconCopy, 12.5, a.getHover(rowID+":cp"), false, tint)

			itemsSlice := grp.Items
			idxCopy := i
			urlCopy := item.URL
			a.registerHit(rowID, cardR, false, nil)
			a.registerHit(rowID+":pl", playR, true, func(_, _ float32) {
				a.startPlayback(itemsSlice, idxCopy, d.Title)
			})
			a.registerHit(rowID+":cp", copyR, true, func(_, _ float32) {
				winui.SetClipboard(urlCopy)
				a.showToast("Direct stream link copied!")
			})
		}
	}

	rows := (len(grp.Items) + cols - 1) / cols
	return y + float32(rows)*(cardH+gap) + 14
}

func (a *App) renderSeasonBlock(d *model.MediaDetail, sIdx int, padX, y, contentW, viewH float32) float32 {
	sb := &d.Seasons[sIdx]
	accent := a.theme.Preset.Accent
	secCol := a.theme.Preset.Secondary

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
		gAccent := secCol
		if grp.Kind == "dubbed" {
			gAccent = accent
		}
		subTitle := grp.Title
		if len(grp.Items) > 0 && grp.Items[0].Quality != "" {
			subTitle += "  —  " + grp.Items[0].Quality
		}
		if y+28 > 0 && y < viewH {
			winui.DrawText(subTitle, winui.Rect{X: padX + 8, Y: y, W: contentW - 16, H: 24}, 13.5, 600, gAccent, alignRightEdge(subTitle), winui.VAlignCenter, false, true)
		}
		y += 30
		y = a.renderEpisodeGrid(d.Title, fmt.Sprintf("s:%d:g:%d", sIdx, gIdx), grp.Items, padX, y, contentW, viewH, gAccent)
		y += 12
	}

	for fIdx, folder := range sb.FolderLinks {
		fID := fmt.Sprintf("fld:%d:%d", sIdx, fIdx)
		btnR := winui.Rect{X: padX, Y: y, W: contentW, H: 42}

		a.dataMu.Lock()
		eps := a.folderItems[folder.URL]
		fLoading := a.folderLoading[folder.URL]
		fErr := a.folderErr[folder.URL]
		a.dataMu.Unlock()

		if btnR.Y+btnR.H > 0 && btnR.Y < viewH {
			if folder.IsFolder {
				lbl := folder.Label
				if fLoading {
					lbl = "Loading episodes..."
				}
				a.drawPillButton(btnR, lbl, winui.IconChevronLeft, 13.5, a.getHover(fID), false, secCol)
				fURL := folder.URL
				a.registerHit(fID, btnR, true, func(_, _ float32) {
					a.expandFolder(fURL)
				})
			} else {
				a.drawPillButton(btnR, folder.Label, winui.IconPlay, 13.5, a.getHover(fID), true, accent)
				items := sb.FolderLinks
				idx := fIdx
				a.registerHit(fID, btnR, true, func(_, _ float32) {
					a.startPlayback(items, idx, d.Title)
				})
			}
		}
		y += 50

		if fErr != "" {
			if y+32 > 0 && y < viewH {
				winui.DrawText(fErr, winui.Rect{X: padX + 12, Y: y, W: contentW - 24, H: 28}, 12.5, 500, ColCrimson, winui.AlignLeading, winui.VAlignCenter, true, false)
			}
			y += 32
		}
		if len(eps) > 0 {
			y = a.renderEpisodeGrid(d.Title, fmt.Sprintf("f:%d:%d", sIdx, fIdx), eps, padX, y, contentW, viewH, accent)
			y += 12
		}
	}

	return y + 10
}

func (a *App) renderEpisodeGrid(seriesTitle, prefix string, items []model.DownloadItem, x, y, w, viewH float32, accent winui.Color) float32 {
	const (
		minBtnW = float32(148)
		gap     = float32(10)
		btnH    = float32(38)
	)
	cols := int((w + gap) / (minBtnW + gap))
	if cols < 2 {
		cols = 2
	}
	btnW := (w - float32(cols-1)*gap) / float32(cols)

	for i, ep := range items {
		col := i % cols
		row := i / cols
		bx := x + float32(col)*(btnW+gap)
		by := y + float32(row)*(btnH+gap)

		if by+btnH > 0 && by < viewH {
			epID := fmt.Sprintf("%s:%d", prefix, i)
			r := winui.Rect{X: bx, Y: by, W: btnW, H: btnH}
			a.drawPillButton(r, ep.Label, winui.IconPlay, 13, a.getHover(epID), false, accent)
			itemsSlice := items
			idx := i
			a.registerHit(epID, r, true, func(_, _ float32) {
				a.startPlayback(itemsSlice, idx, seriesTitle)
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
			if len(g.Items) > 0 {
				return g.Items[0].URL, g.Items, 0
			}
		}
		for i, f := range s.FolderLinks {
			if !f.IsFolder {
				return f.URL, s.FolderLinks, i
			}
		}
	}
	return "", nil, 0
}
