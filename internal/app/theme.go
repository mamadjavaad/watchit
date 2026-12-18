//go:build windows || darwin

package app

import (
	"strings"
	"unicode"
	"watchit/internal/settings"
	"watchit/internal/winui"
)

var (
	ColBg           = winui.RGBA(15, 15, 15, 1.0) // #0F0F0F Netflix Dark Charcoal
	ColBgHeader     = winui.RGBA(15, 15, 15, 0.94)
	ColSurface      = winui.RGBA(24, 24, 24, 0.96) // #181818
	ColSurfaceHover = winui.RGBA(36, 36, 36, 0.98) // #242424
	ColPillBg       = winui.RGBA(22, 22, 22, 0.90)
	ColDrawer       = winui.RGBA(18, 18, 20, 0.98)
	ColBorder       = winui.RGBA(255, 255, 255, 0.08)
	ColBorderHi     = winui.RGBA(255, 255, 255, 0.18)

	ColGold    = winui.RGBA(245, 197, 24, 1.0) // IMDb Gold
	ColCrimson = winui.RGBA(255, 77, 109, 1.0) // Error / Alert

	ColText      = winui.RGBA(248, 248, 250, 1.0)
	ColTextMuted = winui.RGBA(168, 168, 178, 1.0)
	ColTextDim   = winui.RGBA(112, 112, 122, 1.0)
)

// AccentPreset defines a curated cinema accent theme with high-contrast text color.
type AccentPreset struct {
	ID             string
	Name           string
	UseGradient    bool
	GradAngle      float32
	GradStopEnd    float32
	GradStart      winui.Color
	GradEnd        winui.Color
	GradHoverStart winui.Color
	GradHoverEnd   winui.Color
	Accent         winui.Color
	Hover          winui.Color
	Glow           winui.Color
	Secondary      winui.Color
	OnAccent       winui.Color
}

var AccentPresets = []AccentPreset{
	{
		ID:             "midnight_indigo",
		Name:           "Midnight",
		UseGradient:    true,
		GradAngle:      149.0,
		GradStopEnd:    0.9686,
		GradStart:      winui.RGBA(25, 34, 71, 1.0),  // #192247 at 0%
		GradEnd:        winui.RGBA(33, 14, 23, 1.0),  // #210e17 at 96.86%
		GradHoverStart: winui.RGBA(38, 52, 108, 1.0), // lifted navy on hover
		GradHoverEnd:   winui.RGBA(56, 24, 39, 1.0),  // lifted burgundy on hover
		Accent:         winui.RGBA(70, 96, 178, 1.0), // crisp navy line/focus/border tone (zero purple)
		Hover:          winui.RGBA(96, 126, 214, 1.0),
		Glow:           winui.RGBA(37, 55, 117, 1.0), // deep #192247-hue navy glow
		Secondary:      winui.RGBA(92, 30, 56, 1.0),  // deep #210e17-hue burgundy glow
		OnAccent:       winui.RGBA(255, 255, 255, 1.0),
	},
	{
		ID:        "netflix_red",
		Name:      "Cinema Red",
		Accent:    winui.RGBA(229, 9, 20, 1.0),
		Hover:     winui.RGBA(255, 42, 54, 1.0),
		Glow:      winui.RGBA(229, 9, 20, 1.0),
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
		OnAccent:  winui.RGBA(12, 14, 16, 1.0),
	},
	{
		ID:        "fluent_azure",
		Name:      "Fluent Azure",
		Accent:    winui.RGBA(0, 149, 255, 1.0),
		Hover:     winui.RGBA(59, 176, 255, 1.0),
		Glow:      winui.RGBA(0, 168, 255, 1.0),
		Secondary: winui.RGBA(108, 99, 255, 1.0),
		OnAccent:  winui.RGBA(255, 255, 255, 1.0),
	},
	{
		ID:        "cinema_gold",
		Name:      "Cinema Gold",
		Accent:    winui.RGBA(245, 183, 0, 1.0),
		Hover:     winui.RGBA(255, 210, 63, 1.0),
		Glow:      winui.RGBA(255, 159, 28, 1.0),
		Secondary: winui.RGBA(255, 89, 94, 1.0),
		OnAccent:  winui.RGBA(12, 14, 16, 1.0),
	},
	{
		ID:        "neon_cyan",
		Name:      "Neon Cyan",
		Accent:    winui.RGBA(0, 212, 255, 1.0),
		Hover:     winui.RGBA(76, 227, 255, 1.0),
		Glow:      winui.RGBA(0, 229, 255, 1.0),
		Secondary: winui.RGBA(123, 66, 255, 1.0),
		OnAccent:  winui.RGBA(12, 14, 16, 1.0),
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

func hasRTL(s string) bool {
	for _, r := range s {
		if (r >= 0x0590 && r <= 0x08FF) || (r >= 0xFB50 && r <= 0xFEFF) {
			return true
		}
	}
	return false
}

// alignRightEdge aligns both Persian RTL strings and English LTR strings flush to the right edge.
func alignRightEdge(s string) int {
	if hasRTL(s) {
		return winui.AlignLeading
	}
	return winui.AlignTrailing
}

func hasMeta(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	switch strings.ToLower(s) {
	case "-", "--", "---", "—", "–", ".", "..", "...", ".-.", "?",
		"n/a", "na", "none", "null", "unknown", "نامشخص", "ندارد", "0", "0%", "0 دقیقه", "0.0":
		return false
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func layoutPadX(w float32) float32 {
	switch {
	case w >= 1100:
		return 44
	case w >= 760:
		return 28
	case w >= 540:
		return 18
	default:
		return 14
	}
}

func cardMetrics(w float32) (cardW, cardH, cardGap, rowH float32) {
	switch {
	case w >= 1000:
		cardW, cardH, cardGap = 166, 246, 14
	case w >= 680:
		cardW, cardH, cardGap = 148, 220, 12
	default:
		cardW, cardH, cardGap = 128, 190, 10
	}
	rowH = 48 + cardH + 92
	return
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
			r.W*0.60, r.H*0.60,
			glowCol, 0.14*hoverAmt,
		)
	}
	bg := lerpColor(ColSurface, ColSurfaceHover, hoverAmt)
	winui.FillRoundedRect(r, radius, bg)
	border := lerpColor(ColBorder, glowCol.WithAlpha(0.55), hoverAmt)
	winui.StrokeRoundedRect(r, radius, 1.0+0.3*hoverAmt, border)
}

func (a *App) fillPresetGradient(r winui.Rect, radius, hoverAmt, alpha float32) {
	p := a.theme.Preset
	c0 := lerpColor(p.GradStart, p.GradHoverStart, hoverAmt).WithAlpha(alpha)
	c1 := lerpColor(p.GradEnd, p.GradHoverEnd, hoverAmt).WithAlpha(alpha)
	winui.FillAngleGradRect(r, radius, p.GradAngle, p.GradStopEnd, c0, c1)
}

// drawGradientCard renders a Ref #1 style subtle diagonal tinted dark card.
func (a *App) drawGradientCard(r winui.Rect, radius, hoverAmt float32, tintCol winui.Color) {
	if a.theme.Preset.UseGradient {
		if hoverAmt > 0.02 {
			a.drawScaledGlow(r.X+r.W*0.5, r.Y+r.H*0.5, r.W*0.60, r.H*0.60, a.theme.Preset.Glow, 0.16*hoverAmt)
		}
		a.fillPresetGradient(r, radius, hoverAmt, 1.0)
		border := lerpColor(winui.RGBA(255, 255, 255, 0.12), a.theme.Preset.Accent.WithAlpha(0.75), hoverAmt)
		winui.StrokeRoundedRect(r, radius, 1.0+0.35*hoverAmt, border)
		return
	}
	if hoverAmt > 0.02 {
		a.drawScaledGlow(r.X+r.W*0.5, r.Y+r.H*0.5, r.W*0.60, r.H*0.60, tintCol, 0.15*hoverAmt)
	}
	winui.FillRoundedRect(r, radius, ColSurface)
	winui.FillDiagGradRect(
		r, radius,
		tintCol.WithAlpha(0.18+0.09*hoverAmt),
		a.theme.Preset.Secondary.WithAlpha(0.11+0.06*hoverAmt),
	)
	border := lerpColor(ColBorder, tintCol.WithAlpha(0.60), hoverAmt)
	winui.StrokeRoundedRect(r, radius, 1.0+0.35*hoverAmt, border)
}

func drawShadowText(text string, r winui.Rect, fontSize float32, weight int, c winui.Color, align, vAlign int, wrap, autoRTL bool) {
	if text == "" {
		return
	}
	shadowR := winui.Rect{X: r.X, Y: r.Y + 1.6, W: r.W, H: r.H}
	winui.DrawText(text, shadowR, fontSize, weight, winui.RGBA(0, 0, 0, 0.72), align, vAlign, wrap, autoRTL)
	winui.DrawText(text, r, fontSize, weight, c, align, vAlign, wrap, autoRTL)
}

// drawPillButton renders a Netflix-style pill button with centered vector icon + vertically centered label.
func (a *App) drawPillButton(r winui.Rect, label string, iconKind int, fontSize, hoverAmt float32, primary bool, accent winui.Color) {
	radius := r.H * 0.5
	var textCol winui.Color
	if primary {
		hoverCol := a.theme.Preset.Hover
		glowCol := a.theme.Preset.Glow
		textCol = a.theme.Preset.OnAccent
		if a.theme.Preset.UseGradient && accent == a.theme.Preset.Accent {
			a.drawScaledGlow(r.X+r.W*0.5, r.Y+r.H*0.5, r.W*0.65, r.H*1.1, glowCol, 0.24+0.20*hoverAmt)
			a.fillPresetGradient(r, radius, hoverAmt, 1.0)
			winui.StrokeRoundedRect(r, radius, 1.0, lerpColor(winui.RGBA(120, 148, 224, 0.36), winui.RGBA(160, 186, 255, 0.68), hoverAmt))
		} else {
			if accent != a.theme.Preset.Accent {
				hoverCol = lerpColor(accent, winui.RGBA(255, 255, 255, 1.0), 0.22)
				glowCol = accent
				if (accent.R*0.299 + accent.G*0.587 + accent.B*0.114) > 0.62 {
					textCol = winui.RGBA(12, 14, 16, 1.0)
				} else {
					textCol = winui.RGBA(255, 255, 255, 1.0)
				}
			}
			a.drawScaledGlow(r.X+r.W*0.5, r.Y+r.H*0.5, r.W*0.65, r.H*1.1, glowCol, 0.20+0.22*hoverAmt)
			fill := lerpColor(accent, hoverCol, hoverAmt)
			winui.FillRoundedRect(r, radius, fill)
		}
	} else {
		if hoverAmt > 0.02 {
			a.drawScaledGlow(r.X+r.W*0.5, r.Y+r.H*0.5, r.W*0.55, r.H*0.9, accent, 0.14*hoverAmt)
		}
		fill := lerpColor(winui.RGBA(34, 34, 38, 0.88), winui.RGBA(50, 50, 56, 0.96), hoverAmt)
		winui.FillRoundedRect(r, radius, fill)
		winui.StrokeRoundedRect(r, radius, 1.0, lerpColor(ColBorderHi, accent.WithAlpha(0.75), hoverAmt))
		textCol = ColText
	}

	if iconKind >= 0 && label != "" {
		iconSz := fontSize * 0.95
		gap := float32(8)
		maxTW := r.W - iconSz - gap - 16
		if maxTW < 20 {
			maxTW = 20
		}
		tw := winui.MeasureTextWidth(label, fontSize, 600)
		if tw > maxTW {
			tw = maxTW
		}
		totalW := iconSz + gap + tw
		startX := r.X + (r.W-totalW)*0.5
		if startX < r.X+8 {
			startX = r.X + 8
		}
		if hasRTL(label) {
			winui.DrawText(label, winui.Rect{X: startX, Y: r.Y, W: tw + 4, H: r.H},
				fontSize, 600, textCol, winui.AlignCenter, winui.VAlignCenter, false, true)
			winui.DrawIcon(iconKind, startX+tw+gap+iconSz*0.5, r.Y+r.H*0.5, iconSz, 1.8, textCol)
		} else {
			winui.DrawIcon(iconKind, startX+iconSz*0.5, r.Y+r.H*0.5, iconSz, 1.8, textCol)
			winui.DrawText(label, winui.Rect{X: startX + iconSz + gap, Y: r.Y, W: tw + 4, H: r.H},
				fontSize, 600, textCol, winui.AlignLeading, winui.VAlignCenter, false, false)
		}
	} else if iconKind >= 0 {
		winui.DrawIcon(iconKind, r.X+r.W*0.5, r.Y+r.H*0.5, fontSize, 1.8, textCol)
	} else {
		winui.DrawText(label, r, fontSize, 600, textCol, winui.AlignCenter, winui.VAlignCenter, false, true)
	}
}

func (a *App) drawIconCircle(r winui.Rect, iconKind int, iconSize, hoverAmt float32, iconCol, bgCol winui.Color) {
	cx := r.X + r.W*0.5
	cy := r.Y + r.H*0.5
	rad := r.W * 0.5
	if r.H < r.W {
		rad = r.H * 0.5
	}
	if bgCol.A > 0.01 || hoverAmt > 0.02 {
		fill := lerpColor(bgCol, winui.RGBA(255, 255, 255, 0.14), hoverAmt)
		winui.FillCircle(cx, cy, rad, fill)
	}
	winui.DrawIcon(iconKind, cx, cy, iconSize, 1.9, iconCol)
}

func drawBadge(x, y float32, text string, bgCol, textCol winui.Color, fontSize float32) float32 {
	tw := winui.MeasureTextWidth(text, fontSize, 600)
	pw := tw + 20
	ph := fontSize + 11
	r := winui.Rect{X: x, Y: y, W: pw, H: ph}
	winui.FillRoundedRect(r, ph*0.5, bgCol)
	winui.StrokeRoundedRect(r, ph*0.5, 1.0, textCol.WithAlpha(0.32))
	winui.DrawText(text, r, fontSize, 600, textCol, winui.AlignCenter, winui.VAlignCenter, false, true)
	return pw
}

func (a *App) drawCachedImage(rawURL string, r winui.Rect, radius float32, cover bool, opacity float32) {
	a.drawCachedImageAligned(rawURL, r, radius, cover, 0.5, opacity)
}

func (a *App) drawCachedImageAligned(rawURL string, r winui.Rect, radius float32, cover bool, alignY, opacity float32) {
	if rawURL == "" {
		winui.FillRoundedRect(r, radius, winui.RGBA(24, 24, 26, 0.96))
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
		winui.DrawImageAligned(id, r, radius, cover, alignY, opacity)
		return
	}
	winui.FillLinearGradRect(
		r, radius, true,
		winui.RGBA(28, 28, 30, 0.96),
		winui.RGBA(18, 18, 20, 0.96),
	)
	winui.StrokeRoundedRect(r, radius, 1.0, ColBorder)
}
