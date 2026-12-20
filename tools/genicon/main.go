package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	srcPath := filepath.Join("tools", "genicon", "source_logo.jpg")
	f, err := os.Open(srcPath)
	if err != nil {
		panic(fmt.Errorf("open %s: %w", srcPath, err))
	}
	defer f.Close()

	srcImg, _, err := image.Decode(f)
	if err != nil {
		panic(fmt.Errorf("decode %s: %w", srcPath, err))
	}

	if err := os.MkdirAll("assets", 0o755); err != nil {
		panic(err)
	}
	if err := os.MkdirAll(filepath.Join("internal", "app"), 0o755); err != nil {
		panic(err)
	}

	// 1. Android full-bleed square icon (512x512, no double rounding)
	androidImg := resizeCrop(srcImg, 512, 0.0)
	if err := writePNG(filepath.Join("assets", "watchit.png"), androidImg); err != nil {
		panic(err)
	}

	// 2. macOS squircle Dock icon (1024x1024, ~7% transparent margin + subtle glass rim)
	macImg := makeSquircleIcon(resizeCrop(srcImg, 1024, 0.0), 0.07, 0.22, true)
	if err := writePNG(filepath.Join("assets", "watchit_macos.png"), macImg); err != nil {
		panic(err)
	}

	// 3. Windows multi-size PNG-in-ICO (rounded squircle with ~3% margin)
	winMaster := makeSquircleIcon(resizeCrop(srcImg, 512, 0.0), 0.03, 0.22, true)
	sizes := []int{256, 64, 48, 32, 16}
	pngFrames := make([][]byte, len(sizes))
	for i, sz := range sizes {
		resized := resizeNRGBA(winMaster, sz)
		var buf bytes.Buffer
		if err := png.Encode(&buf, resized); err != nil {
			panic(err)
		}
		pngFrames[i] = buf.Bytes()
	}
	icoData := buildICO(sizes, pngFrames)
	if err := os.WriteFile(filepath.Join("assets", "watchit.ico"), icoData, 0o644); err != nil {
		panic(err)
	}

	// 4. Embedded in-app navbar emblem (160x160, tightly cropped around the Glass "W")
	brandImg := resizeCrop(srcImg, 160, 0.09)
	brandPath := filepath.Join("internal", "app", "brand_logo.png")
	if err := writePNG(brandPath, brandImg); err != nil {
		panic(err)
	}

	fmt.Printf("Generated assets/watchit.png, assets/watchit_macos.png, assets/watchit.ico (%d bytes), and %s\n", len(icoData), brandPath)
}

func writePNG(path string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// resizeCrop center-crops src to a square, trims cropMargin on each side, and area/bilinear-resamples to dstSize x dstSize.
func resizeCrop(src image.Image, dstSize int, cropMargin float64) *image.NRGBA {
	b := src.Bounds()
	sw := float64(b.Dx())
	sh := float64(b.Dy())
	side := sw
	if sh < side {
		side = sh
	}
	trimmed := side * (1.0 - 2.0*cropMargin)
	if trimmed < 1 {
		trimmed = 1
	}
	x0 := float64(b.Min.X) + (sw-trimmed)*0.5
	y0 := float64(b.Min.Y) + (sh-trimmed)*0.5

	dst := image.NewNRGBA(image.Rect(0, 0, dstSize, dstSize))
	ratio := trimmed / float64(dstSize)

	if ratio >= 1.5 {
		// Box-filter supersampling for crisp downscaling
		steps := int(math.Ceil(ratio))
		if steps > 4 {
			steps = 4
		}
		invSamples := 1.0 / float64(steps*steps)
		for dy := 0; dy < dstSize; dy++ {
			for dx := 0; dx < dstSize; dx++ {
				var sr, sg, sb, sa float64
				for sy := 0; sy < steps; sy++ {
					py := y0 + (float64(dy)+(float64(sy)+0.5)/float64(steps))*ratio
					for sx := 0; sx < steps; sx++ {
						px := x0 + (float64(dx)+(float64(sx)+0.5)/float64(steps))*ratio
						r, g, b, a := sampleBilinear(src, px, py)
						sr += r * a
						sg += g * a
						sb += b * a
						sa += a
					}
				}
				avgA := sa * invSamples
				if avgA > 0.001 {
					dst.SetNRGBA(dx, dy, color.NRGBA{
						R: clampByte((sr * invSamples / avgA) * 255.0),
						G: clampByte((sg * invSamples / avgA) * 255.0),
						B: clampByte((sb * invSamples / avgA) * 255.0),
						A: clampByte(avgA * 255.0),
					})
				}
			}
		}
		return dst
	}

	for dy := 0; dy < dstSize; dy++ {
		py := y0 + (float64(dy)+0.5)*ratio
		for dx := 0; dx < dstSize; dx++ {
			px := x0 + (float64(dx)+0.5)*ratio
			r, g, bl, a := sampleBilinear(src, px, py)
			dst.SetNRGBA(dx, dy, color.NRGBA{
				R: clampByte(r * 255.0),
				G: clampByte(g * 255.0),
				B: clampByte(bl * 255.0),
				A: clampByte(a * 255.0),
			})
		}
	}
	return dst
}

func resizeNRGBA(src *image.NRGBA, dstSize int) *image.NRGBA {
	if src.Bounds().Dx() == dstSize && src.Bounds().Dy() == dstSize {
		return src
	}
	return resizeCrop(src, dstSize, 0.0)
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

	clampX := func(v int) int {
		if v < bnd.Min.X {
			return bnd.Min.X
		}
		if v >= bnd.Max.X {
			return bnd.Max.X - 1
		}
		return v
	}
	clampY := func(v int) int {
		if v < bnd.Min.Y {
			return bnd.Min.Y
		}
		if v >= bnd.Max.Y {
			return bnd.Max.Y - 1
		}
		return v
	}

	cx0, cx1 := clampX(x0), clampX(x1)
	cy0, cy1 := clampY(y0), clampY(y1)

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

// makeSquircleIcon masks src into a smooth rounded square with transparent margin and optional specular rim.
func makeSquircleIcon(src *image.NRGBA, margin, cornerFrac float64, addRim bool) *image.NRGBA {
	n := src.Bounds().Dx()
	dst := image.NewNRGBA(image.Rect(0, 0, n, n))
	fn := float64(n)
	half := 1.0 - 2.0*margin
	rad := half * cornerFrac * 2.0
	aa := 2.2 / fn

	for py := 0; py < n; py++ {
		ny := (float64(py)+0.5)/fn*2.0 - 1.0
		// Map tile coords back into src [0, n] so the full image fills the squircle cleanly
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
