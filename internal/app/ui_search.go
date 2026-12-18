//go:build windows || darwin

package app

import (
	"fmt"
	"watchit/internal/model"
	"watchit/internal/winui"
)

func (a *App) renderSearch() {
	w := float32(a.width)
	h := float32(a.height)
	accent := a.theme.Preset.Accent

	padX := layoutPadX(w)
	contentW := w - padX*2

	a.dataMu.Lock()
	items := a.searchResults
	loading := a.searchLoading
	errMsg := a.searchErr
	a.dataMu.Unlock()

	winui.PushRectClip(winui.Rect{X: 0, Y: headerHeight, W: w, H: h - headerHeight})
	defer winui.PopRectClip()

	y := headerHeight + 22 - a.scrollY

	title := fmt.Sprintf("نتایج جستجو برای «%s»", a.searchQuery)
	winui.DrawText(title, winui.Rect{X: padX, Y: y, W: contentW, H: 32}, 20, 700, ColText, alignRightEdge(title), winui.VAlignCenter, false, true)
	y += 46

	if loading {
		a.drawScaledGlow(w*0.5, h*0.5, 160, 160, a.theme.Preset.Glow, 0.14)
		winui.DrawSpinner(w*0.5, h*0.48, 24, 3.2, a.spinAngle, accent)
		winui.DrawText("در حال جستجو...", winui.Rect{X: 0, Y: h*0.5 + 16, W: w, H: 26}, 14, 500, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, true)
		a.maxScrollY = 0
		return
	}

	if errMsg != "" {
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
		winui.DrawText("خطا در جستجو", winui.Rect{X: card.X + 24, Y: card.Y + 24, W: card.W - 48, H: 28}, 16, 700, ColText, winui.AlignCenter, winui.VAlignCenter, false, true)
		winui.DrawText(errMsg, winui.Rect{X: card.X + 24, Y: card.Y + 56, W: card.W - 48, H: 46}, 12.5, 400, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, true, true)
		retryR := winui.Rect{X: card.X + card.W*0.5 - 74, Y: card.Y + 116, W: 148, H: 38}
		a.drawPillButton(retryR, "تلاش مجدد", winui.IconRefresh, 13.5, a.getHover("srch:retry"), true, accent)
		a.registerHit("srch:retry", retryR, true, func(_, _ float32) {
			a.scraper.ClearCache()
			a.triggerSearch(true)
		})
		a.maxScrollY = 0
		return
	}

	if len(items) == 0 {
		emptyMsg := "نتیجه‌ای یافت نشد. عنوان دیگری را امتحان کنید."
		winui.DrawText(emptyMsg, winui.Rect{X: padX, Y: y + 20, W: contentW, H: 32}, 15, 500, ColTextMuted, alignRightEdge(emptyMsg), winui.VAlignCenter, false, true)
		a.maxScrollY = 0
		return
	}

	minCardW, cardH, gapX, _ := cardMetrics(w)
	const (
		gapY    = float32(28)
		footerH = float32(68)
	)
	cols := int((contentW + gapX) / (minCardW + gapX))
	if contentW >= 280 && cols < 2 {
		cols = 2
	} else if cols < 1 {
		cols = 1
	}
	cardW := (contentW - float32(cols-1)*gapX) / float32(cols)

	for i, it := range items {
		col := i % cols
		row := i / cols
		cx := padX + float32(col)*(cardW+gapX)
		cy := y + float32(row)*(cardH+footerH+gapY)

		if cy+cardH+footerH > headerHeight && cy < h {
			sub := it.MetaData
			if it.TitleFA != "" && it.TitleFA != it.Title {
				sub = it.TitleFA
			}
			card := model.MediaCard{
				Title:     it.Title,
				Subtitle:  sub,
				URL:       it.URL,
				PosterURL: it.PosterURL,
				Rating:    it.Rating,
				Year:      it.Year,
				Type:      it.Type,
				IsDubbed:  it.IsDubbed,
				IsHardsub: it.IsHardsub,
			}
			a.renderMediaCard(fmt.Sprintf("srch:%d", i), card, cx, cy, cardW, cardH)
		}
	}

	rows := (len(items) + cols - 1) / cols
	totalH := (y + a.scrollY) + float32(rows)*(cardH+footerH+gapY) - headerHeight + 24
	if totalH > h-headerHeight {
		a.maxScrollY = totalH - (h - headerHeight)
	} else {
		a.maxScrollY = 0
	}
}
