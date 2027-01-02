package paddleocr

import (
	"cmp"
	"math"
	"slices"
)

// The model that finds lines says for each point of the page how likely it lies in the middle of a line. Points that hang
// together are one line, and the line is as large as the smallest box, turned as it may be, around them, and a bit more.

type point struct{ x, y float64 }

// box is a rectangle, turned by an angle: its middle, how long it is along the line and how high.
type box struct {
	middle     point
	long, high float64
	angle      float64 // of the line, in radians; 0 runs to the right, and it goes on downwards
}

const (
	inLine     = 0.2  // how likely a point has to be
	isLine     = 0.45 // and all points of a line together
	wider      = 1.4  // how much more than the points a line takes, as the model was taught
	smallest   = 3.0  // of a line, in points of the map
	mostOfThem = 3000
)

// lines finds the lines in the map.
func lines(likely []float32, width, height int) (out []box) {
	seen := make([]bool, len(likely))
	var todo []int
	for from := range likely {
		if seen[from] || likely[from] < inLine {
			continue
		}
		seen[from] = true
		todo = append(todo[:0], from)
		var edge []point
		sum, n := 0.0, 0
		for len(todo) > 0 {
			at := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			x, y := at%width, at/width
			sum += float64(likely[at])
			n++
			inside := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if x+dx < 0 || x+dx >= width || y+dy < 0 || y+dy >= height {
						continue
					}
					next := at + dy*width + dx
					if likely[next] < inLine {
						continue
					}
					inside++
					if !seen[next] {
						seen[next] = true
						todo = append(todo, next)
					}
				}
			}
			if inside < 9 {
				edge = append(edge, point{float64(x) + 0.5, float64(y) + 0.5})
			}
		}
		if sum/float64(n) < isLine {
			continue
		}
		b := around(hull(edge))
		if b.high < smallest || b.long < smallest {
			continue
		}
		more := b.long * b.high * wider / (2 * (b.long + b.high))
		b.long, b.high = b.long+2*more, b.high+2*more
		if out = append(out, b); len(out) == mostOfThem {
			break
		}
	}
	settle(out)
	return out
}

// settle gives what is no longer than a letter or two the direction of the other lines. A 1 is higher than it is long, and
// is no line that runs down the page all the same.
func settle(all []box) {
	runsDown := func(b box) bool { return math.Abs(math.Sin(b.angle)) > math.Sqrt2/2 }
	var others []box
	for _, b := range all {
		if b.long >= 2*b.high {
			others = append(others, b)
		}
	}
	if len(others) == 0 {
		return
	}
	slices.SortFunc(others, func(a, b box) int { return cmp.Compare(a.high, b.high) })
	usual, down := others[len(others)/2].high, 0.0
	for _, b := range others {
		if runsDown(b) {
			down += b.long
		} else {
			down -= b.long
		}
	}
	for i := range all {
		if b := &all[i]; b.long < 1.8*usual && b.long < 2*b.high && runsDown(*b) != (down > 0) {
			b.long, b.high, b.angle = b.high, b.long, math.Remainder(b.angle+math.Pi/2, math.Pi)
		}
	}
}

// hull is the smallest polygon without a dent around the points.
func hull(all []point) []point {
	if len(all) < 3 {
		return all
	}
	slices.SortFunc(all, func(a, b point) int { return cmp.Or(cmp.Compare(a.x, b.x), cmp.Compare(a.y, b.y)) })
	left := func(a, b, c point) bool { return (b.x-a.x)*(c.y-a.y)-(b.y-a.y)*(c.x-a.x) > 0 }
	half := func(all []point) (out []point) {
		for _, p := range all {
			for len(out) > 1 && !left(out[len(out)-2], out[len(out)-1], p) {
				out = out[:len(out)-1]
			}
			out = append(out, p)
		}
		return out[:len(out)-1]
	}
	lower := half(all)
	slices.Reverse(all)
	return append(lower, half(all)...)
}

// around is the smallest rectangle around a polygon. One side of it lies on a side of the polygon.
func around(all []point) (best box) {
	area := math.Inf(1)
	for i, a := range all {
		b := all[(i+1)%len(all)]
		if a == b {
			continue
		}
		angle := math.Atan2(b.y-a.y, b.x-a.x)
		sin, cos := math.Sincos(angle)
		minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, p := range all {
			u, v := p.x*cos+p.y*sin, p.y*cos-p.x*sin
			minU, maxU, minV, maxV = min(minU, u), max(maxU, u), min(minV, v), max(maxV, v)
		}
		if size := (maxU - minU) * (maxV - minV); size < area {
			area = size
			u, v := (minU+maxU)/2, (minV+maxV)/2
			best = box{middle: point{u*cos - v*sin, u*sin + v*cos}, long: maxU - minU, high: maxV - minV, angle: angle}
		}
	}
	// A line is longer than it is high, and runs to the right. What stands upright is read from the top.
	if best.high > 1.5*best.long || best.high > best.long && math.Abs(math.Sin(best.angle)) > math.Sqrt2/2 {
		best.long, best.high, best.angle = best.high, best.long, best.angle+math.Pi/2
	}
	best.angle = math.Remainder(best.angle, math.Pi)
	if best.angle == -math.Pi/2 {
		best.angle = math.Pi / 2
	}
	return best
}
