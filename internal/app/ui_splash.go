//go:build windows || darwin

package app

import (
	"math"
	"time"
	"watchit/internal/winui"
)

func (a *App) renderSplash() {
	alpha := a.splashFade
	if alpha <= 0.005 {
		return
	}
	if alpha > 0.45 {
		a.hitBoxes = a.hitBoxes[:0]
	}

	w := float32(a.width)
	h := float32(a.height)
	fullR := winui.Rect{X: 0, Y: 0, W: w, H: h}

	// Signature WatchIt 149° Midnight Indigo (#192247) -> Deep Crimson-Plum (#210e17) background
	winui.FillAngleGradRect(
		fullR, 0, 149.0, 0.9686,
		winui.RGBA(25, 34, 71, alpha),
		winui.RGBA(33, 14, 23, alpha),
	)

	// Dual atmospheric studio glows matching the Glass "W" left/right wings
	winui.DrawRadialGlow(w*0.38, h*0.44, w*0.36, h*0.38, winui.RGBA(74, 108, 238, 1.0), 0.16*alpha)
	winui.DrawRadialGlow(w*0.62, h*0.50, w*0.36, h*0.38, winui.RGBA(224, 52, 92, 1.0), 0.14*alpha)

	elapsed := float32(time.Since(a.launchAt).Seconds())
	if elapsed < 0 {
		elapsed = 0
	}

	// Smooth ease-out entrance over first 0.55s, subtle scale-up on exit fade
	ent := elapsed / 0.55
	if ent > 1 {
		ent = 1
	}
	ease := float32(1.0 - math.Pow(float64(1.0-ent), 3))
	scale := 0.86 + 0.14*ease + (1.0-alpha)*0.04
	logoAlpha := ease * alpha

	baseW := w * 0.24
	if baseW < 150 {
		baseW = 150
	} else if baseW > 270 {
		baseW = 270
	}
	baseH := baseW / 1.6
	drawW := baseW * scale
	drawH := baseH * scale
	cx := w * 0.5
	cy := h * 0.47

	logoR := winui.Rect{
		X: cx - drawW*0.5,
		Y: cy - drawH*0.5,
		W: drawW,
		H: drawH,
	}
	if !winui.HasImage(brandLogoImgID) && len(brandLogoPNG) > 0 {
		winui.UploadImage(brandLogoImgID, brandLogoPNG)
	}
	winui.DrawImage(brandLogoImgID, logoR, 0, false, logoAlpha)

	// Delayed spinner: only appear after the logo moment (1.25s) if home page is still loading
	a.dataMu.Lock()
	stillLoading := a.homeLoading && a.home == nil && a.homeErr == ""
	a.dataMu.Unlock()

	if elapsed > 1.25 && stillLoading {
		spT := (elapsed - 1.25) / 0.35
		if spT > 1 {
			spT = 1
		}
		spAlpha := spT * alpha
		spY := cy + baseH*0.5 + 42
		winui.DrawSpinner(cx, spY, 15, 2.6, a.spinAngle, winui.RGBA(232, 238, 255, spAlpha))
		winui.DrawText(
			"در حال بارگذاری...",
			winui.Rect{X: cx - 120, Y: spY + 24, W: 240, H: 24},
			12.5, 500,
			winui.RGBA(198, 208, 235, 0.85*spAlpha),
			winui.AlignCenter, winui.VAlignCenter, false, true,
		)
	}
}
