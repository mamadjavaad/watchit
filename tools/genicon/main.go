package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	srcPath := filepath.Join("tools", "genicon", "source_logo.png")
	f, err := os.Open(srcPath)
	if err != nil {
		panic(fmt.Errorf("open %s: %w", srcPath, err))
	}
	defer f.Close()

	srcImg, err := png.Decode(f)
	if err != nil {
		panic(fmt.Errorf("decode %s: %w", srcPath, err))
	}

	if err := os.MkdirAll("assets", 0o755); err != nil {
		panic(err)
	}
	if err := os.MkdirAll(filepath.Join("internal", "app"), 0o755); err != nil {
		panic(err)
	}

	// Auto-trim transparent padding around the Sculpted Glass "W"
	trimmed := trimAlpha(srcImg, 0.015)

	// 1. High-resolution transparent in-app logo (512x320, exact 1.6:1 aspect, zero background box)
	brandImg := fitTransparent(trimmed, 512, 320, 0.96)
	brandPath := filepath.Join("internal", "app", "brand_logo.png")
	if err := writePNG(brandPath, brandImg); err != nil {
		panic(err)
	}

	// 2. Full-bleed 1024x1024 master app icon (149° Midnight Indigo #192247 -> Crimson-Plum #210e17 + Glass W at ~84% width)
	master := composeMasterIcon(trimmed, 1024, 0.84)

	// 3. Android full-bleed launcher icon (512x512 PNG, no double-rounding)
	androidImg := resizeRect(master, 512, 512)
	if err := writePNG(filepath.Join("assets", "watchit.png"), androidImg); err != nil {
		panic(err)
	}

	// 4. macOS Dock squircle icon (1024x1024 PNG, ~7% transparent margin + subtle glass rim)
	macImg := makeSquircleIcon(master, 0.07, 0.22, true)
	if err := writePNG(filepath.Join("assets", "watchit_macos.png"), macImg); err != nil {
		panic(err)
	}

	// 5. High-DPI Windows ICO: 256px PNG + uncompressed 32-bit BGRA DIB BMP frames for every Explorer/Taskbar DPI size
	winMaster := makeSquircleIcon(master, 0.025, 0.22, true)
	sizes := []int{256, 128, 96, 64, 48, 40, 32, 24, 16}
	frames := make([][]byte, len(sizes))
	for i, sz := range sizes {
		resized := resizeRect(winMaster, sz, sz)
		if sz == 256 {
			var buf bytes.Buffer
			if err := png.Encode(&buf, resized); err != nil {
				panic(err)
			}
			frames[i] = buf.Bytes()
		} else {
			frames[i] = encodeBMP32ICOFrame(resized)
		}
	}
	icoData := buildICO(sizes, frames)
	if err := os.WriteFile(filepath.Join("assets", "watchit.ico"), icoData, 0o644); err != nil {
		panic(err)
	}

	fmt.Printf("Generated assets/watchit.png, assets/watchit_macos.png, assets/watchit.ico (%d bytes, %d sizes), and %s\n", len(icoData), len(sizes), brandPath)
}

func writePNG(path string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func trimAlpha(src image.Image, padFrac float64) *image.NRGBA {
	b := src.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X, b.Min.Y
	found := false

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			if c.A > 6 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
				found = true
			}
		}
	}
	if !found {
		return resizeRect(src, b.Dx(), b.Dy())
	}

	tw := maxX - minX + 1
	th := maxY - minY + 1
	pad := int(math.Round(float64(maxInt(tw, th)) * padFrac))
	x0 := maxInt(b.Min.X, minX-pad)
	y0 := maxInt(b.Min.Y, minY-pad)
	x1 := minInt(b.Max.X, maxX+1+pad)
	y1 := minInt(b.Max.Y, maxY+1+pad)

	dst := image.NewNRGBA(image.Rect(0, 0, x1-x0, y1-y0))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			dst.SetNRGBA(x-x0, y-y0, c)
		}
	}
	return dst
}

// fitTransparent scales src proportionally to fit inside dstW x dstH (at fillFrac) centered on a transparent canvas.
func fitTransparent(src *image.NRGBA, dstW, dstH int, fillFrac float64) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	scale := math.Min((float64(dstW)*fillFrac)/sw, (float64(dstH)*fillFrac)/sh)
	fitW := maxInt(1, int(math.Round(sw*scale)))
	fitH := maxInt(1, int(math.Round(sh*scale)))
	scaled := resizeRect(src, fitW, fitH)

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	ox := (dstW - fitW) / 2
	oy := (dstH - fitH) / 2
	for y := 0; y < fitH; y++ {
		for x := 0; x < fitW; x++ {
			dst.SetNRGBA(ox+x, oy+y, scaled.NRGBAAt(x, y))
		}
	}
	return dst
}

// composeMasterIcon renders WatchIt's signature 149° Midnight Indigo -> Crimson-Plum gradient
// with soft dual ambient studio glow and composites the trimmed Glass "W" cleanly centered.
func composeMasterIcon(trimmed *image.NRGBA, n int, logoWidthFrac float64) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, n, n))
	fn := float64(n)

	// 149° CSS angle unit vector (sin 149°, -cos 149°)
	ang := 149.0 * math.Pi / 180.0
	ux, uy := math.Sin(ang), -math.Cos(ang)
	halfLen := (math.Abs(ux) + math.Abs(uy)) * 0.5

	for py := 0; py < n; py++ {
		ny := (float64(py)+0.5)/fn - 0.5
		for px := 0; px < n; px++ {
			nx := (float64(px)+0.5)/fn - 0.5
			proj := (nx*ux + ny*uy) / halfLen
			t := clamp01((proj + 1.0) * 0.5 / 0.9686)

			// #192247 (25, 34, 71) -> #210e17 (33, 14, 23)
			r := lerp(25, 33, t)
			g := lerp(34, 14, t)
			b := lerp(71, 23, t)

			// Subtle indigo studio glow behind left wing of W
			dl := math.Hypot((nx+0.24)*1.45, (ny+0.02)*1.6)
			gl := math.Exp(-dl * dl * 4.2)
			r += gl * 36.0
			g += gl * 58.0
			b += gl * 142.0

			// Subtle crimson-rose studio glow behind right wing of W
			dr := math.Hypot((nx-0.24)*1.45, (ny-0.02)*1.6)
			gr := math.Exp(-dr * dr * 4.2)
			r += gr * 124.0
			g += gr * 22.0
			b += gr * 54.0

			// Very soft vignette at extreme corners for luxury depth
			dv := math.Hypot(nx*1.35, ny*1.35)
			vig := clamp01(1.0 - 0.16*dv*dv)
			r *= vig
			g *= vig
			b *= vig

			dst.SetNRGBA(px, py, color.NRGBA{
				R: clampByte(r),
				G: clampByte(g),
				B: clampByte(b),
				A: 255,
			})
		}
	}

	// Composite the trimmed Glass "W" centered at logoWidthFrac of icon width
	sb := trimmed.Bounds()
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	scale := (float64(n) * logoWidthFrac) / sw
	if sh*scale > float64(n)*0.72 {
		scale = (float64(n) * 0.72) / sh
	}
	lw := maxInt(1, int(math.Round(sw*scale)))
	lh := maxInt(1, int(math.Round(sh*scale)))
	logo := resizeRect(trimmed, lw, lh)

	ox := (n - lw) / 2
	oy := (n - lh) / 2
	for y := 0; y < lh; y++ {
		for x := 0; x < lw; x++ {
			fg := logo.NRGBAAt(x, y)
			if fg.A == 0 {
				continue
			}
			bg := dst.NRGBAAt(ox+x, oy+y)
			fa := float64(fg.A) / 255.0
			inv := 1.0 - fa
			dst.SetNRGBA(ox+x, oy+y, color.NRGBA{
				R: clampByte(float64(fg.R)*fa + float64(bg.R)*inv),
				G: clampByte(float64(fg.G)*fa + float64(bg.G)*inv),
				B: clampByte(float64(fg.B)*fa + float64(bg.B)*inv),
				A: 255,
			})
		}
	}
	return dst
}

// resizeRect performs smooth area-averaging when downscaling and bilinear filtering otherwise.
func resizeRect(src image.Image, dstW, dstH int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	rx := sw / float64(dstW)
	ry := sh / float64(dstH)
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))

	stepsX := maxInt(1, minInt(6, int(math.Ceil(rx))))
	stepsY := maxInt(1, minInt(6, int(math.Ceil(ry))))
	invSamples := 1.0 / float64(stepsX*stepsY)

	for dy := 0; dy < dstH; dy++ {
		for dx := 0; dx < dstW; dx++ {
			var sr, sg, sbSum, sa float64
			for sy := 0; sy < stepsY; sy++ {
				py := float64(sb.Min.Y) + (float64(dy)+(float64(sy)+0.5)/float64(stepsY))*ry
				for sx := 0; sx < stepsX; sx++ {
					px := float64(sb.Min.X) + (float64(dx)+(float64(sx)+0.5)/float64(stepsX))*rx
					r, g, b, a := sampleBilinear(src, px, py)
					sr += r * a
					sg += g * a
					sbSum += b * a
					sa += a
				}
			}
			avgA := sa * invSamples
			if avgA > 0.001 {
				dst.SetNRGBA(dx, dy, color.NRGBA{
					R: clampByte((sr * invSamples / avgA) * 255.0),
					G: clampByte((sg * invSamples / avgA) * 255.0),
					B: clampByte((sbSum * invSamples / avgA) * 255.0),
					A: clampByte(avgA * 255.0),
				})
			}
		}
	}
	return dst
}

func sampleBilinear(img image.Image, x, y float64) (r, g, b, a float64) {
	bnd := img.Bounds()
	x -= 0.5
	y -= 0.5
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	x1 := x0 + 1
	y1 := y0 + 1

	cx0 := clampInt(x0, bnd.Min.X, bnd.Max.X-1)
	cx1 := clampInt(x1, bnd.Min.X, bnd.Max.X-1)
	cy0 := clampInt(y0, bnd.Min.Y, bnd.Max.Y-1)
	cy1 := clampInt(y1, bnd.Min.Y, bnd.Max.Y-1)

	get := func(ix, iy int) (float64, float64, float64, float64) {
		c := color.NRGBAModel.Convert(img.At(ix, iy)).(color.NRGBA)
		return float64(c.R) / 255.0, float64(c.G) / 255.0, float64(c.B) / 255.0, float64(c.A) / 255.0
	}

	r00, g00, b00, a00 := get(cx0, cy0)
	r10, g10, b10, a10 := get(cx1, cy0)
	r01, g01, b01, a01 := get(cx0, cy1)
	r11, g11, b11, a11 := get(cx1, cy1)

	w00 := (1 - fx) * (1 - fy)
	w10 := fx * (1 - fy)
	w01 := (1 - fx) * fy
	w11 := fx * fy

	a = a00*w00 + a10*w10 + a01*w01 + a11*w11
	if a <= 0.0001 {
		return 0, 0, 0, 0
	}
	r = (r00*a00*w00 + r10*a10*w10 + r01*a01*w01 + r11*a11*w11) / a
	g = (g00*a00*w00 + g10*a10*w10 + g01*a01*w01 + g11*a11*w11) / a
	b = (b00*a00*w00 + b10*a10*w10 + b01*a01*w01 + b11*a11*w11) / a
	return r, g, b, a
}

// makeSquircleIcon masks src into a smooth rounded square with transparent margin and optional specular glass rim.
func makeSquircleIcon(src *image.NRGBA, margin, cornerFrac float64, addRim bool) *image.NRGBA {
	n := src.Bounds().Dx()
	dst := image.NewNRGBA(image.Rect(0, 0, n, n))
	fn := float64(n)
	half := 1.0 - 2.0*margin
	rad := half * cornerFrac * 2.0
	aa := 2.2 / fn

	for py := 0; py < n; py++ {
		ny := (float64(py)+0.5)/fn*2.0 - 1.0
		sy := ((ny + half) / (2.0 * half)) * fn
		for px := 0; px < n; px++ {
			nx := (float64(px)+0.5)/fn*2.0 - 1.0
			d := sdRoundedBox(nx, ny, half, half, rad)
			alpha := smoothstep(aa, -aa, d)
			if alpha <= 0.001 {
				continue
			}
			sx := ((nx + half) / (2.0 * half)) * fn
			r, g, b, _ := sampleBilinear(src, sx, sy)
			r *= 255.0
			g *= 255.0
			b *= 255.0

			if addRim {
				rimW := 0.012
				rim := math.Exp(-math.Pow(d/rimW, 2))
				topSpec := clamp01(1.0 - (ny+half)/(2.0*half))
				rimAmt := rim * (0.12 + 0.24*topSpec)
				r = lerp(r, 220, rimAmt)
				g = lerp(g, 228, rimAmt)
				b = lerp(b, 255, rimAmt)
			}

			dst.SetNRGBA(px, py, color.NRGBA{
				R: clampByte(r),
				G: clampByte(g),
				B: clampByte(b),
				A: clampByte(alpha * 255.0),
			})
		}
	}
	return dst
}

// encodeBMP32ICOFrame writes a standard uncompressed 32-bit BGRA bottom-up DIB + 1-bpp AND mask for Windows ICO.
func encodeBMP32ICOFrame(img *image.NRGBA) []byte {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	andRowBytes := ((w + 31) / 32) * 4

	var buf bytes.Buffer
	// BITMAPINFOHEADER (40 bytes)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(40))                   // biSize
	_ = binary.Write(&buf, binary.LittleEndian, int32(w))                     // biWidth
	_ = binary.Write(&buf, binary.LittleEndian, int32(h*2))                   // biHeight (XOR + AND)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))                    // biPlanes
	_ = binary.Write(&buf, binary.LittleEndian, uint16(32))                   // biBitCount
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                    // biCompression (BI_RGB)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(w*h*4+andRowBytes*h))  // biSizeImage
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))                     // biXPelsPerMeter
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))                     // biYPelsPerMeter
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                    // biClrUsed
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                    // biClrImportant

	// Bottom-up BGRA pixel rows
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			buf.WriteByte(c.B)
			buf.WriteByte(c.G)
			buf.WriteByte(c.R)
			buf.WriteByte(c.A)
		}
	}

	// Bottom-up 1-bpp AND mask (1 = fully transparent, 0 = opaque/alpha-blended)
	row := make([]byte, andRowBytes)
	for y := h - 1; y >= 0; y-- {
		clear(row)
		for x := 0; x < w; x++ {
			if img.NRGBAAt(x, y).A == 0 {
				row[x/8] |= 1 << (7 - uint(x%8))
			}
		}
		buf.Write(row)
	}
	return buf.Bytes()
}

func sdRoundedBox(px, py, bx, by, r float64) float64 {
	qx := math.Abs(px) - (bx - r)
	qy := math.Abs(py) - (by - r)
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - r
}

func buildICO(sizes []int, frames [][]byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(sizes)))

	offset := uint32(6 + 16*len(sizes))
	for i, sz := range sizes {
		bSize := byte(sz)
		if sz >= 256 {
			bSize = 0
		}
		buf.WriteByte(bSize)
		buf.WriteByte(bSize)
		buf.WriteByte(0)
		buf.WriteByte(0)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(frames[i])))
		_ = binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(frames[i]))
	}
	for _, f := range frames {
		buf.Write(f)
	}
	return buf.Bytes()
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func smoothstep(e0, e1, x float64) float64 {
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
