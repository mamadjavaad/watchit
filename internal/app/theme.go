//go:build windows

package app

import (
	"watchit/internal/settings"
	"watchit/internal/winui"
)

var (
	ColBg           = winui.RGBA(10, 11, 15, 1.0)  // OLED Cinema Obsidian
	ColBgHeader     = winui.RGBA(10, 11, 16, 0.90) // Floating Fluent Acrylic
	ColSurface      = winui.RGBA(18, 20, 28, 0.88)
	ColSurfaceHover = winui.RGBA(28, 31, 43, 0.96)
	ColDrawer       = winui.RGBA(14, 16, 23, 0.97)
	ColBorder       = winui.RGBA(255, 255, 255, 0.08)
	ColBorderHi     = winui.RGBA(255, 255, 255, 0.20)

	ColGold    = winui.RGBA(245, 197, 24, 1.0) // IMDb Gold
	ColCrimson = winui.RGBA(255, 77, 109, 1.0) // Error / Alert

	ColText      = winui.RGBA(245, 247, 252, 1.0)
	ColTextMuted = winui.RGBA(168, 178, 198, 1.0)
	ColTextDim   = winui.RGBA(110, 120, 140, 1.0)
)

// AccentPreset defines a curated cinema accent theme with high-contrast text color.
type AccentPreset struct {
	ID        string
	Name      string
	Accent    winui.Color
	Hover     winui.Color
	Glow      winui.Color
	Secondary winui.Color
	OnAccent  winui.Color
}

var AccentPresets = []AccentPreset{
	{
		ID:        "netflix_red",
		Name:      "Cinema Red",
		Accent:    winui.RGBA(229, 9, 20, 1.0),
		Hover:     winui.RGBA(255, 42, 54, 1.0),
		Glow:      winui.RGBA(255, 59, 71, 1.0),
		Secondary: winui.RGBA(255, 107, 74, 1.0),
		OnAccent:  winui.RGBA(255, 255, 255, 1.0),
	},
	{
		ID:        "f2m_lime",
		Name:      "Cinema Lime",
		Accent:    winui.RGBA(150, 242, 7, 1.0),
		Hover:     winui.RGBA(180, 255, 61, 1.0),
		Glow:      winui.RGBA(150, 242, 7, 1.0),
		Secondary: winui.RGBA(0, 212, 255, 1.0),
		OnAccent:  winui.RGBA(10, 14, 18, 1.0),
	},
	{
		ID:        "fluent_azure",
		Name:      "Fluent Azure",
		Accent:    winui.RGBA(0, 149, 255, 1.0),
		Hover:     winui.RGBA(59, 176, 255, 1.0),
		Glow:      winui.RGBA(0, 180, 255, 1.0),
		Secondary: winui.RGBA(108, 99, 255, 1.0),
		OnAccent:  winui.RGBA(255, 255, 255, 1.0),
	},
	{
		ID:        "cyber_violet",
		Name:      "Cyber Violet",
		Accent:    winui.RGBA(139, 92, 246, 1.0),
		Hover:     winui.RGBA(167, 139, 250, 1.0),
		Glow:      winui.RGBA(168, 85, 247, 1.0),
		Secondary: winui.RGBA(236, 72, 153, 1.0),
		OnAccent:  winui.RGBA(255, 255, 255, 1.0),
	},
	{
		ID:        "cinema_gold",
		Name:      "Cinema Gold",
		Accent:    winui.RGBA(245, 183, 0, 1.0),
		Hover:     winui.RGBA(255, 210, 63, 1.0),
		Glow:      winui.RGBA(255, 159, 28, 1.0),
		Secondary: winui.RGBA(255, 89, 94, 1.0),
		OnAccent:  winui.RGBA(10, 14, 18, 1.0),
	},
	{
		ID:        "neon_cyan",
		Name:      "Neon Cyan",
		Accent:    winui.RGBA(0, 212, 255, 1.0),
		Hover:     winui.RGBA(76, 227, 255, 1.0),
		Glow:      winui.RGBA(0, 229, 255, 1.0),
		Secondary: winui.RGBA(123, 66, 255, 1.0),
		OnAccent:  winui.RGBA(10, 14, 18, 1.0),
	},
	{
		ID:        "rose_crimson",
		Name:      "Rose Glow",
		Accent:    winui.RGBA(244, 63, 94, 1.0),
		Hover:     winui.RGBA(251, 113, 133, 1.0),
		Glow:      winui.RGBA(255, 77, 121, 1.0),
		Secondary: winui.RGBA(168, 85, 247, 1.0),
		OnAccent:  winui.RGBA(255, 255, 255, 1.0),
	},
	{
		ID:        "emerald_mint",
		Name:      "Emerald",
		Accent:    winui.RGBA(16, 185, 129, 1.0),
		Hover:     winui.RGBA(52, 211, 153, 1.0),
		Glow:      winui.RGBA(16, 185, 129, 1.0),
		Secondary: winui.RGBA(6, 182, 212, 1.0),
		OnAccent:  winui.RGBA(6, 19, 14, 1.0),
	},
}

// ThemeState holds the resolved live theme colors and glow multiplier.
type ThemeState struct {
	Preset    AccentPreset
	GlowScale float32
}

func resolveTheme(s settings.Settings) ThemeState {
	preset := AccentPresets[0]
	for _, p := range AccentPresets {
		if p.ID == s.AccentID {
			preset = p
			break
		}
	}
	scale := float32(1.0)
	switch s.GlowLevel {
	case "off":
		scale = 0.0
	case "subtle":
		scale = 0.5
	case "cinema":
		scale = 1.0
	case "vivid":
		scale = 1.45
	}
	return ThemeState{
		Preset:    preset,
		GlowScale: scale,
	}
}

func lerpColor(a, b winui.Color, t float32) winui.Color {
	return winui.Color{
		R: a.R + (b.R-a.R)*t,
		G: a.G + (b.G-a.G)*t,
		B: a.B + (b.B-a.B)*t,
		A: a.A + (b.A-a.A)*t,
	}
}

func (a *App) drawScaledGlow(cx, cy, rx, ry float32, c winui.Color, innerAlpha float32) {
	alpha := innerAlpha * a.theme.GlowScale
	if alpha <= 0.002 {
		return
	}
	if alpha > 0.85 {
		alpha = 0.85
	}
	winui.DrawRadialGlow(cx, cy, rx, ry, c, alpha)
}

func (a *App) drawGlassPanel(r winui.Rect, radius, hoverAmt float32, glowCol winui.Color) {
	if hoverAmt > 0.02 {
		a.drawScaledGlow(
			r.X+r.W*0.5, r.Y+r.H*0.5,
			r.W*0.62, r.H*0.62,
			glowCol, 0.16*hoverAmt,
		)
	}
	bg := lerpColor(ColSurface, ColSurfaceHover, hoverAmt)
	winui.FillRoundedRect(r, radius, bg)
	// Subtle Fluent top specular sheen
	winui.FillLinearGradRect(
		winui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H * 0.42},
		radius, true,
		winui.RGBA(255, 255, 255, 0.04+0.03*hoverAmt),
		winui.RGBA(255, 255, 255, 0.0),
	)
	border := lerpColor(ColBorder, glowCol.WithAlpha(0.65), hoverAmt)
	winui.StrokeRoundedRect(r, radius, 1.0+0.4*hoverAmt, border)
}

func (a *App) drawGlowButton(r winui.Rect, label string, fontSize float32, hoverAmt float32, primary bool, accent winui.Color) {
	radius := float32(8)
	if r.H < 30 {
		radius = r.H * 0.5
	}
	if primary {
		hoverCol := a.theme.Preset.Hover
		glowCol := a.theme.Preset.Glow
		onText := a.theme.Preset.OnAccent
		if accent != a.theme.Preset.Accent {
			hoverCol = lerpColor(accent, winui.RGBA(255, 255, 255, 1.0), 0.22)
			glowCol = accent
			if (accent.R*0.299 + accent.G*0.587 + accent.B*0.114) > 0.62 {
				onText = winui.RGBA(10, 14, 18, 1.0)
			} else {
				onText = winui.RGBA(255, 255, 255, 1.0)
			}
		}
		a.drawScaledGlow(
			r.X+r.W*0.5, r.Y+r.H*0.5,
			r.W*0.66, r.H*1.15,
			glowCol, 0.22+0.24*hoverAmt,
		)
		fill := lerpColor(accent, hoverCol, hoverAmt)
		winui.FillRoundedRect(r, radius, fill)
		winui.StrokeRoundedRect(r, radius, 1.0, winui.RGBA(255, 255, 255, 0.28))
		winui.DrawText(label, r, fontSize, 700, onText, winui.AlignCenter, false, true)
	} else {
		if hoverAmt > 0.02 {
			a.drawScaledGlow(
				r.X+r.W*0.5, r.Y+r.H*0.5,
				r.W*0.58, r.H*0.95,
				accent, 0.16*hoverAmt,
			)
		}
		fill := lerpColor(winui.RGBA(28, 32, 44, 0.78), winui.RGBA(42, 48, 66, 0.92), hoverAmt)
		winui.FillRoundedRect(r, radius, fill)
		border := lerpColor(ColBorderHi, accent.WithAlpha(0.75), hoverAmt)
		winui.StrokeRoundedRect(r, radius, 1.0, border)
		winui.DrawText(label, r, fontSize, 600, ColText, winui.AlignCenter, false, true)
	}
}

func drawPillBadge(x, y float32, text string, bgCol, textCol winui.Color, fontSize float32) float32 {
	tw := winui.MeasureTextWidth(text, fontSize, 600)
	pw := tw + 16
	ph := fontSize + 10
	r := winui.Rect{X: x, Y: y, W: pw, H: ph}
	winui.FillRoundedRect(r, ph*0.5, bgCol)
	winui.StrokeRoundedRect(r, ph*0.5, 1.0, textCol.WithAlpha(0.32))
	winui.DrawText(text, r, fontSize, 600, textCol, winui.AlignCenter, false, true)
	return pw
}

func (a *App) drawCachedImage(rawURL string, r winui.Rect, radius float32, cover bool, opacity float32) {
	if rawURL == "" {
		winui.FillRoundedRect(r, radius, winui.RGBA(22, 24, 34, 0.95))
		return
	}
	id := winui.ImageID(rawURL)
	if !winui.HasImage(id) {
		if bytes, ok := a.imgCache.Get(rawURL); ok {
			winui.UploadImage(id, bytes)
			winui.EvictImages(96)
		}
	}
	if winui.HasImage(id) {
		winui.DrawImage(id, r, radius, cover, opacity)
		return
	}
	winui.FillLinearGradRect(
		r, radius, true,
		winui.RGBA(24, 27, 38, 0.95),
		winui.RGBA(14, 16, 24, 0.95),
	)
	winui.StrokeRoundedRect(r, radius, 1.0, ColBorder)
}
