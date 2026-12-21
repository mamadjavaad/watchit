//go:build windows || darwin

package app

import (
	"fmt"
	"math"
	"time"
	"watchit/internal/settings"
	"watchit/internal/updater"
	"watchit/internal/winui"
)

func formatCacheSizeMB(bytes int64) string {
	mb := float64(bytes) / (1024.0 * 1024.0)
	if mb >= 1024 {
		return fmt.Sprintf("%.2f GB", mb/1024.0)
	}
	if mb < 0.1 && bytes > 0 {
		return "0.1 MB"
	}
	return fmt.Sprintf("%.0f MB", mb)
}

func splitFirstLines(s string, max int) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\r' {
			continue
		}
		if r == '\n' {
			if cur != "" {
				out = append(out, cur)
				if len(out) >= max {
					return out
				}
			}
			cur = ""
			continue
		}
		cur += string(r)
	}
	if cur != "" && len(out) < max {
		out = append(out, cur)
	}
	return out
}

func formatLimitLabel(limitMB int) string {
	if limitMB >= 1024 && limitMB%1024 == 0 {
		return fmt.Sprintf("%d GB", limitMB/1024)
	}
	return fmt.Sprintf("%d MB", limitMB)
}

func (a *App) renderSettings() {
	w := float32(a.width)
	h := float32(a.height)
	accent := a.theme.Preset.Accent
	padX := layoutPadX(w)

	// Subtle ambient cinema glow at top-right
	a.drawScaledGlow(w*0.80, 140-a.scrollY, 360, 260, a.theme.Preset.Glow, 0.12)

	maxW := float32(860)
	contentW := w - padX*2
	if contentW > maxW {
		contentW = maxW
	}
	if contentW < 280 {
		contentW = 280
	}
	contentX := (w - contentW) * 0.5

	y := float32(72) - a.scrollY
	startY := y

	// Page Header (top-left kept clear for floating Back button rendered by renderDetailBackButton)
	titleStr := "تنظیمات"
	subStr := "مدیریت حافظه کش پخش آنلاین، ظاهر برنامه و زیرنویس"
	resetW := float32(166)
	resetH := float32(34)
	compactHdr := contentW < 500
	var resetR winui.Rect
	if compactHdr {
		winui.DrawText(titleStr, winui.Rect{X: contentX, Y: y, W: contentW, H: 36}, 26, 700, ColText, alignRightEdge(titleStr), winui.VAlignCenter, false, true)
		y += 40
		winui.DrawText(subStr, winui.Rect{X: contentX, Y: y, W: contentW, H: 22}, 13, 400, ColTextMuted, alignRightEdge(subStr), winui.VAlignCenter, false, true)
		y += 30
		if contentW < resetW {
			resetW = contentW
		}
		resetR = winui.Rect{X: contentX + contentW - resetW, Y: y, W: resetW, H: resetH}
		y += 44
	} else {
		hdrLeftReserve := resetW + 12
		winui.DrawText(titleStr, winui.Rect{X: contentX + hdrLeftReserve, Y: y, W: contentW - hdrLeftReserve, H: 36}, 26, 700, ColText, alignRightEdge(titleStr), winui.VAlignCenter, false, true)
		winui.DrawText(subStr, winui.Rect{X: contentX + hdrLeftReserve, Y: y + 40, W: contentW - hdrLeftReserve, H: 22}, 13, 400, ColTextMuted, alignRightEdge(subStr), winui.VAlignCenter, false, true)
		resetR = winui.Rect{X: contentX, Y: y + 10, W: resetW, H: resetH}
		y += 78
	}

	rstHov := a.getHover("set:reset")
	rstFill := lerpColor(winui.RGBA(255, 255, 255, 0.045), winui.RGBA(255, 77, 109, 0.14), rstHov)
	rstBorder := lerpColor(ColBorder, ColCrimson.WithAlpha(0.55), rstHov)
	rstFg := lerpColor(ColTextMuted, ColText, rstHov)
	winui.FillRoundedRect(resetR, resetR.H*0.5, rstFill)
	winui.StrokeRoundedRect(resetR, resetR.H*0.5, 1.0, rstBorder)
	rstLabel := "بازگشت به پیش‌فرض"
	rstFontSz := float32(12)
	rstIconSz := float32(13)
	rstGap := float32(6)
	rstTW := winui.MeasureTextWidth(rstLabel, rstFontSz, 600)
	maxRstTW := resetR.W - rstIconSz - rstGap - 18
	if rstTW > maxRstTW {
		rstTW = maxRstTW
	}
	rstTotalW := rstIconSz + rstGap + rstTW
	rstStartX := resetR.X + (resetR.W-rstTotalW)*0.5
	winui.DrawText(rstLabel, winui.Rect{X: rstStartX, Y: resetR.Y, W: rstTW + 4, H: resetR.H}, rstFontSz, 600, rstFg, winui.AlignCenter, winui.VAlignCenter, false, true)
	winui.DrawIcon(winui.IconRefresh, rstStartX+rstTW+rstGap+rstIconSz*0.5, resetR.Y+resetR.H*0.5, rstIconSz, 1.75, rstFg)
	a.registerHit("set:reset", resetR, true, func(_, _ float32) {
		a.applySettings(settings.Default())
		a.showToast("تنظیمات به حالت پیش‌فرض بازگشت")
	})

	cardPad := float32(22)
	if contentW < 460 {
		cardPad = 16
	}
	innerW := contentW - cardPad*2

	// -----------------------------------------------------------------
	// Card 1: حافظه کش پخش آنلاین (Streaming Cache)
	// -----------------------------------------------------------------
	stats := a.cacheStats
	limitMB := a.settings.CacheLimitMB
	if limitMB < settings.MinCacheLimitMB || limitMB > settings.MaxCacheLimitMB {
		limitMB = settings.DefaultCacheLimitMB
	}
	limitBytes := int64(limitMB) * 1024 * 1024
	usedRatio := float32(0)
	if limitBytes > 0 {
		usedRatio = float32(float64(stats.UsedBytes) / float64(limitBytes))
		if usedRatio < 0 {
			usedRatio = 0
		} else if usedRatio > 1 {
			usedRatio = 1
		}
	}

	compactCache := innerW < 520
	cacheCardH := float32(204)
	if compactCache {
		cacheCardH = 250
	}
	cacheCard := winui.Rect{X: contentX, Y: y, W: contentW, H: cacheCardH}
	a.drawGlassPanel(cacheCard, 16, 0.16, a.theme.Preset.Glow)

	cy := y + cardPad
	cx := contentX + cardPad

	cTitle := "حافظه کش پخش آنلاین"
	winui.DrawText(cTitle, winui.Rect{X: cx, Y: cy, W: innerW, H: 26}, 16, 700, ColText, alignRightEdge(cTitle), winui.VAlignCenter, false, true)
	cy += 28
	cDesc := "پخش آنلاین با کش دیسک هوشمند و دانلود چندکاناله برای کاهش بافرینگ"
	winui.DrawText(cDesc, winui.Rect{X: cx, Y: cy, W: innerW, H: 20}, 12, 400, ColTextMuted, alignRightEdge(cDesc), winui.VAlignCenter, false, true)
	cy += 30

	// Usage info row
	usageStr := fmt.Sprintf("%s از %s", formatCacheSizeMB(stats.UsedBytes), formatLimitLabel(limitMB))
	entryStr := fmt.Sprintf("%d ویدیو در کش", stats.EntryCount)
	winui.DrawText(usageStr, winui.Rect{X: cx + innerW*0.45, Y: cy, W: innerW * 0.55, H: 20}, 12.5, 600, ColText, winui.AlignTrailing, winui.VAlignCenter, false, false)
	winui.DrawText(entryStr, winui.Rect{X: cx, Y: cy, W: innerW * 0.45, H: 20}, 12, 500, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, true)
	cy += 26

	// Usage progress bar
	barR := winui.Rect{X: cx, Y: cy, W: innerW, H: 8}
	winui.FillRoundedRect(barR, 4, winui.RGBA(255, 255, 255, 0.12))
	if usedRatio > 0.004 {
		fillW := innerW * usedRatio
		if fillW < 8 {
			fillW = 8
		}
		winui.FillRoundedRect(winui.Rect{X: cx, Y: cy, W: fillW, H: 8}, 4, accent)
	}
	cy += 22

	// Single unified editable cache limit control: [ -100 | <input> MB | +100 ] + Clear button
	clearW := float32(148)
	ctrlH := float32(42)
	ctrlW := innerW - clearW - 14
	if compactCache {
		ctrlW = innerW
	} else if ctrlW > 300 {
		ctrlW = 300
	}
	ctrlR := winui.Rect{X: cx, Y: cy, W: ctrlW, H: ctrlH}
	borderCol := ColBorderHi
	borderW := float32(1.0)
	if a.cacheInputFocused {
		borderCol = accent.WithAlpha(0.92)
		borderW = 1.6
	}
	winui.FillRoundedRect(ctrlR, 14, winui.RGBA(255, 255, 255, 0.05))
	winui.StrokeRoundedRect(ctrlR, 14, borderW, borderCol)

	btnSegW := float32(66)
	minusR := winui.Rect{X: ctrlR.X, Y: ctrlR.Y, W: btnSegW, H: ctrlH}
	plusR := winui.Rect{X: ctrlR.X + ctrlW - btnSegW, Y: ctrlR.Y, W: btnSegW, H: ctrlH}
	inputR := winui.Rect{X: minusR.X + btnSegW, Y: ctrlR.Y, W: ctrlW - btnSegW*2, H: ctrlH}
	a.cacheInputRect = inputR

	// Hover highlights for -100 / +100 segments inside the unified bar
	decHov := a.getHover("set:cache:dec")
	if decHov > 0.02 {
		winui.FillRoundedRect(winui.Rect{X: minusR.X + 2, Y: minusR.Y + 2, W: btnSegW - 2, H: ctrlH - 4}, 12, winui.RGBA(255, 255, 255, 0.09*decHov))
	}
	incHov := a.getHover("set:cache:inc")
	if incHov > 0.02 {
		winui.FillRoundedRect(winui.Rect{X: plusR.X, Y: plusR.Y + 2, W: btnSegW - 2, H: ctrlH - 4}, 12, winui.RGBA(255, 255, 255, 0.09*incHov))
	}

	// Hairline dividers separating segments
	winui.FillRect(winui.Rect{X: minusR.X + btnSegW, Y: ctrlR.Y + 9, W: 1, H: ctrlH - 18}, ColBorder)
	winui.FillRect(winui.Rect{X: plusR.X - 1, Y: ctrlR.Y + 9, W: 1, H: ctrlH - 18}, ColBorder)

	winui.DrawText("−100", minusR, 12.5, 600, lerpColor(ColTextMuted, ColText, decHov), winui.AlignCenter, winui.VAlignCenter, false, false)
	winui.DrawText("+100", plusR, 12.5, 600, lerpColor(ColTextMuted, ColText, incHov), winui.AlignCenter, winui.VAlignCenter, false, false)

	// Center editable numeric text + "MB" suffix + blinking caret
	dispNum := a.cacheInputText
	if dispNum == "" && !a.cacheInputFocused {
		dispNum = fmt.Sprintf("%d", limitMB)
	}
	numW := winui.MeasureTextWidth(dispNum, 14, 700)
	unitStr := "MB"
	unitW := winui.MeasureTextWidth(unitStr, 11.5, 500)
	totalTW := numW + 5 + unitW
	startTX := inputR.X + (inputR.W-totalTW)*0.5
	winui.DrawText(dispNum, winui.Rect{X: startTX, Y: inputR.Y, W: numW + 4, H: ctrlH}, 14, 700, ColText, winui.AlignLeading, winui.VAlignCenter, false, false)
	winui.DrawText(unitStr, winui.Rect{X: startTX + numW + 5, Y: inputR.Y + 1, W: unitW + 4, H: ctrlH}, 11.5, 500, ColTextDim, winui.AlignLeading, winui.VAlignCenter, false, false)
	if a.cacheInputFocused && (time.Now().UnixMilli()/500)%2 == 0 {
		winui.FillRect(winui.Rect{X: startTX + numW + 1, Y: inputR.Y + 11, W: 1.5, H: ctrlH - 22}, accent)
	}

	a.registerHit("set:cache:input", inputR, true, func(_, _ float32) {
		a.cacheInputFocused = true
		winui.SetAnimTimer(true)
	})
	a.registerHit("set:cache:dec", minusR, true, func(_, _ float32) {
		a.commitCacheInput()
		a.cacheInputFocused = false
		next := a.settings
		v := next.CacheLimitMB - 100
		if v < settings.MinCacheLimitMB {
			v = settings.MinCacheLimitMB
		}
		next.CacheLimitMB = v
		a.applySettings(next)
	})
	a.registerHit("set:cache:inc", plusR, true, func(_, _ float32) {
		a.commitCacheInput()
		a.cacheInputFocused = false
		next := a.settings
		v := next.CacheLimitMB + 100
		if v > settings.MaxCacheLimitMB {
			v = settings.MaxCacheLimitMB
		}
		next.CacheLimitMB = v
		a.applySettings(next)
	})

	var clearR winui.Rect
	if compactCache {
		cy += ctrlH + 10
		clearR = winui.Rect{X: cx, Y: cy, W: innerW, H: ctrlH}
	} else {
		clearR = winui.Rect{X: cx + innerW - clearW, Y: cy, W: clearW, H: ctrlH}
	}
	a.drawPillButton(clearR, "پاک کردن کش", winui.IconClose, 12.5, a.getHover("set:cache:clear"), false, ColCrimson)
	a.registerHit("set:cache:clear", clearR, true, func(_, _ float32) {
		_ = a.player.ClearCache()
		a.refreshCacheStats()
		a.showToast("حافظه کش پاک شد")
	})
	cy += ctrlH + 12

	// Cache directory path note
	dirLabel := "مسیر کش: " + stats.CacheDir
	winui.DrawText(dirLabel, winui.Rect{X: cx, Y: cy, W: innerW, H: 18}, 11, 400, ColTextDim, alignRightEdge(dirLabel), winui.VAlignCenter, false, true)

	y += cacheCardH + 20

	// -----------------------------------------------------------------
	// Card 1.5: به‌روزرسانی برنامه (GitHub Releases Auto-Updater)
	// -----------------------------------------------------------------
	a.dataMu.Lock()
	updRes := a.updateResult
	updChecking := a.updateChecking
	updErr := a.updateErr
	a.dataMu.Unlock()

	hasUpdate := updRes != nil && updRes.UpdateAvailable
	noteLine := ""
	if hasUpdate {
		noteLine = updRes.Title
		if updRes.Notes != "" {
			for _, ln := range splitFirstLines(updRes.Notes, 1) {
				if ln != "" {
					noteLine = ln
				}
			}
		}
	}

	updCompact := innerW < 460
	statusBoxH := float32(46)
	if hasUpdate && noteLine != "" {
		statusBoxH = 72
	}
	actionRowH := float32(38)
	if updCompact {
		actionRowH = 84
	}
	updCardH := cardPad*2 + 30 + 14 + statusBoxH + 16 + actionRowH
	updCard := winui.Rect{X: contentX, Y: y, W: contentW, H: updCardH}
	updGlow := a.theme.Preset.Glow
	if hasUpdate {
		updGlow = accent
	}
	a.drawGlassPanel(updCard, 16, 0.16, updGlow)

	uy := y + cardPad
	ux := contentX + cardPad

	// Header row: Title (right) + sleek Version Badge Pill (left)
	uTitle := "به‌روزرسانی برنامه"
	winui.DrawText(uTitle, winui.Rect{X: ux + 120, Y: uy, W: innerW - 120, H: 30}, 16, 700, ColText, alignRightEdge(uTitle), winui.VAlignCenter, false, true)
	verText := updater.CurrentVersion
	verW := winui.MeasureTextWidth(verText, 11.5, 600) + 22
	if verW < 84 {
		verW = 84
	}
	verR := winui.Rect{X: ux, Y: uy + 2, W: verW, H: 26}
	winui.FillRoundedRect(verR, 13, accent.WithAlpha(0.16))
	winui.StrokeRoundedRect(verR, 13, 1.0, accent.WithAlpha(0.42))
	winui.DrawText(verText, verR, 11.5, 600, a.theme.Preset.Hover, winui.AlignCenter, winui.VAlignCenter, false, false)
	uy += 44

	// Inset Status Box (status dot + single crisp Persian message + optional release note)
	statusStr := "برای بررسی آخرین نسخه روی دکمه زیر کلیک کنید"
	dotCol := ColTextDim
	statusBorder := ColBorder
	statusTextCol := ColTextMuted
	switch {
	case updChecking:
		statusStr = "در حال بررسی نسخه‌های جدید در گیت‌هاب..."
		dotCol = accent
		statusBorder = accent.WithAlpha(0.35)
		statusTextCol = ColText
	case updErr != "":
		statusStr = "خطا در بررسی: " + updErr
		dotCol = ColCrimson
		statusBorder = ColCrimson.WithAlpha(0.40)
		statusTextCol = ColCrimson
	case hasUpdate:
		statusStr = fmt.Sprintf("نسخه جدید %s آماده دانلود است", updRes.LatestVersion)
		dotCol = accent
		statusBorder = accent.WithAlpha(0.55)
		statusTextCol = ColText
	case updRes != nil:
		statusStr = fmt.Sprintf("برنامه به‌روز است (آخرین نسخه: %s)", updRes.LatestVersion)
		dotCol = winui.RGBA(74, 222, 128, 1.0)
		statusBorder = winui.RGBA(74, 222, 128, 0.30)
		statusTextCol = winui.RGBA(187, 247, 208, 0.96)
	}

	sBoxR := winui.Rect{X: ux, Y: uy, W: innerW, H: statusBoxH}
	winui.FillRoundedRect(sBoxR, 12, winui.RGBA(255, 255, 255, 0.04))
	winui.StrokeRoundedRect(sBoxR, 12, 1.0, statusBorder)

	dotX := ux + innerW - 18
	dotY := uy + 23
	a.drawScaledGlow(dotX, dotY, 12, 12, dotCol, 0.45)
	winui.FillCircle(dotX, dotY, 4.5, dotCol)
	winui.DrawText(statusStr, winui.Rect{X: ux + 14, Y: uy + 8, W: innerW - 44, H: 30}, 12.5, 600, statusTextCol, alignRightEdge(statusStr), winui.VAlignCenter, false, true)
	if hasUpdate && noteLine != "" {
		winui.DrawText(noteLine, winui.Rect{X: ux + 14, Y: uy + 38, W: innerW - 28, H: 22}, 11.5, 400, ColTextMuted, alignRightEdge(noteLine), winui.VAlignCenter, false, true)
	}
	uy += statusBoxH + 16

	// Balanced Action Button Row
	checkLbl := "بررسی به‌روزرسانی"
	if updChecking {
		checkLbl = "در حال بررسی..."
	}
	relURL := "https://github.com/mamadjavaad/watchit/releases"
	if updRes != nil && updRes.ReleaseURL != "" {
		relURL = updRes.ReleaseURL
	}
	targetDL := relURL
	if updRes != nil && updRes.DownloadURL != "" {
		targetDL = updRes.DownloadURL
	}

	if updCompact {
		checkR := winui.Rect{X: ux, Y: uy, W: innerW, H: 38}
		a.drawPillButton(checkR, checkLbl, winui.IconRefresh, 12.5, a.getHover("set:upd:check"), !hasUpdate, accent)
		a.registerHit("set:upd:check", checkR, true, func(_, _ float32) {
			a.checkUpdates(true)
		})
		if hasUpdate {
			dlBtnR := winui.Rect{X: ux, Y: uy + 46, W: innerW, H: 38}
			a.drawPillButton(dlBtnR, "دانلود نسخه جدید", -1, 12.5, a.getHover("set:upd:dl"), true, accent)
			a.registerHit("set:upd:dl", dlBtnR, true, func(_, _ float32) {
				_ = openBrowserURL(targetDL)
			})
		} else {
			ghBtnR := winui.Rect{X: ux, Y: uy + 46, W: innerW, H: 38}
			a.drawPillButton(ghBtnR, "صفحه انتشارها", -1, 12.5, a.getHover("set:upd:gh"), false, accent)
			a.registerHit("set:upd:gh", ghBtnR, true, func(_, _ float32) {
				_ = openBrowserURL(relURL)
			})
		}
	} else {
		checkW := float32(166)
		checkR := winui.Rect{X: ux + innerW - checkW, Y: uy, W: checkW, H: 38}
		a.drawPillButton(checkR, checkLbl, winui.IconRefresh, 12.5, a.getHover("set:upd:check"), !hasUpdate, accent)
		a.registerHit("set:upd:check", checkR, true, func(_, _ float32) {
			a.checkUpdates(true)
		})

		if hasUpdate {
			dlW := float32(150)
			dlBtnR := winui.Rect{X: ux, Y: uy, W: dlW, H: 38}
			a.drawPillButton(dlBtnR, "دانلود نسخه جدید", -1, 12.5, a.getHover("set:upd:dl"), true, accent)
			a.registerHit("set:upd:dl", dlBtnR, true, func(_, _ float32) {
				_ = openBrowserURL(targetDL)
			})
			ghW := float32(110)
			ghBtnR := winui.Rect{X: dlBtnR.X + dlW + 8, Y: uy, W: ghW, H: 38}
			if ghBtnR.X+ghW < checkR.X-8 {
				a.drawPillButton(ghBtnR, "گیت‌هاب", -1, 12.5, a.getHover("set:upd:gh"), false, accent)
				a.registerHit("set:upd:gh", ghBtnR, true, func(_, _ float32) {
					_ = openBrowserURL(relURL)
				})
			}
		} else {
			ghW := float32(142)
			ghBtnR := winui.Rect{X: ux, Y: uy, W: ghW, H: 38}
			a.drawPillButton(ghBtnR, "صفحه انتشارها", -1, 12.5, a.getHover("set:upd:gh"), false, accent)
			a.registerHit("set:upd:gh", ghBtnR, true, func(_, _ float32) {
				_ = openBrowserURL(relURL)
			})
		}
	}

	y += updCardH + 20

	// -----------------------------------------------------------------
	// Card 2: ظاهر و تم برنامه (Appearance & Theme)
	// -----------------------------------------------------------------
	cols := 4
	if innerW < 640 {
		cols = 2
	}
	rows := (len(AccentPresets) + cols - 1) / cols
	swGap := float32(10)
	swW := (innerW - swGap*float32(cols-1)) / float32(cols)
	swH := float32(50)

	themeCardH := cardPad*2 + 28 + 24 + float32(rows)*(swH+swGap) + 18 + 26 + 38 + 20 + 114
	themeCard := winui.Rect{X: contentX, Y: y, W: contentW, H: themeCardH}
	a.drawGlassPanel(themeCard, 16, 0.14, a.theme.Preset.Glow)

	ty := y + cardPad
	tx := contentX + cardPad
	tTitle := "ظاهر و تم برنامه"
	winui.DrawText(tTitle, winui.Rect{X: tx, Y: ty, W: innerW, H: 26}, 16, 700, ColText, alignRightEdge(tTitle), winui.VAlignCenter, false, true)
	ty += 34

	accLbl := "تم رنگی"
	winui.DrawText(accLbl, winui.Rect{X: tx, Y: ty, W: innerW, H: 18}, 12, 600, ColTextMuted, alignRightEdge(accLbl), winui.VAlignCenter, false, true)
	ty += 24

	for i, preset := range AccentPresets {
		col := i % cols
		row := i / cols
		sx := tx + float32(col)*(swW+swGap)
		sy := ty + float32(row)*(swH+swGap)
		sr := winui.Rect{X: sx, Y: sy, W: swW, H: swH}

		id := "set:acc:" + preset.ID
		hov := a.getHover(id)
		selected := a.settings.AccentID == preset.ID

		if selected {
			a.drawScaledGlow(sx+swW*0.5, sy+swH*0.5, swW*0.65, swH*0.85, preset.Glow, 0.20)
		}
		if selected && preset.UseGradient {
			winui.FillAngleGradRect(sr, 12, preset.GradAngle, preset.GradStopEnd, preset.GradStart, preset.GradEnd)
		} else {
			bg := lerpColor(winui.RGBA(26, 26, 30, 0.94), winui.RGBA(38, 38, 44, 0.98), hov)
			if selected {
				bg = lerpColor(bg, preset.Accent.WithAlpha(0.18), 0.7)
			}
			winui.FillRoundedRect(sr, 12, bg)
		}

		border := lerpColor(ColBorder, preset.Accent.WithAlpha(0.65), hov)
		strokeW := float32(1.0)
		if selected {
			border = preset.Accent
			strokeW = 1.6
		}
		winui.StrokeRoundedRect(sr, 12, strokeW, border)

		dotX := sx + 22
		dotY := sy + swH*0.5
		if preset.UseGradient {
			dotR := winui.Rect{X: dotX - 11, Y: dotY - 11, W: 22, H: 22}
			winui.FillAngleGradRect(dotR, 11, preset.GradAngle, preset.GradStopEnd, preset.GradStart, preset.GradEnd)
			winui.StrokeRoundedRect(dotR, 11, 1.0, ColBorderHi)
		} else {
			winui.FillCircle(dotX, dotY, 11, preset.Accent)
		}
		if selected {
			winui.DrawIcon(winui.IconCheck, dotX, dotY, 12, 2.0, preset.OnAccent)
		}

		winui.DrawText(preset.Name, winui.Rect{X: sx + 40, Y: sy, W: swW - 48, H: swH},
			12.5, 600, ColText, winui.AlignLeading, winui.VAlignCenter, false, false)

		pCopy := preset
		a.registerHit(id, sr, true, func(_, _ float32) {
			next := a.settings
			next.AccentID = pCopy.ID
			a.applySettings(next)
		})
	}
	ty += float32(rows)*(swH+swGap) + 14

	// Glow Intensity
	glLbl := "شدت نورپردازی"
	winui.DrawText(glLbl, winui.Rect{X: tx, Y: ty, W: innerW, H: 18}, 12, 600, ColTextMuted, alignRightEdge(glLbl), winui.VAlignCenter, false, true)
	ty += 24

	glowLevels := []struct {
		id    string
		label string
	}{
		{"off", "خاموش"},
		{"subtle", "ملایم"},
		{"cinema", "سینمایی"},
		{"vivid", "زیاد"},
	}
	segGap := float32(8)
	segW := (innerW - segGap*3) / 4.0
	segH := float32(36)
	for i, gl := range glowLevels {
		gx := tx + float32(i)*(segW+segGap)
		gr := winui.Rect{X: gx, Y: ty, W: segW, H: segH}
		active := a.settings.GlowLevel == gl.id
		a.drawPillButton(gr, gl.label, -1, 12.5, a.getHover("set:gl:"+gl.id), active, accent)
		glID := gl.id
		a.registerHit("set:gl:"+gl.id, gr, true, func(_, _ float32) {
			next := a.settings
			next.GlowLevel = glID
			a.applySettings(next)
		})
	}
	ty += segH + 18

	// Live Theme Preview Card
	prevR := winui.Rect{X: tx, Y: ty, W: innerW, H: 110}
	a.drawGradientCard(prevR, 14, 0.42, a.theme.Preset.Glow)
	prevName := "تم " + a.theme.Preset.Name
	winui.DrawText(prevName, winui.Rect{X: tx + 18, Y: ty + 14, W: innerW - 36, H: 24}, 15, 700, ColText, alignRightEdge(prevName), winui.VAlignCenter, false, true)
	prevNote := "تنظیمات به صورت خودکار ذخیره می‌شوند"
	winui.DrawText(prevNote, winui.Rect{X: tx + 18, Y: ty + 38, W: innerW - 36, H: 20}, 11.5, 400, ColTextMuted, alignRightEdge(prevNote), winui.VAlignCenter, false, true)
	sampleBtn := winui.Rect{X: tx + innerW - 18 - 136, Y: ty + 62, W: 136, H: 36}
	a.drawPillButton(sampleBtn, "تماشا کنید", winui.IconPlay, 12.5, 0.35, true, accent)
	drawBadge(tx+18, ty+68, "4K HDR", accent.WithAlpha(0.20), ColText, 11)

	y += themeCardH + 20

	// -----------------------------------------------------------------
	// Card 3: تنظیمات پیش‌فرض زیرنویس (Default Subtitle Preferences)
	// -----------------------------------------------------------------
	subCardH := float32(204)
	subCard := winui.Rect{X: contentX, Y: y, W: contentW, H: subCardH}
	a.drawGlassPanel(subCard, 16, 0.10, a.theme.Preset.Glow)

	sy := y + cardPad
	sx := contentX + cardPad
	sTitle := "تنظیمات پیش‌فرض زیرنویس"
	winui.DrawText(sTitle, winui.Rect{X: sx, Y: sy, W: innerW, H: 26}, 16, 700, ColText, alignRightEdge(sTitle), winui.VAlignCenter, false, true)
	sy += 34

	// Size stepper + Color swatches row
	subSz := a.settings.SubSize
	if subSz < 0.70 || subSz > 1.75 {
		subSz = settings.DefaultSubSize
	}
	smR := winui.Rect{X: sx, Y: sy, W: 44, H: 34}
	svR := winui.Rect{X: sx + 50, Y: sy, W: 64, H: 34}
	spR := winui.Rect{X: sx + 120, Y: sy, W: 44, H: 34}
	a.drawPillButton(smR, "−", -1, 16, a.getHover("set:sub:dec"), false, accent)
	winui.FillRoundedRect(svR, 17, winui.RGBA(255, 255, 255, 0.06))
	winui.StrokeRoundedRect(svR, 17, 1.0, ColBorder)
	winui.DrawText(fmt.Sprintf("%d%%", int(math.Round(float64(subSz*100)))), svR, 12.5, 600, ColText, winui.AlignCenter, winui.VAlignCenter, false, false)
	a.drawPillButton(spR, "+", -1, 16, a.getHover("set:sub:inc"), false, accent)

	a.registerHit("set:sub:dec", smR, true, func(_, _ float32) {
		next := a.settings
		v := float32(math.Round(float64((next.SubSize-0.1)*10)) / 10)
		if v < 0.70 {
			v = 0.70
		}
		next.SubSize = v
		a.applySettings(next)
	})
	a.registerHit("set:sub:inc", spR, true, func(_, _ float32) {
		next := a.settings
		v := float32(math.Round(float64((next.SubSize+0.1)*10)) / 10)
		if v > 1.70 {
			v = 1.70
		}
		next.SubSize = v
		a.applySettings(next)
	})

	// Color swatches aligned on the right side
	swRad := float32(13)
	swatchStep := float32(36)
	swStartX := sx + innerW - swRad - 4
	if innerW < 420 {
		sy += 44
		swStartX = sx + innerW - swRad - 4
	}
	for i, opt := range subtitleColorOptions {
		dotX := swStartX - float32(i)*swatchStep
		dotY := sy + 17
		hitR := winui.Rect{X: dotX - 16, Y: dotY - 16, W: 32, H: 32}
		selected := a.settings.SubColor == opt.id
		if selected {
			winui.FillCircle(dotX, dotY, swRad+4, accent.WithAlpha(0.32))
			winui.StrokeRoundedRect(winui.Rect{X: dotX - swRad - 3, Y: dotY - swRad - 3, W: (swRad + 3) * 2, H: (swRad + 3) * 2}, swRad+3, 1.8, accent)
		}
		winui.FillCircle(dotX, dotY, swRad, opt.color)
		if selected {
			winui.DrawIcon(winui.IconCheck, dotX, dotY, 12, 2.2, winui.RGBA(0, 0, 0, 0.85))
		}
		cid := opt.id
		a.registerHit("set:sub:col:"+cid, hitR, true, func(_, _ float32) {
			next := a.settings
			next.SubColor = cid
			a.applySettings(next)
		})
	}
	sy += 50

	// Live mini subtitle preview pill
	prevSubText := "نمونه زیرنویس فارسی — WatchIt Cinema"
	prevFontSz := float32(16) * subSz
	if prevFontSz > 26 {
		prevFontSz = 26
	}
	prevBoxR := winui.Rect{X: sx, Y: sy, W: innerW, H: 52}
	winui.FillRoundedRect(prevBoxR, 12, winui.RGBA(0, 0, 0, 0.65))
	winui.StrokeRoundedRect(prevBoxR, 12, 1.0, ColBorder)
	winui.DrawText(prevSubText, prevBoxR, prevFontSz, 600, subtitleColorFromID(a.settings.SubColor), winui.AlignCenter, winui.VAlignCenter, false, true)

	y += subCardH + 26

	// Orbiting Gradient-Glow Obsidian Creator Signature Pill
	white := winui.RGBA(255, 255, 255, 1.0)
	gradA := a.theme.Preset.Hover
	gradB := lerpColor(a.theme.Preset.Secondary, white, 0.15)
	if a.theme.Preset.UseGradient {
		gradA = winui.RGBA(76, 152, 255, 1.0)
		gradB = winui.RGBA(236, 72, 134, 1.0)
	}

	lineW := contentW * 0.72
	if lineW > 440 {
		lineW = 440
	}
	y += 8
	lineR := winui.Rect{X: contentX + (contentW-lineW)*0.5, Y: y, W: lineW, H: 1}
	winui.FillGrad4Rect(lineR, 0, false, 0.35, 0.65,
		gradA.WithAlpha(0),
		gradA.WithAlpha(0.26),
		gradB.WithAlpha(0.26),
		gradB.WithAlpha(0),
	)
	y += 28

	credW := float32(316)
	if contentW < credW {
		credW = contentW
	}
	credH := float32(54)
	credRad := credH * 0.5
	credR := winui.Rect{X: contentX + (contentW-credW)*0.5, Y: y, W: credW, H: credH}
	credHov := a.getHover("set:credit")
	drawR := winui.Rect{X: credR.X, Y: credR.Y - 1.5*credHov, W: credW, H: credH}

	angleDeg := a.creditPhase * (180.0 / math.Pi)
	cosP := float32(math.Cos(float64(a.creditPhase)))
	sinP := float32(math.Sin(float64(a.creditPhase)))
	breath := float32(0.88 + 0.12*math.Sin(float64(a.creditPhase*2.0)))
	glowScale := float32(0.55) + 0.45*a.theme.GlowScale
	if glowScale > 1.20 {
		glowScale = 1.20
	}
	boost := (1.0 + 0.45*credHov) * breath * glowScale
	clampA := func(v, maxV float32) float32 {
		if v < 0 {
			return 0
		}
		if v > maxV {
			return maxV
		}
		return v
	}

	cxPill := drawR.X + credW*0.5
	cyPill := drawR.Y + credH*0.5
	// 1. Two soft orbiting dual-tone ambient halos
	winui.DrawRadialGlow(cxPill+cosP*credW*0.33, cyPill+sinP*credH*0.38, credW*0.36, credH*0.92, gradA, clampA(0.12*boost, 0.36))
	winui.DrawRadialGlow(cxPill-cosP*credW*0.33, cyPill-sinP*credH*0.38, credW*0.36, credH*0.92, gradB, clampA(0.11*boost, 0.34))

	// 2. Three contour-hugging expanded capsule gradient bloom rings
	blooms := []struct {
		expand float32
		alpha  float32
		maxA   float32
	}{
		{7.0, 0.065, 0.25},
		{3.5, 0.13, 0.38},
		{1.5, 0.22, 0.50},
	}
	for _, b := range blooms {
		al := clampA(b.alpha*boost, b.maxA)
		br := winui.Rect{
			X: drawR.X - b.expand,
			Y: drawR.Y - b.expand,
			W: drawR.W + b.expand*2,
			H: drawR.H + b.expand*2,
		}
		winui.FillAngleGradRect(br, credRad+b.expand, angleDeg, 1.0, gradA.WithAlpha(al), gradB.WithAlpha(al))
	}

	// 3. Crisp 1.6px orbiting gradient neon rim
	rimA := lerpColor(gradA, white, 0.22+0.22*credHov).WithAlpha(0.88 + 0.12*credHov)
	rimB := lerpColor(gradB, white, 0.16+0.20*credHov).WithAlpha(0.88 + 0.12*credHov)
	winui.FillAngleGradRect(drawR, credRad, angleDeg, 1.0, rimA, rimB)

	// 4. Dark obsidian inner capsule inset by 1.6px
	innerR := winui.Rect{X: drawR.X + 1.6, Y: drawR.Y + 1.6, W: drawR.W - 3.2, H: drawR.H - 3.2}
	innerRad := credRad - 1.6
	innerFill := lerpColor(winui.RGBA(12, 12, 19, 1.0), winui.RGBA(17, 17, 27, 1.0), credHov)
	winui.FillRoundedRect(innerR, innerRad, innerFill)
	winui.FillAngleGradRect(innerR, innerRad, angleDeg, 1.0, gradA.WithAlpha(0.06+0.05*credHov), gradB.WithAlpha(0.05+0.04*credHov))
	winui.StrokeRoundedRect(innerR, innerRad, 0.9, winui.RGBA(255, 255, 255, 0.08+0.06*credHov))

	// 5. Centered crisp typography
	winui.DrawText("Made by mamadjavaad", winui.Rect{X: innerR.X + 14, Y: drawR.Y + 8, W: innerR.W - 28, H: 20}, 13.5, 700, ColText, winui.AlignCenter, winui.VAlignCenter, false, false)
	winui.DrawText("github.com/mamadjavaad", winui.Rect{X: innerR.X + 14, Y: drawR.Y + 29, W: innerR.W - 28, H: 16}, 11, 600, lerpColor(ColTextMuted, gradA, 0.38+0.48*credHov), winui.AlignCenter, winui.VAlignCenter, false, false)
	a.registerHit("set:credit", credR, true, func(_, _ float32) {
		_ = openBrowserURL("https://github.com/mamadjavaad")
	})
	y += credH + 44

	totalH := y - startY + 96
	maxScroll := totalH - h
	if maxScroll < 0 {
		maxScroll = 0
	}
	a.maxScrollY = maxScroll
}
