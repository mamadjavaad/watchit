//go:build windows || darwin

package app

import (
	_ "embed"
	"watchit/internal/winui"
)

//go:embed brand_logo.png
var brandLogoPNG []byte

//go:embed brand_logo_nav.png
var brandLogoNavPNG []byte

var (
	brandLogoImgID    = winui.ImageID("builtin://watchit_brand_logo_w")
	brandLogoNavImgID = winui.ImageID("builtin://watchit_brand_logo_w_nav")
)
