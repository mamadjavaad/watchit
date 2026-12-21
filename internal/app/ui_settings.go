//go:build windows || darwin

package app

import (
	"fmt"
	"math"
	"watchit/internal/settings"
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
	winui.DrawText(titleStr, winui.Rect{X: contentX, Y: y, W: contentW, H: 36}, 26, 700, ColText, alignRightEdge(titleStr), winui.VAlignCenter, false, true)
	y += 40
	subStr := "مدیریت حافظه کش پخش آنلاین، ظاهر برنامه و زیرنویس"
	winui.DrawText(subStr, winui.Rect{X: contentX, Y: y, W: contentW, H: 22}, 13, 400, ColTextMuted, alignRightEdge(subStr), winui.VAlignCenter, false, true)
	y += 38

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

	presets := []struct {
		mb    int
		label string
	}{
		{250, "250 MB"},
		{500, "500 MB"},
		{1024, "1 GB"},
		{2048, "2 GB"},
		{4096, "4 GB"},
	}

	compactCache := innerW < 520
	cacheCardH := float32(246)
	if compactCache {
		cacheCardH = 294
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
	cy += 20

	// Presets row
	pGap := float32(8)
	pW := (innerW - pGap*float32(len(presets)-1)) / float32(len(presets))
	pH := float32(34)
	for i, pr := range presets {
		px := cx + float32(i)*(pW+pGap)
		prRect := winui.Rect{X: px, Y: cy, W: pW, H: pH}
		active := limitMB == pr.mb
		id := fmt.Sprintf("set:cache:p:%d", pr.mb)
		a.drawPillButton(prRect, pr.label, -1, 12, a.getHover(id), active, accent)
		mb := pr.mb
		a.registerHit(id, prRect, true, func(_, _ float32) {
			next := a.settings
			next.CacheLimitMB = mb
			a.applySettings(next)
		})
	}
	cy += pH + 14

	// Stepper (-100 / value / +100) + Clear button
	stepH := float32(36)
	minusR := winui.Rect{X: cx, Y: cy, W: 72, H: stepH}
	valR := winui.Rect{X: cx + 78, Y: cy, W: 100, H: stepH}
	plusR := winui.Rect{X: cx + 184, Y: cy, W: 72, H: stepH}
	a.drawPillButton(minusR, "− 100", -1, 12, a.getHover("set:cache:dec"), false, accent)
	winui.FillRoundedRect(valR, 18, winui.RGBA(255, 255, 255, 0.06))
	winui.StrokeRoundedRect(valR, 18, 1.0, ColBorder)
	winui.DrawText(formatLimitLabel(limitMB), valR, 12.5, 600, ColText, winui.AlignCenter, winui.VAlignCenter, false, false)
	a.drawPillButton(plusR, "+ 100", -1, 12, a.getHover("set:cache:inc"), false, accent)

	a.registerHit("set:cache:dec", minusR, true, func(_, _ float32) {
		next := a.settings
		v := next.CacheLimitMB - 100
		if v < settings.MinCacheLimitMB {
			v = settings.MinCacheLimitMB
		}
		next.CacheLimitMB = v
		a.applySettings(next)
	})
	a.registerHit("set:cache:inc", plusR, true, func(_, _ float32) {
		next := a.settings
		v := next.CacheLimitMB + 100
		if v > settings.MaxCacheLimitMB {
			v = settings.MaxCacheLimitMB
		}
		next.CacheLimitMB = v
		a.applySettings(next)
	})

	clearW := float32(148)
	var clearR winui.Rect
	if compactCache {
		cy += stepH + 10
		clearR = winui.Rect{X: cx, Y: cy, W: innerW, H: stepH}
	} else {
		clearR = winui.Rect{X: cx + innerW - clearW, Y: cy, W: clearW, H: stepH}
	}
	a.drawPillButton(clearR, "پاک کردن کش", winui.IconClose, 12.5, a.getHover("set:cache:clear"), false, ColCrimson)
	a.registerHit("set:cache:clear", clearR, true, func(_, _ float32) {
		_ = a.player.ClearCache()
		a.refreshCacheStats()
		a.showToast("حافظه کش پاک شد")
	})
	cy += stepH + 12

	// Cache directory path note
	dirLabel := "مسیر کش: " + stats.CacheDir
	winui.DrawText(dirLabel, winui.Rect{X: cx, Y: cy, W: innerW, H: 18}, 11, 400, ColTextDim, alignRightEdge(dirLabel), winui.VAlignCenter, false, true)

	y += cacheCardH + 20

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

	y += subCardH + 22

	// Bottom Reset Button
	resetW := float32(220)
	if innerW < resetW {
		resetW = innerW
	}
	resetR := winui.Rect{X: contentX + (contentW-resetW)*0.5, Y: y, W: resetW, H: 40}
	a.drawPillButton(resetR, "بازگشت به حالت پیش‌فرض", -1, 13, a.getHover("set:reset"), false, accent)
	a.registerHit("set:reset", resetR, true, func(_, _ float32) {
		a.applySettings(settings.Default())
		a.showToast("تنظیمات به حالت پیش‌فرض بازگشت")
	})
	y += 72

	totalH := y - startY + 96
	maxScroll := totalH - h
	if maxScroll < 0 {
		maxScroll = 0
	}
	a.maxScrollY = maxScroll
}
