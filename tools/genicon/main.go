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
	if err := os.MkdirAll("assets", 0o755); err != nil {
		panic(err)
	}

	const hiRes = 1024
	hi := renderHiRes(hiRes)

	sizes := []int{256, 64, 48, 32, 16}
	pngFrames := make([][]byte, len(sizes))

	for i, sz := range sizes {
		img := downsample(hi, sz)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			panic(err)
		}
		pngFrames[i] = buf.Bytes()
		if sz == 256 {
			if err := os.WriteFile(filepath.Join("assets", "watchit.png"), pngFrames[i], 0o644); err != nil {
				panic(err)
			}
		}
	}

	icoData := buildICO(sizes, pngFrames)
	if err := os.WriteFile(filepath.Join("assets", "watchit.ico"), icoData, 0o644); err != nil {
		panic(err)
	}
	fmt.Printf("Generated assets/watchit.ico (%d bytes) and assets/watchit.png\n", len(icoData))
}

func renderHiRes(n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	fn := float64(n)

	for py := 0; py < n; py++ {
		for px := 0; px < n; px++ {
			// Normalized coords in [-1, 1]
			x := (float64(px)+0.5)/fn*2.0 - 1.0
			y := (float64(py)+0.5)/fn*2.0 - 1.0

			// Outer rounded-square squircle SDF
			dTile := sdRoundedBox(x, y, 0.88, 0.88, 0.24)
			tileAlpha := smoothstep(0.014, -0.014, dTile)
			if tileAlpha <= 0.001 {
				continue
			}

			// Deep cinema obsidian gradient + radial red/coral studio glow
			tY := clamp01((y + 0.88) / 1.76)
			r := lerp(18, 10, tY)
			g := lerp(20, 11, tY)
			b := lerp(30, 16, tY)

			// Central crimson radial backlight
			distGlow := math.Hypot(x*0.95, (y+0.05)*1.05)
			glow := math.Exp(-distGlow * distGlow * 2.6)
			r += glow * 215.0
			g += glow * 24.0
			b += glow * 34.0

			// Warm coral secondary highlight at top-left
			distHi := math.Hypot(x+0.32, y+0.38)
			hiGlow := math.Exp(-distHi * distHi * 3.8)
			r += hiGlow * 45.0
			g += hiGlow * 32.0
			b += hiGlow * 28.0

			// Specular 1px-equivalent rim stroke on tile border
			rim := math.Exp(-math.Pow(dTile/0.022, 2))
			topSpec := clamp01(1.0 - (y+0.88)/1.4)
			rimAmt := rim * (0.14 + 0.30*topSpec)
			r = lerp(r, 255, rimAmt)
			g = lerp(g, 255, rimAmt)
			b = lerp(b, 255, rimAmt)

			// Stylized inner glowing cinema ring / film frame accent
			dRing := math.Abs(sdRoundedBox(x, y, 0.68, 0.68, 0.17))
			ringAmt := smoothstep(0.026, 0.0, dRing) * 0.42
			r = lerp(r, 255, ringAmt*0.85)
			g = lerp(g, 62, ringAmt)
			b = lerp(b, 74, ringAmt)

			// Rounded Play-Triangle prism in center (slightly shifted right for optical balance)
			dPlay := sdRoundedTriangle(x-0.04, y, 0.42, 0.055)
			playAlpha := smoothstep(0.015, -0.015, dPlay)

			// Soft drop shadow beneath play icon
			dShadow := sdRoundedTriangle(x-0.04, y-0.035, 0.44, 0.07)
			shAlpha := smoothstep(0.09, -0.02, dShadow) * 0.45
			r *= (1.0 - shAlpha)
			g *= (1.0 - shAlpha)
			b *= (1.0 - shAlpha)

			if playAlpha > 0 {
				// Crisp white-to-silver vertical sheen on play prism
				pt := clamp01((y + 0.42) / 0.84)
				pr := lerp(255, 226, pt)
				pg := lerp(255, 232, pt)
				pb := lerp(255, 242, pt)
				// Subtle crimson-tinted inner rim at bottom of prism
				innerCut := smoothstep(-0.08, 0.0, dPlay)
				pr = lerp(pr, 255, innerCut*0.20)
				pg = lerp(pg, 180, innerCut*0.20)
				pb = lerp(pb, 185, innerCut*0.20)

				r = lerp(r, pr, playAlpha)
				g = lerp(g, pg, playAlpha)
				b = lerp(b, pb, playAlpha)
			}

			img.SetNRGBA(px, py, color.NRGBA{
				R: clampByte(r),
				G: clampByte(g),
				B: clampByte(b),
				A: clampByte(tileAlpha * 255.0),
			})
		}
	}
	return img
}

func sdRoundedBox(x, y, bx, by, r float64) float64 {
	qx := math.Abs(x) - (bx - r)
	qy := math.Abs(y) - (by - r)
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - r
}

// Equilateral-like rightward play triangle centered at origin with rounded corners.
func sdRoundedTriangle(x, y, scale, roundness float64) float64 {
	// Vertices: left-top (-0.65, -0.82), left-bottom (-0.65, 0.82), right-tip (0.95, 0)
	ax, ay := -0.62*scale, -0.82*scale
	bx, by := -0.62*scale, 0.82*scale
	cx, cy := 0.92*scale, 0.0

	d1 := sdSegment(x, y, ax, ay, bx, by)
	d2 := sdSegment(x, y, bx, by, cx, cy)
	d3 := sdSegment(x, y, cx, cy, ax, ay)
	dist := math.Min(d1, math.Min(d2, d3))

	if pointInTri(x, y, ax, ay, bx, by, cx, cy) {
		dist = -dist
	}
	return dist - roundness
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	h := 0.0
	if denom > 0 {
		h = clamp01((pax*bax + pay*bay) / denom)
	}
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func pointInTri(px, py, ax, ay, bx, by, cx, cy float64) bool {
	s1 := (px-bx)*(ay-by) - (ax-bx)*(py-by)
	s2 := (px-cx)*(by-cy) - (bx-cx)*(py-cy)
	s3 := (px-ax)*(cy-ay) - (cx-ax)*(py-ay)
	hasNeg := (s1 < 0) || (s2 < 0) || (s3 < 0)
	hasPos := (s1 > 0) || (s2 > 0) || (s3 > 0)
	return !(hasNeg && hasPos)
}

func downsample(src *image.NRGBA, dstSize int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, dstSize, dstSize))
	srcSize := src.Bounds().Dx()
	scale := srcSize / dstSize
	for y := 0; y < dstSize; y++ {
		for x := 0; x < dstSize; x++ {
			var sumR, sumG, sumB, sumA float64
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					c := src.NRGBAAt(x*scale+sx, y*scale+sy)
					a := float64(c.A) / 255.0
					sumR += float64(c.R) * a
					sumG += float64(c.G) * a
					sumB += float64(c.B) * a
					sumA += float64(c.A)
				}
			}
			cnt := float64(scale * scale)
			avgA := sumA / cnt
			if avgA > 0.5 {
				alphaNorm := avgA / 255.0
				dst.SetNRGBA(x, y, color.NRGBA{
					R: clampByte((sumR / cnt) / alphaNorm),
					G: clampByte((sumG / cnt) / alphaNorm),
					B: clampByte((sumB / cnt) / alphaNorm),
					A: clampByte(avgA),
				})
			}
		}
	}
	return dst
}

func buildICO(sizes []int, frames [][]byte) []byte {
	var buf bytes.Buffer
	// ICONDIR header: reserved=0, type=1 (icon), count=len(sizes)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(sizes)))

	offset := uint32(6 + 16*len(sizes))
	for i, sz := range sizes {
		bSize := byte(sz)
		if sz >= 256 {
			bSize = 0
		}
		buf.WriteByte(bSize)                                                  // bWidth
		buf.WriteByte(bSize)                                                  // bHeight
		buf.WriteByte(0)                                                      // bColorCount
		buf.WriteByte(0)                                                      // bReserved
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))                // wPlanes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))               // wBitCount
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(frames[i])))   // dwBytesInRes
		_ = binary.Write(&buf, binary.LittleEndian, offset)                   // dwImageOffset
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
