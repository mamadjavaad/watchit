//go:build windows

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

	padX := float32(44)
	if w < 960 {
		padX = 28
	}
	contentW := w - padX*2

	a.dataMu.Lock()
	items := a.searchResults
	loading := a.searchLoading
	errMsg := a.searchErr
	a.dataMu.Unlock()

	winui.PushRectClip(winui.Rect{X: 0, Y: headerHeight, W: w, H: h - headerHeight})
	defer winui.PopRectClip()

	y := headerHeight + 22 - a.scrollY

	title := fmt.Sprintf("Search results for \"%s\"", a.searchQuery)
	winui.DrawText(title, winui.Rect{X: padX, Y: y, W: contentW, H: 32}, 20, 700, ColText, winui.AlignLeading, winui.VAlignCenter, false, true)
	y += 46

	if loading {
		a.drawScaledGlow(w*0.5, h*0.5, 160, 160, a.theme.Preset.Glow, 0.14)
		winui.DrawSpinner(w*0.5, h*0.48, 24, 3.2, a.spinAngle, accent)
		winui.DrawText("Searching catalog...", winui.Rect{X: 0, Y: h*0.5 + 16, W: w, H: 26}, 14, 500, ColTextMuted, winui.AlignCenter, winui.VAlignCenter, false, false)
		a.maxScrollY = 0
		return
	}

	if errMsg != "" {
		winui.DrawText("Search error: "+errMsg, winui.Rect{X: padX, Y: y + 20, W: contentW, H: 40}, 14, 500, ColCrimson, winui.AlignLeading, winui.VAlignCenter, true, false)
		a.maxScrollY = 0
		return
	}

	if len(items) == 0 {
		winui.DrawText("No results found. Try another movie or series title.", winui.Rect{X: padX, Y: y + 20, W: contentW, H: 32}, 15, 500, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)
		a.maxScrollY = 0
		return
	}

	const (
		minCardW = float32(166)
		gapX     = float32(18)
		gapY     = float32(22)
		cardH    = float32(246)
		footerH  = float32(56)
	)
	cols := int((contentW + gapX) / (minCardW + gapX))
	if cols < 2 {
		cols = 2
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
