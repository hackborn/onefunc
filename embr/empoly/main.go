package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

type Point struct {
	X, Y float64
}

type Rasterizer struct {
	width, height int
	area          []float64
	cover         []float64
}

func NewRasterizer(width, height int) *Rasterizer {
	return &Rasterizer{
		width:  width,
		height: height,
		area:   make([]float64, width),
		cover:  make([]float64, width),
	}
}

// FillPolygon renders any simple or self-intersecting closed polygon into an
// *image.NRGBA buffer using exact analytic scanline coverage.
func (r *Rasterizer) FillPolygon(img *image.NRGBA, pts []Point, col color.NRGBA, evenOdd bool) {
	if len(pts) < 3 {
		return
	}
	w, h := r.width, r.height
	if img.Bounds().Dx() < w || img.Bounds().Dy() < h {
		return
	}

	fillA := float64(col.A) / 255.0
	if fillA <= 0 {
		return
	}
	srcR := float64(col.R) / 255.0
	srcG := float64(col.G) / 255.0
	srcB := float64(col.B) / 255.0

	type rowSeg struct {
		x0, y0, x1, y1 float64
	}
	rows := make([][]rowSeg, h)

	n := len(pts)
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		if p0.Y == p1.Y {
			continue
		}

		yMin := math.Min(p0.Y, p1.Y)
		yMax := math.Max(p0.Y, p1.Y)

		yStart := int(math.Floor(yMin))
		yEnd := int(math.Floor(yMax))
		if yEnd < 0 || yStart >= h {
			continue
		}
		if yStart < 0 {
			yStart = 0
		}
		if yEnd >= h {
			yEnd = h - 1
		}

		dx := p1.X - p0.X
		dy := p1.Y - p0.Y

		for y := yStart; y <= yEnd; y++ {
			fy0 := float64(y)
			fy1 := float64(y + 1)

			var ya, yb, xa, xb float64
			if p0.Y <= p1.Y {
				ya = math.Max(p0.Y, fy0)
				yb = math.Min(p1.Y, fy1)
			} else {
				ya = math.Min(p0.Y, fy1)
				yb = math.Max(p1.Y, fy0)
			}

			if ya == yb {
				continue
			}

			ta := (ya - p0.Y) / dy
			tb := (yb - p0.Y) / dy
			xa = p0.X + dx*ta
			xb = p0.X + dx*tb

			rows[y] = append(rows[y], rowSeg{
				x0: xa, y0: ya,
				x1: xb, y1: yb,
			})
		}
	}

	stride := img.Stride
	pix := img.Pix

	for y := 0; y < h; y++ {
		segs := rows[y]
		if len(segs) == 0 {
			continue
		}

		for i := 0; i < w; i++ {
			r.area[i] = 0
			r.cover[i] = 0
		}
		var leftCover float64

		for _, s := range segs {
			r.addRowSegment(s.x0, s.y0, s.x1, s.y1, w, &leftCover)
		}

		acc := leftCover
		rowOffset := y * stride

		for x := 0; x < w; x++ {
			cov := acc + r.area[x]
			acc += r.cover[x]

			if cov == 0 {
				continue
			}

			var alpha float64
			if evenOdd {
				mod := math.Mod(math.Abs(cov), 2.0)
				if mod > 1.0 {
					alpha = 2.0 - mod
				} else {
					alpha = mod
				}
			} else {
				alpha = math.Min(1.0, math.Abs(cov))
			}

			sa := alpha * fillA
			if sa <= 0 {
				continue
			}

			idx := rowOffset + x*4
			dr := float64(pix[idx+0]) / 255.0
			dg := float64(pix[idx+1]) / 255.0
			db := float64(pix[idx+2]) / 255.0
			da := float64(pix[idx+3]) / 255.0

			invSa := 1.0 - sa
			outA := sa + da*invSa
			if outA <= 0 {
				pix[idx+0] = 0
				pix[idx+1] = 0
				pix[idx+2] = 0
				pix[idx+3] = 0
				continue
			}

			dstPremulFactor := da * invSa
			pix[idx+0] = clampUint8(((srcR*sa + dr*dstPremulFactor) / outA) * 255.0)
			pix[idx+1] = clampUint8(((srcG*sa + dg*dstPremulFactor) / outA) * 255.0)
			pix[idx+2] = clampUint8(((srcB*sa + db*dstPremulFactor) / outA) * 255.0)
			pix[idx+3] = clampUint8(outA * 255.0)
		}
	}
}

func (r *Rasterizer) addRowSegment(x0, y0, x1, y1 float64, w int, leftCover *float64) {
	dy := y1 - y0
	if dy == 0 {
		return
	}

	if x0 <= 0 && x1 <= 0 {
		*leftCover += dy
		return
	}

	if x0 >= float64(w) && x1 >= float64(w) {
		return
	}

	dx := x1 - x0
	if math.Abs(dx) < 1e-12 {
		col := int(math.Floor(x0))
		if col < 0 {
			*leftCover += dy
			return
		}
		if col >= w {
			return
		}
		fracRight := (float64(col) + 1.0) - x0
		if fracRight < 0 {
			fracRight = 0
		} else if fracRight > 1 {
			fracRight = 1
		}
		r.area[col] += dy * fracRight
		r.cover[col] += dy
		return
	}

	tMin, tMax := 0.0, 1.0
	if dx > 0 {
		if x0 < 0 {
			tMin = -x0 / dx
		}
		if x1 > float64(w) {
			tMax = (float64(w) - x0) / dx
		}
	} else {
		if x0 > float64(w) {
			tMin = (float64(w) - x0) / dx
		}
		if x1 < 0 {
			tMax = -x0 / dx
		}
	}
	if tMax <= tMin {
		return
	}

	xa := x0 + tMin*dx
	xb := x0 + tMax*dx
	if xa < 0 && xb >= 0 {
		*leftCover += (y0 + tMax*dy) - (y0 + tMin*dy)
	}

	cStart := int(math.Floor(math.Min(xa, xb)))
	cEnd := int(math.Floor(math.Max(xa, xb)))
	if cStart < 0 {
		cStart = 0
	}
	if cEnd >= w {
		cEnd = w - 1
	}

	prevT := tMin
	prevX := xa
	prevY := y0 + tMin*dy

	if dx > 0 {
		firstBound := int(math.Floor(xa)) + 1
		for bound := firstBound; bound <= cEnd+1; bound++ {
			bx := float64(bound)
			if bx > xb {
				break
			}
			t := (bx - x0) / dx
			if t > tMax {
				t = tMax
			}
			by := y0 + t*dy
			r.emitSubPiece(prevX, prevY, bx, by, w, leftCover)
			prevT = t
			prevX = bx
			prevY = by
		}
	} else {
		firstBound := int(math.Ceil(xa)) - 1
		for bound := firstBound; bound >= cStart; bound-- {
			bx := float64(bound)
			if bx < xb {
				break
			}
			t := (bx - x0) / dx
			if t > tMax {
				t = tMax
			}
			by := y0 + t*dy
			r.emitSubPiece(prevX, prevY, bx, by, w, leftCover)
			prevT = t
			prevX = bx
			prevY = by
		}
	}

	if prevT < tMax {
		r.emitSubPiece(prevX, prevY, xb, y0+tMax*dy, w, leftCover)
	}
}

func (r *Rasterizer) emitSubPiece(ax, ay, bx, by float64, w int, leftCover *float64) {
	subDy := by - ay
	if subDy == 0 {
		return
	}
	midX := 0.5 * (ax + bx)
	col := int(math.Floor(midX))
	if col < 0 {
		*leftCover += subDy
		return
	}
	if col >= w {
		return
	}
	relX := midX - float64(col)
	if relX < 0 {
		relX = 0
	} else if relX > 1 {
		relX = 1
	}
	r.area[col] += subDy * (1.0 - relX)
	r.cover[col] += subDy
}

func clampUint8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func main() {
	const w, h = 512, 512
	img := image.NewNRGBA(image.Rect(0, 0, w, h))

	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+0] = 255
		img.Pix[i+1] = 255
		img.Pix[i+2] = 255
		img.Pix[i+3] = 255
	}

	r := NewRasterizer(w, h)
	triangle := []Point{
		{X: 460.7, Y: 410.2},
		{X: 205.4, Y: 310.9},
		{X: 180.4, Y: 290.9},
		{X: 163.4, Y: 340.9},
		{X: 95.4, Y: 380.9},
		{X: 240.1, Y: 64.5},
	}
	r.FillPolygon(img, triangle, color.NRGBA{R: 30, G: 110, B: 235, A: 255}, false)

	f, err := os.Create("polygon_nrgba.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
	fmt.Println("Saved polygon_nrgba.png")
}
