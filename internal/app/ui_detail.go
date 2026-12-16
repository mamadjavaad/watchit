//go:build windows

package app

import (
	"fmt"
	"strings"
	"watchit/internal/model"
	"watchit/internal/winui"
)

func (a *App) renderDetail() {
	w := float32(a.width)
	h := float32(a.height)

	a.dataMu.Lock()
	d := a.detail
	loading := a.detailLoading
	errMsg := a.detailErr
	a.dataMu.Unlock()

	if loading && d == nil {
		winui.DrawRadialGlow(w*0.5, h*0.5, 180, 180, ColAccent, 0.14)
		winui.DrawSpinner(w*0.5, h*0.47, 26, 3.4, a.spinAngle, ColAccent)
		winui.DrawText("Loading title details & #downloads...", winui.Rect{X: 0, Y: h*0.5 + 16, W: w, H: 28}, 14, 500, ColTextMuted, winui.AlignCenter, false, false)
		a.maxScrollY = 0
		return
	}

	if errMsg != "" && d == nil {
		card := winui.Rect{X: w*0.5 - 240, Y: h*0.36, W: 480, H: 150}
		drawGlassPanel(card, 16, 0.4, ColCrimson)
		winui.DrawText("Failed to load page", winui.Rect{X: card.X + 20, Y: card.Y + 24, W: card.W - 40, H: 28}, 16, 700, ColText, winui.AlignCenter, false, false)
		winui.DrawText(errMsg, winui.Rect{X: card.X + 20, Y: card.Y + 58, W: card.W - 40, H: 60}, 12.5, 400, ColTextMuted, winui.AlignCenter, true, false)
		a.maxScrollY = 0
		return
	}

	if d == nil {
		return
	}

	winui.PushRectClip(winui.Rect{X: 0, Y: headerHeight, W: w, H: h - headerHeight})
	defer winui.PopRectClip()

	padX := float32(36)
	contentW := w - padX*2
	y := headerHeight + 18 - a.scrollY

	// 1. Cinema Banner + Floating Poster + Meta
	bannerH := float32(350)
	bannerR := winui.Rect{X: padX, Y: y, W: contentW, H: bannerH}

	winui.DrawRadialGlow(bannerR.X+bannerR.W*0.35, bannerR.Y+bannerH*0.5, bannerR.W*0.55, bannerH*0.75, ColAccent, 0.14)
	winui.DrawRadialGlow(bannerR.X+bannerR.W*0.75, bannerR.Y+bannerH*0.5, bannerR.W*0.42, bannerH*0.68, ColCyan, 0.11)

	bannerImg := d.BannerURL
	if bannerImg == "" {
		bannerImg = d.PosterURL
	}
	if bannerR.Y+bannerR.H > headerHeight && bannerR.Y < h {
		a.drawCachedImage(bannerImg, bannerR, 20, true, 0.92)
		winui.FillLinearGradRect(bannerR, 20, true,
			winui.RGBA(8, 10, 16, 0.25),
			winui.RGBA(8, 10, 16, 0.94),
		)
		winui.FillLinearGradRect(bannerR, 20, false,
			winui.RGBA(8, 10, 16, 0.72),
			winui.RGBA(8, 10, 16, 0.20),
		)
		winui.StrokeRoundedRect(bannerR, 20, 1.2, ColBorderHi)

		// Floating poster inside banner
		posterW := float32(180)
		posterH := float32(268)
		posterR := winui.Rect{X: bannerR.X + 28, Y: bannerR.Y + bannerH - posterH - 28, W: posterW, H: posterH}
		winui.DrawRadialGlow(posterR.X+posterW*0.5, posterR.Y+posterH*0.5, posterW*0.75, posterH*0.65, ColAccent, 0.18)
		a.drawCachedImage(d.PosterURL, posterR, 14, true, 1.0)
		winui.StrokeRoundedRect(posterR, 14, 1.2, ColBorderHi)

		// Title & metadata to the right of poster
		metaX := posterR.X + posterW + 28
		metaW := bannerR.X + bannerR.W - metaX - 28
		metaY := posterR.Y + 18

		winui.DrawText(d.Title, winui.Rect{X: metaX, Y: metaY, W: metaW, H: 44}, 28, 700, ColText, winui.AlignLeading, false, true)
		metaY += 52

		// Badges row
		bx := metaX
		if d.Rating != "" {
			bx += drawPillBadge(bx, metaY, "★ IMDb "+d.Rating+"/10", ColGold.WithAlpha(0.22), ColGold, 12.5) + 8
		}
		if d.Satisfaction != "" {
			bx += drawPillBadge(bx, metaY, "♥ "+d.Satisfaction, ColAccent.WithAlpha(0.18), ColAccent, 12) + 8
		}
		if d.IsDubbed {
			bx += drawPillBadge(bx, metaY, "دوبله فارسی", ColAccent.WithAlpha(0.20), ColAccent, 12) + 8
		}
		if d.IsHardsub {
			bx += drawPillBadge(bx, metaY, "زیرنویس چسبیده", ColCyan.WithAlpha(0.20), ColCyan, 12) + 8
		}
		if d.AgeRating != "" {
			drawPillBadge(bx, metaY, d.AgeRating, winui.RGBA(255, 255, 255, 0.10), ColTextMuted, 12)
		}
		metaY += 40

		// Genres pills
		if len(d.Genres) > 0 {
			gx := metaX
			for _, g := range d.Genres {
				pw := winui.MeasureTextWidth(g, 12, 600) + 18
				if gx+pw > metaX+metaW {
					break
				}
				gx += drawPillBadge(gx, metaY, g, winui.RGBA(255, 255, 255, 0.08), ColText, 12) + 8
			}
			metaY += 38
		}

		// Runtime / Country chips
		var infoParts []string
		if d.Runtime != "" {
			infoParts = append(infoParts, "⏱ "+d.Runtime)
		}
		if d.Country != "" {
			infoParts = append(infoParts, "🌍 "+d.Country)
		}
		if len(infoParts) > 0 {
			winui.DrawText(strings.Join(infoParts, "    ·    "), winui.Rect{X: metaX, Y: metaY, W: metaW, H: 26}, 13, 500, ColTextMuted, winui.AlignLeading, false, true)
			metaY += 34
		}

		// Quick Play First Stream CTA if available
		if firstURL, firstList, firstIdx := findFirstPlayable(d); firstURL != "" {
			playR := winui.Rect{X: metaX, Y: posterR.Y + posterH - 44, W: 196, H: 42}
			drawGlowButton(playR, "▶  Play Now", 14.5, a.getHover("det:quickplay"), true, ColAccent)
			a.registerHit("det:quickplay", playR, true, func(_, _ float32) {
				a.startPlayback(firstList, firstIdx, d.Title)
			})
		}
	}
	y += bannerH + 24

	// 2. Plot / Synopsis Card
	if d.Plot != "" {
		plotTextW := contentW - 44
		plotTextH := winui.MeasureTextHeight(d.Plot, plotTextW, 14.5, 400, true)
		if plotTextH < 28 {
			plotTextH = 28
		}
		plotCardH := plotTextH + 62
		plotR := winui.Rect{X: padX, Y: y, W: contentW, H: plotCardH}
		if plotR.Y+plotR.H > headerHeight && plotR.Y < h {
			drawGlassPanel(plotR, 14, 0.15, ColCyan)
			winui.FillRoundedRect(winui.Rect{X: padX + 18, Y: y + 18, W: 4, H: 18}, 2, ColCyan)
			winui.DrawText("Plot / خلاصه داستان", winui.Rect{X: padX + 30, Y: y + 14, W: contentW - 50, H: 24}, 15, 700, ColCyan, winui.AlignLeading, false, true)
			winui.DrawText(d.Plot, winui.Rect{X: padX + 22, Y: y + 46, W: plotTextW, H: plotTextH + 8}, 14.5, 400, ColText, winui.AlignLeading, true, true)
		}
		y += plotCardH + 24
	}

	// 3. #downloads Section
	winui.FillRoundedRect(winui.Rect{X: padX, Y: y + 4, W: 4, H: 22}, 2, ColAccent)
	winui.DrawText("Downloads & Streams (#downloads)", winui.Rect{X: padX + 14, Y: y, W: contentW - 20, H: 30}, 19, 700, ColText, winui.AlignLeading, false, false)
	y += 40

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
		drawGlassPanel(emptyR, 12, 0.1, ColBorder)
		winui.DrawText("No playable links found inside #downloads on this page.", emptyR, 14, 500, ColTextMuted, winui.AlignCenter, false, false)
		y += 80
	}

	totalH := (y + a.scrollY) - headerHeight + 36
	if totalH > h-headerHeight {
		a.maxScrollY = totalH - (h - headerHeight)
	} else {
		a.maxScrollY = 0
	}
}

func (a *App) renderMovieGroup(d *model.MediaDetail, gIdx int, grp model.DownloadGroup, padX, y, contentW, viewH float32) float32 {
	accent := ColCyan
	if grp.Kind == "dubbed" {
		accent = ColAccent
	}
	headerH := float32(40)
	rowH := float32(60)
	cardH := headerH + float32(len(grp.Items))*rowH + 14
	grpR := winui.Rect{X: padX, Y: y, W: contentW, H: cardH}

	if grpR.Y+grpR.H > headerHeight && grpR.Y < viewH {
		drawGlassPanel(grpR, 14, 0.1, accent)
		title := grp.Title
		if title == "" {
			title = "Download Options"
		}
		winui.DrawText(title, winui.Rect{X: padX + 20, Y: y + 12, W: contentW - 40, H: 24}, 15, 700, accent, winui.AlignLeading, false, true)
	}

	iy := y + headerH + 4
	for iIdx, item := range grp.Items {
		if iy+rowH > headerHeight && iy < viewH {
			rowR := winui.Rect{X: padX + 16, Y: iy, W: contentW - 32, H: 52}
			rowID := fmt.Sprintf("dlm:%d:%d", gIdx, iIdx)
			rowHov := a.getHover(rowID)
			winui.FillRoundedRect(rowR, 10, lerpColor(winui.RGBA(12, 16, 26, 0.85), winui.RGBA(22, 29, 44, 0.95), rowHov))
			winui.StrokeRoundedRect(rowR, 10, 1.0, lerpColor(ColBorder, accent.WithAlpha(0.55), rowHov))

			qText := item.Quality
			if qText == "" {
				qText = item.Label
			}
			winui.DrawText(qText, winui.Rect{X: rowR.X + 16, Y: rowR.Y + 14, W: rowR.W * 0.45, H: 24}, 14, 600, ColText, winui.AlignLeading, false, false)
			if item.Encoder != "" {
				winui.DrawText("Encoder: "+item.Encoder, winui.Rect{X: rowR.X + rowR.W*0.47, Y: rowR.Y + 15, W: rowR.W * 0.20, H: 22}, 12.5, 400, ColTextMuted, winui.AlignLeading, false, false)
			}

			copyR := winui.Rect{X: rowR.X + rowR.W - 242, Y: rowR.Y + 9, W: 100, H: 34}
			playR := winui.Rect{X: rowR.X + rowR.W - 132, Y: rowR.Y + 9, W: 118, H: 34}

			drawGlowButton(copyR, "Copy Link", 12, a.getHover(rowID+":cp"), false, ColCyan)
			drawGlowButton(playR, "▶  Watch", 13, a.getHover(rowID+":pl"), true, accent)

			itemsSlice := grp.Items
			idxCopy := iIdx
			urlCopy := item.URL
			a.registerHit(rowID, rowR, false, nil)
			a.registerHit(rowID+":cp", copyR, true, func(_, _ float32) {
				winui.SetClipboard(urlCopy)
				a.showToast("Direct stream link copied!")
			})
			a.registerHit(rowID+":pl", playR, true, func(_, _ float32) {
				a.startPlayback(itemsSlice, idxCopy, d.Title)
			})
		}
		iy += rowH
	}
	return y + cardH + 16
}

func (a *App) renderSeasonBlock(d *model.MediaDetail, sIdx int, padX, y, contentW, viewH float32) float32 {
	sb := &d.Seasons[sIdx]
	hdrR := winui.Rect{X: padX, Y: y, W: contentW, H: 52}
	hdrID := fmt.Sprintf("seas:%d", sIdx)
	hov := a.getHover(hdrID)

	if hdrR.Y+hdrR.H > headerHeight && hdrR.Y < viewH {
		drawGlassPanel(hdrR, 12, hov, ColCyan)
		arrow := "▸"
		if sb.Expanded {
			arrow = "▾"
		}
		winui.DrawText(arrow, winui.Rect{X: hdrR.X + 16, Y: hdrR.Y + 13, W: 24, H: 24}, 16, 700, ColAccent, winui.AlignCenter, false, false)
		winui.DrawText(sb.Title, winui.Rect{X: hdrR.X + 44, Y: hdrR.Y + 14, W: contentW - 220, H: 26}, 15.5, 700, ColText, winui.AlignLeading, false, true)
		if sb.Badge != "" {
			bw := winui.MeasureTextWidth(sb.Badge, 11.5, 600) + 18
			drawPillBadge(hdrR.X+contentW-bw-18, hdrR.Y+14, sb.Badge, ColAccent.WithAlpha(0.18), ColAccent, 11.5)
		}
		a.registerHit(hdrID, hdrR, true, func(_, _ float32) {
			sb.Expanded = !sb.Expanded
		})
	}
	y += 58

	if !sb.Expanded {
		return y + 6
	}

	// Modern series: nested groups of episodes
	for gIdx, grp := range sb.Groups {
		accent := ColCyan
		if grp.Kind == "dubbed" {
			accent = ColAccent
		}
		subTitle := grp.Title
		if len(grp.Items) > 0 && grp.Items[0].Quality != "" {
			subTitle += "  —  " + grp.Items[0].Quality
		}
		if y+32 > headerHeight && y < viewH {
			winui.DrawText(subTitle, winui.Rect{X: padX + 12, Y: y + 4, W: contentW - 24, H: 24}, 13.5, 600, accent, winui.AlignLeading, false, true)
		}
		y += 32
		y = a.renderEpisodeGrid(d.Title, fmt.Sprintf("s:%d:g:%d", sIdx, gIdx), grp.Items, padX+8, y, contentW-16, viewH, accent)
		y += 10
	}

	// Legacy series: season folder links -> click to expand directory listing inline
	for fIdx, folder := range sb.FolderLinks {
		fID := fmt.Sprintf("fld:%d:%d", sIdx, fIdx)
		btnR := winui.Rect{X: padX + 12, Y: y, W: contentW - 24, H: 44}

		a.dataMu.Lock()
		eps := a.folderItems[folder.URL]
		fLoading := a.folderLoading[folder.URL]
		fErr := a.folderErr[folder.URL]
		a.dataMu.Unlock()

		if btnR.Y+btnR.H > headerHeight && btnR.Y < viewH {
			if folder.IsFolder {
				lbl := "📁  " + folder.Label
				if fLoading {
					lbl = "Loading episodes..."
				}
				drawGlowButton(btnR, lbl, 13.5, a.getHover(fID), false, ColCyan)
				fURL := folder.URL
				a.registerHit(fID, btnR, true, func(_, _ float32) {
					a.expandFolder(fURL)
				})
			} else {
				drawGlowButton(btnR, "▶  "+folder.Label, 13.5, a.getHover(fID), true, ColAccent)
				items := sb.FolderLinks
				idx := fIdx
				a.registerHit(fID, btnR, true, func(_, _ float32) {
					a.startPlayback(items, idx, d.Title)
				})
			}
		}
		y += 52

		if fErr != "" {
			if y+34 > headerHeight && y < viewH {
				winui.DrawText(fErr, winui.Rect{X: padX + 20, Y: y, W: contentW - 40, H: 28}, 12.5, 500, ColCrimson, winui.AlignLeading, true, false)
			}
			y += 34
		}
		if len(eps) > 0 {
			y = a.renderEpisodeGrid(d.Title, fmt.Sprintf("f:%d:%d", sIdx, fIdx), eps, padX+16, y, contentW-32, viewH, ColAccent)
			y += 10
		}
	}

	return y + 8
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

		if by+btnH > headerHeight && by < viewH {
			epID := fmt.Sprintf("%s:%d", prefix, i)
			r := winui.Rect{X: bx, Y: by, W: btnW, H: btnH}
			drawGlowButton(r, "▶  "+ep.Label, 13, a.getHover(epID), false, accent)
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
