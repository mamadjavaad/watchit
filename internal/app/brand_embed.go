//go:build windows || darwin

package app

import (
	_ "embed"
	"watchit/internal/winui"
)

//go:embed brand_logo.png
var brandLogoPNG []byte

var brandLogoImgID = winui.ImageID("builtin://watchit_brand_logo_w")
