//go:build windows

package app

import (
	"watchit/internal/winui"
)

var (
	ColBg          = winui.RGBA(8, 10, 16, 1.0)
	ColBgHeader    = winui.RGBA(11, 14, 22, 0.90)
	ColGlass       = winui.RGBA(18, 23, 35, 0.82)
	ColGlassHover  = winui.RGBA(28, 36, 54, 0.92)
	ColGlassStrong = winui.RGBA(14, 18, 28, 0.95)
	ColBorder      = winui.RGBA(255, 255, 255, 0.09)
	ColBorderHi    = winui.RGBA(255, 255, 255, 0.22)

	ColAccent  = winui.RGBA(150, 242, 7, 1.0)  // #96F207 Cinema Lime Glow
	ColCyan    = winui.RGBA(0, 212, 255, 1.0)  // #00D4FF Electric Cyan
	ColViolet  = winui.RGBA(120, 68, 255, 1.0) // #7844FF Ambient Cinema Violet
	ColGold    = winui.RGBA(245, 197, 24, 1.0) // #F5C518 IMDb Gold
	ColCrimson = winui.RGBA(255, 77, 109, 1.0) // #FF4D6D Error / Alert

	ColText      = winui.RGBA(244, 247, 252, 1.0)
	ColTextMuted = winui.RGBA(162, 174, 196, 1.0)
	ColTextDim   = winui.RGBA(106, 118, 140, 1.0)
	ColDarkText  = winui.RGBA(10, 14, 18, 1.0)
)

func lerpColor(a, b winui.Color, t float32) winui.Color {
	return winui.Color{
		R: a.R + (b.R-a.R)*t,
		G: a.G + (b.G-a.G)*t,
		B: a.B + (b.B-a.B)*t,
		A: a.A + (b.A-a.A)*t,
	}
}

func drawGlassPanel(r winui.Rect, radius, hoverAmt float32, glowCol winui.Color) {
	if hoverAmt > 0.02 {
		winui.DrawRadialGlow(
			r.X+r.W*0.5, r.Y+r.H*0.5,
			r.W*0.62, r.H*0.62,
			glowCol, 0.16*hoverAmt,
		)
	}
	bg := lerpColor(ColGlass, ColGlassHover, hoverAmt)
	winui.FillRoundedRect(r, radius, bg)
	// Subtle top-edge Fluent highlight
	winui.FillLinearGradRect(
		winui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H * 0.45},
		radius, true,
		winui.RGBA(255, 255, 255, 0.04+0.03*hoverAmt),
		winui.RGBA(255, 255, 255, 0.0),
	)
	border := lerpColor(ColBorder, glowCol.WithAlpha(0.65), hoverAmt)
	winui.StrokeRoundedRect(r, radius, 1.0+0.4*hoverAmt, border)
}

func drawGlowButton(r winui.Rect, label string, fontSize float32, hoverAmt float32, primary bool, accent winui.Color) {
	radius := float32(10)
	if r.H < 32 {
		radius = r.H * 0.5
	}
	if primary {
		winui.DrawRadialGlow(
			r.X+r.W*0.5, r.Y+r.H*0.5,
			r.W*0.68, r.H*1.15,
			accent, 0.22+0.24*hoverAmt,
		)
		fill := lerpColor(accent.WithAlpha(0.92), winui.RGBA(182, 255, 64, 1.0), hoverAmt)
		winui.FillRoundedRect(r, radius, fill)
		winui.StrokeRoundedRect(r, radius, 1.0, winui.RGBA(255, 255, 255, 0.35))
		winui.DrawText(label, r, fontSize, 700, ColDarkText, winui.AlignCenter, false, true)
	} else {
		if hoverAmt > 0.02 {
			winui.DrawRadialGlow(
				r.X+r.W*0.5, r.Y+r.H*0.5,
				r.W*0.60, r.H*0.95,
				accent, 0.18*hoverAmt,
			)
		}
		fill := lerpColor(winui.RGBA(26, 33, 48, 0.85), winui.RGBA(38, 48, 70, 0.95), hoverAmt)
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
	winui.StrokeRoundedRect(r, ph*0.5, 1.0, textCol.WithAlpha(0.35))
	winui.DrawText(text, r, fontSize, 600, textCol, winui.AlignCenter, false, true)
	return pw
}

func (a *App) drawCachedImage(rawURL string, r winui.Rect, radius float32, cover bool, opacity float32) {
	if rawURL == "" {
		winui.FillRoundedRect(r, radius, winui.RGBA(22, 28, 42, 0.9))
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
	// Fluent placeholder shimmer while image loads asynchronously.
	winui.FillLinearGradRect(
		r, radius, true,
		winui.RGBA(24, 31, 46, 0.95),
		winui.RGBA(16, 20, 32, 0.95),
	)
	winui.StrokeRoundedRect(r, radius, 1.0, ColBorder)
}
