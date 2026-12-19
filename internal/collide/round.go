package collide

import (
	"math"

	pcollide "github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
)

// circle is the circle inscribed in an item's box, reckoned in float64.
type circle struct{ x, y, r float64 }

// rect is a box reckoned in float64.
type rect struct{ l, t, r, b float64 }

// circleOf is the circle inscribed in box, taken whole however it wraps, and how far its
// coordinates reach, against which float32's rounding of where it lies is measured.
func circleOf(box *plane.AABB) (circle, float64) {
	w, h := float64(box.Size.X), float64(box.Size.Y)
	c := circle{x: float64(box.TopLeft.X) + w/2, y: float64(box.TopLeft.Y) + h/2, r: min(w, h) / 2}
	return c, max(math.Abs(c.x), math.Abs(c.y)) + max(w, h)/2
}

// rectOf is box taken whole however it wraps, shifted by sx, sy.
func rectOf(box *plane.AABB, sx, sy float64) rect {
	l, t := float64(box.TopLeft.X)+sx, float64(box.TopLeft.Y)+sy
	return rect{l: l, t: t, r: l + float64(box.Size.X), b: t + float64(box.Size.Y)}
}

// shallow reports whether depth lies within float32's rounding of coordinates reaching far: such
// an overlap is touching, as it is between two boxes.
func shallow(depth, far float64) bool { return depth <= far*0x1p-22 }

// roundPenetration is how far a and b interpenetrate where either is the circle inscribed in its
// box, given that the boxes overlap; false when the shapes do not, or by no more than float32's
// rounding of where they lie.
func roundPenetration(a, b *plane.AABB, flags uint8) (geom.Vec, bool) {
	ca, far := circleOf(a)
	cb, farB := circleOf(b)
	far = max(far, farB)
	sx := image(cb.x-ca.x, world(a.TopLeft.X, a.Size.X, a.Overhang.X, b.TopLeft.X, b.Size.X,
		b.Overhang.X))
	sy := image(cb.y-ca.y, world(a.TopLeft.Y, a.Size.Y, a.Overhang.Y, b.TopLeft.Y, b.Size.Y,
		b.Overhang.Y))
	cb.x, cb.y = cb.x+sx, cb.y+sy
	switch {
	case flags&roundB == 0:
		return circleOutOfRect(ca, rectOf(b, sx, sy), far)
	case flags&roundA == 0:
		pen, ok := circleOutOfRect(cb, rectOf(a, 0, 0), far)
		return negate(pen), ok
	default:
		return circleOutOfCircle(ca, cb, far)
	}
}

// world is the length of an axis whose seam either box hangs over, from the box that does; 0
// where neither does, and the boxes then overlap on that axis as they lie.
func world(loA, sizeA, overA, loB, sizeB, overB float32) float64 {
	switch {
	case overA > 0:
		return float64(loA) + float64(sizeA) - float64(overA)
	case overB > 0:
		return float64(loB) + float64(sizeB) - float64(overB)
	}
	return 0
}

// image is the shift that brings a middle d along an axis world long from another to its image
// nearest that other.
func image(d, world float64) float64 {
	switch {
	case world == 0:
		return 0
	case d > world/2:
		return -world
	case d < -world/2:
		return world
	}
	return 0
}

// circleOutOfCircle is the push that parts a from b along the line through their middles.
func circleOutOfCircle(a, b circle, far float64) (geom.Vec, bool) {
	dx, dy := a.x-b.x, a.y-b.y
	d := math.Hypot(dx, dy)
	depth := a.r + b.r - d
	if shallow(depth, far) {
		return geom.Vec{}, false
	}
	if d == 0 { // one middle on the other: to the right, as two boxes lying alike part
		return geom.NewVec(float32(depth), 0), true
	}
	return geom.NewVec(float32(dx/d*depth), float32(dy/d*depth)), true
}

// circleOutOfRect is the push that parts c from b: away from b's point nearest c's middle, or,
// with the middle inside b, out through b's nearest side.
func circleOutOfRect(c circle, b rect, far float64) (geom.Vec, bool) {
	dx, dy := c.x-min(max(c.x, b.l), b.r), c.y-min(max(c.y, b.t), b.b)
	if dx != 0 || dy != 0 {
		d := math.Hypot(dx, dy)
		depth := c.r - d
		if shallow(depth, far) {
			return geom.Vec{}, false
		}
		return geom.NewVec(float32(dx/d*depth), float32(dy/d*depth)), true
	}
	right, left := b.r-c.x+c.r, c.x-b.l+c.r
	down, up := b.b-c.y+c.r, c.y-b.t+c.r
	push, least := geom.NewVec(float32(right), 0), right
	if left < least {
		push, least = geom.NewVec(float32(-left), 0), left
	}
	if down < least {
		push, least = geom.NewVec(0, float32(down)), down
	}
	if up < least {
		push = geom.NewVec(0, float32(-up))
	}
	return push, true
}

// roundOut is the shortest way out of solid box b for c through one of b's open sides, or away
// from a corner where two open sides meet along the radius when c's middle lies past both; with
// none open, the shortest way out at all. False when c does not overlap b.
func roundOut(c circle, b geom.AABB, open pcollide.Sides, far float64) (geom.Vec, bool) {
	l, t := float64(b.TopLeft.X), float64(b.TopLeft.Y)
	r, bt := float64(b.BottomRight.X), float64(b.BottomRight.Y)
	dx, dy := c.x-min(max(c.x, l), r), c.y-min(max(c.y, t), bt)
	d := math.Hypot(dx, dy)
	if shallow(c.r-d, far) {
		return geom.Vec{}, false
	}
	if open == 0 {
		open = pcollide.Left | pcollide.Right | pcollide.Top | pcollide.Bottom
	}
	if dx != 0 && dy != 0 {
		corner := pcollide.Left
		if dx > 0 {
			corner = pcollide.Right
		}
		if dy < 0 {
			corner |= pcollide.Top
		} else {
			corner |= pcollide.Bottom
		}
		if open&corner == corner {
			k := (c.r - d) / d
			return geom.NewVec(float32(dx*k), float32(dy*k)), true
		}
	}
	ways := [4]struct {
		side pcollide.Sides
		v    geom.Vec
		d    float64
	}{
		{pcollide.Left, geom.NewVec(float32(l-c.x-c.r), 0), c.x + c.r - l},
		{pcollide.Right, geom.NewVec(float32(r-c.x+c.r), 0), r - c.x + c.r},
		{pcollide.Top, geom.NewVec(0, float32(t-c.y-c.r)), c.y + c.r - t},
		{pcollide.Bottom, geom.NewVec(0, float32(bt-c.y+c.r)), bt - c.y + c.r},
	}
	best := -1
	for i, w := range ways {
		if open&w.side != 0 && (best < 0 || w.d < ways[best].d) {
			best = i
		}
	}
	return ways[best].v, true
}

// roundWallPush is the way out of wall w for c, square to the wall towards the side c's middle
// is on, or past a free end — away from its nearest point — when that is shorter; false when they
// do not overlap.
func roundWallPush(c circle, w pcollide.FieldWall, far float64) (geom.Vec, bool) {
	ax, ay, bx, by := float64(w.A.X), float64(w.A.Y), float64(w.B.X), float64(w.B.Y)
	vx, vy := bx-ax, by-ay
	length := math.Hypot(vx, vy)
	dx, dy := 1.0, 0.0
	if length > 0 {
		dx, dy = vx/length, vy/length
	}
	nx, ny := -dy, dx
	half, h := length/2, float64(w.Half)
	cx, cy := c.x-(ax+bx)/2, c.y-(ay+by)/2
	s, t := cx*nx+cy*ny, cx*dx+cy*dy
	past, off := max(math.Abs(t)-half, 0), max(math.Abs(s)-h, 0)
	d := math.Hypot(past, off)
	if shallow(c.r-d, far) {
		return geom.Vec{}, false
	}
	side, end, way := 1.0, pcollide.EndA, -1.0
	if s <= 0 { // a middle on the line goes back across it, as a box's does
		side = -1
	}
	if t > 0 {
		end, way = pcollide.EndB, 1
	}
	across := c.r + h - math.Abs(s)
	if w.Open&end != 0 {
		if past > 0 && off > 0 {
			k := (c.r - d) / d
			alongK, acrossK := way*past*k, side*off*k
			return geom.NewVec(float32(alongK*dx+acrossK*nx), float32(alongK*dy+acrossK*ny)), true
		}
		if along := c.r + half - math.Abs(t); along < across {
			return geom.NewVec(float32(way*along*dx), float32(way*along*dy)), true
		}
	}
	return geom.NewVec(float32(side*across*nx), float32(side*across*ny)), true
}
