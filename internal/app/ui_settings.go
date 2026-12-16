//go:build windows

package app

import (
	"watchit/internal/settings"
	"watchit/internal/winui"
)

func (a *App) renderSettingsDrawer() {
	w := float32(a.width)
	h := float32(a.height)
	t := a.settingsAnim
	if t <= 0 {
		return
	}

	// Click-outside dimmed backdrop
	scrim := winui.Rect{X: 0, Y: 0, W: w, H: h}
	winui.FillRect(scrim, winui.RGBA(0, 0, 0, 0.58*t))
	a.registerHit("set:scrim", scrim, false, func(_, _ float32) {
		a.settingsOpen = false
		winui.SetAnimTimer(true)
	})

	drawerW := float32(368)
	drawerX := w - drawerW*t
	drawerR := winui.Rect{X: drawerX, Y: 0, W: drawerW, H: h}

	a.drawScaledGlow(drawerX+drawerW*0.35, h*0.25, 240, 300, a.theme.Preset.Glow, 0.14*t)
	winui.FillRect(drawerR, ColDrawer)
	winui.FillRect(winui.Rect{X: drawerX, Y: 0, W: 1, H: h}, ColBorderHi)

	// Swallow clicks inside drawer
	a.registerHit("set:panel", drawerR, false, func(_, _ float32) {})

	pad := float32(24)
	cx := drawerX + pad
	cw := drawerW - pad*2
	y := float32(22)

	// Header
	winui.DrawText("Appearance & Theme", winui.Rect{X: cx, Y: y, W: cw - 40, H: 32}, 18, 700, ColText, winui.AlignLeading, winui.VAlignCenter, false, false)
	closeR := winui.Rect{X: drawerX + drawerW - pad - 32, Y: y, W: 32, H: 32}
	a.drawIconCircle(closeR, winui.IconClose, 13, a.getHover("set:close"), ColText, ColSurface)
	a.registerHit("set:close", closeR, true, func(_, _ float32) {
		a.settingsOpen = false
		winui.SetAnimTimer(true)
	})
	y += 38
	winui.DrawText("Customize accent color and cinema glow.", winui.Rect{X: cx, Y: y, W: cw, H: 20}, 12.5, 400, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)
	y += 32

	winui.FillRect(winui.Rect{X: cx, Y: y, W: cw, H: 1}, ColBorder)
	y += 22

	// 1. Accent Color Swatches (2 columns x 4 rows)
	winui.DrawText("ACCENT COLOR", winui.Rect{X: cx, Y: y, W: cw, H: 18}, 11.5, 700, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)
	y += 28

	gap := float32(10)
	swW := (cw - gap) * 0.5
	swH := float32(50)

	for i, preset := range AccentPresets {
		col := i % 2
		row := i / 2
		sx := cx + float32(col)*(swW+gap)
		sy := y + float32(row)*(swH+gap)
		sr := winui.Rect{X: sx, Y: sy, W: swW, H: swH}

		id := "set:acc:" + preset.ID
		hov := a.getHover(id)
		selected := a.settings.AccentID == preset.ID

		if selected {
			a.drawScaledGlow(sx+swW*0.5, sy+swH*0.5, swW*0.65, swH*0.85, preset.Glow, 0.22)
		}
		bg := lerpColor(winui.RGBA(26, 26, 30, 0.94), winui.RGBA(38, 38, 44, 0.98), hov)
		if selected {
			bg = lerpColor(bg, preset.Accent.WithAlpha(0.18), 0.7)
		}
		winui.FillRoundedRect(sr, 12, bg)

		border := lerpColor(ColBorder, preset.Accent.WithAlpha(0.65), hov)
		if selected {
			border = preset.Accent
		}
		strokeW := float32(1.0)
		if selected {
			strokeW = 1.6
		}
		winui.StrokeRoundedRect(sr, 12, strokeW, border)

		// Color circle + vector check icon
		dotX := sx + 22
		dotY := sy + swH*0.5
		winui.FillCircle(dotX, dotY, 11, preset.Accent)
		if selected {
			winui.DrawIcon(winui.IconCheck, dotX, dotY, 12, 2.0, preset.OnAccent)
		}

		winui.DrawText(preset.Name, winui.Rect{X: sx + 42, Y: sy, W: swW - 50, H: swH},
			13, 600, ColText, winui.AlignLeading, winui.VAlignCenter, false, false)

		pCopy := preset
		a.registerHit(id, sr, true, func(_, _ float32) {
			next := a.settings
			next.AccentID = pCopy.ID
			a.applySettings(next)
		})
	}
	y += float32((len(AccentPresets)+1)/2)*(swH+gap) + 20

	// 2. Cinema Glow Intensity
	winui.DrawText("CINEMA GLOW INTENSITY", winui.Rect{X: cx, Y: y, W: cw, H: 18}, 11.5, 700, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)
	y += 28

	glowLevels := []struct {
		id    string
		label string
	}{
		{"off", "Off"},
		{"subtle", "Subtle"},
		{"cinema", "Cinema"},
		{"vivid", "Vivid"},
	}
	segGap := float32(8)
	segW := (cw - segGap*3) / 4.0
	segH := float32(34)
	for i, gl := range glowLevels {
		gx := cx + float32(i)*(segW+segGap)
		gr := winui.Rect{X: gx, Y: y, W: segW, H: segH}
		active := a.settings.GlowLevel == gl.id
		a.drawPillButton(gr, gl.label, -1, 12.5, a.getHover("set:gl:"+gl.id), active, a.theme.Preset.Accent)
		glID := gl.id
		a.registerHit("set:gl:"+gl.id, gr, true, func(_, _ float32) {
			next := a.settings
			next.GlowLevel = glID
			a.applySettings(next)
		})
	}
	y += segH + 28

	// 3. Live Theme Preview Card
	winui.DrawText("PREVIEW", winui.Rect{X: cx, Y: y, W: cw, H: 18}, 11.5, 700, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)
	y += 26

	prevR := winui.Rect{X: cx, Y: y, W: cw, H: 118}
	a.drawGradientCard(prevR, 14, 0.45, a.theme.Preset.Glow)
	winui.DrawText(a.theme.Preset.Name+" Theme", winui.Rect{X: cx + 18, Y: y + 14, W: cw - 36, H: 24}, 15, 700, ColText, winui.AlignLeading, winui.VAlignCenter, false, false)
	winui.DrawText("Saved automatically to %LOCALAPPDATA%", winui.Rect{X: cx + 18, Y: y + 38, W: cw - 36, H: 20}, 11.5, 400, ColTextMuted, winui.AlignLeading, winui.VAlignCenter, false, false)

	sampleBtn := winui.Rect{X: cx + 18, Y: y + 68, W: 136, H: 36}
	a.drawPillButton(sampleBtn, "Watch Now", winui.IconPlay, 12.5, 0.35, true, a.theme.Preset.Accent)
	drawBadge(cx+164, y+73, "4K HDR", a.theme.Preset.Accent.WithAlpha(0.20), a.theme.Preset.Accent, 11)

	// Reset button at bottom
	resetR := winui.Rect{X: cx, Y: h - 58, W: cw, H: 38}
	a.drawPillButton(resetR, "Reset to Default (Cinema Red)", -1, 12.5, a.getHover("set:reset"), false, a.theme.Preset.Accent)
	a.registerHit("set:reset", resetR, true, func(_, _ float32) {
		a.applySettings(settings.Default())
	})
}
