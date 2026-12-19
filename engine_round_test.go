package aabbworld_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld"
	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/uid"
)

// putRound puts a round box side by side with its middle at x, y.
func (s *scene) putRound(id uid.UID64, x, y, side float32) *plane.AABB {
	s.items = append(s.items, aabbworld.Item{ID: id,
		Box:  plane.NewAABB(geom.NewVec(x-side/2, y-side/2), side, side),
		Caps: aabbworld.CanCollide | aabbworld.Round})
	return &s.items[len(s.items)-1].Box
}

// middle is the middle of box taken whole, however it wraps.
func middle(box *plane.AABB) (x, y float64) {
	return float64(box.TopLeft.X) + float64(box.Size.X)/2,
		float64(box.TopLeft.Y) + float64(box.Size.Y)/2
}

// gap is how far point x, y lies from box, 0 inside it.
func gap(x, y float64, box *plane.AABB) float64 {
	l, t := float64(box.TopLeft.X), float64(box.TopLeft.Y)
	dx := x - min(max(x, l), l+float64(box.Size.X))
	dy := y - min(max(y, t), t+float64(box.Size.Y))
	return math.Hypot(dx, dy)
}

// fromWall is how far point x, y lies from the rectangle of wall w.
func fromWall(x, y float64, w collide.FieldWall) float64 {
	ax, ay, bx, by := float64(w.A.X), float64(w.A.Y), float64(w.B.X), float64(w.B.Y)
	l := math.Hypot(bx-ax, by-ay)
	dx, dy := (bx-ax)/l, (by-ay)/l
	cx, cy := x-(ax+bx)/2, y-(ay+by)/2
	past := max(math.Abs(cx*dx+cy*dy)-l/2, 0)
	off := max(math.Abs(cx*-dy+cy*dx)-float64(w.Half), 0)
	return math.Hypot(past, off)
}

func about(got, want float64) bool { return math.Abs(got-want) < 1e-3 }

// A box is pushed out of a slanted wall by its reach across it, which grows with the slant; the
// circle in it stands its radius and the wall's half off the wall's line at every angle.
func TestRound_StandsAsFarFromAWallAtEveryAngleWhereABoxStandsFartherAtASlant(t *testing.T) {
	for _, deg := range []float64{0, 30, 45, 90} {
		a := deg * math.Pi / 180
		dx, dy := math.Cos(a), math.Sin(a)
		wall := collide.FieldWall{
			A:    geom.NewVec(float32(500-100*dx), float32(500-100*dy)),
			B:    geom.NewVec(float32(500+100*dx), float32(500+100*dy)),
			Half: 2,
			Cell: 1,
		}
		for _, round := range []bool{true, false} {
			s, _ := slantedScene(t, &slanted{walls: []collide.FieldWall{wall}})
			box := s.putRound(1, float32(500-4*dy), float32(500+4*dx), 10) // 4 off the line
			if !round {
				s.items[0].Caps = aabbworld.CanCollide
			}
			s.tick(nil, nil)
			x, y := middle(box)
			got := (x-500)*-dy + (y-500)*dx
			want := 5.0 + 2
			if !round {
				want = 5*(math.Abs(dx)+math.Abs(dy)) + 2
			}
			if !about(got, want) {
				t.Errorf("at %v°, round %v: the middle rests %v off the wall's line, want %v", deg,
					round, got, want)
			}
		}
	}
}

// pieces is a wall bending at every joint by the headings given, in degrees, 150 a piece, its
// first and last ends free.
func pieces(from geom.Vec, headings ...float64) []collide.FieldWall {
	var walls []collide.FieldWall
	at := from
	for k, deg := range headings {
		a := deg * math.Pi / 180
		to := at.Add(geom.NewVec(float32(150*math.Cos(a)), float32(150*math.Sin(a))))
		var open collide.Ends
		if k == 0 {
			open |= collide.EndA
		}
		if k == len(headings)-1 {
			open |= collide.EndB
		}
		walls = append(walls, collide.FieldWall{A: at, B: to, Half: 2, Cell: uint64(k), Open: open})
		at = to
	}
	return walls
}

func TestRound_SlidesAlongPiecesJoinedEndToEndAtAnAngleAndNeverStopsAtAJoint(t *testing.T) {
	walls := pieces(geom.NewVec(100, 500), 0, -25, 0, 20, -10)
	end := walls[len(walls)-1].B
	s, _ := slantedScene(t, &slanted{walls: walls})
	box := s.putRound(1, 110, 493, 10) // on the wall, above it
	x, _ := middle(box)
	for tick := 0; x < float64(end.X)-20; tick++ {
		if tick == 1000 {
			t.Fatalf("still at x %v after %d ticks, want past %v", x, tick, end.X-20)
		}
		cx, cy := middle(box)
		near := 0
		for k, w := range walls {
			if fromWall(cx, cy, w) <= fromWall(cx, cy, walls[near]) {
				near = k
			}
		}
		w := walls[near]
		l := math.Hypot(float64(w.B.X-w.A.X), float64(w.B.Y-w.A.Y))
		dx, dy := float64(w.B.X-w.A.X)/l, float64(w.B.Y-w.A.Y)/l
		// two along the piece nearest, one into it
		s.space.Move(box, geom.NewVec(float32(2*dx-dy), float32(2*dy+dx)))
		s.tick(nil, nil)
		was := x
		x, cy = middle(box)
		if x-was < 1 {
			t.Fatalf("tick %d: the middle went from x %v to %v, near piece %d: it stopped", tick,
				was, x, near)
		}
		for k, w := range walls {
			if d := fromWall(x, cy, w); d < 5-1e-3 {
				t.Fatalf("tick %d: the middle at (%v, %v) is %v from piece %d, want 5 or more",
					tick, x, cy, d, k)
			}
		}
	}
}

func TestRound_GoesRoundAFreeEndOfAWallOnAnArc(t *testing.T) {
	wall := collide.FieldWall{A: geom.NewVec(100, 300), B: geom.NewVec(200, 300), Half: 2,
		Cell: 1, Open: collide.EndB}
	for _, deg := range []float64{10, 30, 45, 60, 80} {
		a := deg * math.Pi / 180
		s, _ := slantedScene(t, &slanted{walls: []collide.FieldWall{wall}})
		box := s.putRound(1, float32(200+4*math.Cos(a)), float32(298-4*math.Sin(a)), 10)
		s.tick(nil, nil)
		x, y := middle(box)
		got, at := math.Hypot(x-200, y-298), math.Atan2(298-y, x-200)*180/math.Pi
		if !about(got, 5) || math.Abs(at-deg) > 1e-2 {
			t.Errorf("4 off the end's corner at %v°: rests %v off it at %v°, want 5 at %v°", deg,
				got, at, deg)
		}
	}
	s, _ := slantedScene(t, &slanted{walls: []collide.FieldWall{wall}})
	box := s.putRound(1, 203, 300, 10)
	s.tick(nil, nil)
	if x, y := middle(box); !about(x, 205) || !about(y, 300) {
		t.Errorf("in line with the wall past its end: rests at (%v, %v), want (205, 300)", x, y)
	}
}

func TestRound_IsPushedFromACornerOfOpenSidesAlongItsRadiusAndNotWhereItsCircleIsClear(
	t *testing.T,
) {
	field := wallRow(20, 10, 2, 9) // y 200 to 220, x 40 to 200; its corner (40, 200) open
	s, h := fieldScene(t, field)
	box := s.putRound(1, 37, 197, 10)
	told := 0
	h.contactField = func(uid.UID64, uint64, geom.Vec) { told++ }
	s.tick(nil, nil)
	x, y := middle(box)
	if !about(math.Hypot(x-40, y-200), 5) || !about(x-40, y-200) || told != 1 {
		t.Errorf("3 by 3 off the corner: rests at (%v, %v), told %d times; want 5 off it on the "+
			"diagonal, told once", x, y, told)
	}
	s, h = fieldScene(t, field)
	box = s.putRound(1, 36, 196, 10) // its box 1 into the corner's cell, its circle clear
	told = 0
	h.contactField = func(uid.UID64, uint64, geom.Vec) { told++ }
	s.tick(nil, nil)
	if box.TopLeft != geom.NewVec(31, 191) || told != 0 {
		t.Errorf("clear of the corner: rests at %v, told %d times; want left at (31, 191), untold",
			box.TopLeft, told)
	}
}

func TestRound_SlidesAlongAWallOfManyCellsWithoutCatchingOnTheSeams(t *testing.T) {
	s, _ := fieldScene(t, wallRow(20, 10, 0, 9))
	box := s.putRound(1, 100, 197, 10) // 2 into the wall's top, its middle on the seam at x 100
	s.tick(nil, nil)
	if box.TopLeft != geom.NewVec(95, 190) {
		t.Fatalf("on the seam it rests at %v, want (95, 190): up out of the wall", box.TopLeft)
	}
	s, _ = fieldScene(t, wallRow(20, 10, 0, 9))
	box = s.putRound(1, 10, 195, 10)
	for tick := range 55 {
		s.space.Move(box, geom.NewVec(3, 1))
		s.tick(nil, nil)
		if want := geom.NewVec(8+3*float32(tick), 190); box.TopLeft != want {
			t.Fatalf("tick %d: at %v, want %v: along the wall, never caught", tick, box.TopLeft,
				want)
		}
	}
}

func TestRound_TwoRoundBoxesOnADiagonalTouchAtTheSumOfTheirRadii(t *testing.T) {
	s := newScene(t, false)
	a, b := s.putRound(1, 100, 100, 10), s.putRound(2, 107, 107, 16)
	var asked geom.Vec
	s.tick(func(_, _ uid.UID64, pen geom.Vec) (geom.Vec, bool) {
		asked = pen
		return pen, true
	}, nil)
	deep := 13 - 7*math.Sqrt2
	if !about(float64(asked.X), -deep/math.Sqrt2) || !about(float64(asked.Y), -deep/math.Sqrt2) {
		t.Errorf("Touch asked with %v, want %v along the diagonal, a's way out", asked, deep)
	}
	ax, ay := middle(a)
	bx, by := middle(b)
	if !about(math.Hypot(bx-ax, by-ay), 13) || !about(bx-ax, by-ay) {
		t.Errorf("the middles rest at (%v, %v) and (%v, %v), want 13 apart on the diagonal", ax, ay,
			bx, by)
	}
}

func TestRound_BoxesOverlappingWhileTheirCirclesDoNotAreNoPair(t *testing.T) {
	s := newScene(t, false)
	a, b := s.putRound(1, 100, 100, 10), s.putRound(2, 108, 108, 10) // boxes 2 by 2 into each other
	s.putRound(3, 300, 300, 10)
	s.put(4, 304, 304) // a box 1 by 1 into 3's, clear of its circle
	startA, startB := *a, *b
	s.tick(func(a, b uid.UID64, pen geom.Vec) (geom.Vec, bool) {
		t.Errorf("Touch asked of %v and %v, whose shapes do not meet", a, b)
		return pen, true
	}, nil)
	if *a != startA || *b != startB || len(s.moved) != 0 {
		t.Errorf("moved %v", s.moved)
	}
}

func TestRound_ARoundBoxAndASquareOneMeetAtTheSquaresNearestPoint(t *testing.T) {
	for _, roundID := range []uid.UID64{1, 2} {
		s := newScene(t, false)
		circle := s.putRound(roundID, 113, 113, 10)
		square := s.put(3-roundID, 100, 100) // its corner at (110, 110)
		s.tick(nil, nil)
		x, y := middle(circle)
		if d := gap(x, y, square); !about(d, 5) || !about(x-float64(square.BottomRight.X),
			y-float64(square.BottomRight.Y)) {
			t.Errorf("round id %d: its middle rests %v from the square, at (%v, %v) against its "+
				"corner %v; want 5, on the diagonal", roundID, d, x, y, square.BottomRight)
		}
	}
}

func TestRound_AStaticSideNeverMovesAndTheOtherMeetsItsShape(t *testing.T) {
	s := newScene(t, false)
	square := s.put(1, 100, 100)
	circle := s.putRound(2, 113, 113, 10)
	s.mark(1, aabbworld.Static)
	start := *square
	s.tick(nil, nil)
	if x, y := middle(circle); *square != start || !about(gap(x, y, square), 5) {
		t.Errorf("a static square moved to %v, the circle's middle rests %v off it", square.AABB,
			gap(x, y, square))
	}

	s = newScene(t, false)
	still := s.putRound(1, 100, 100, 10)
	moving := s.putRound(2, 106, 106, 10)
	s.mark(1, aabbworld.Static)
	start = *still
	s.tick(nil, nil)
	ax, ay := middle(still)
	bx, by := middle(moving)
	if *still != start || !about(math.Hypot(bx-ax, by-ay), 10) {
		t.Errorf("a static circle moved to %v, the middles rest %v apart, want 10", still.AABB,
			math.Hypot(bx-ax, by-ay))
	}
}

func TestRound_ASensorIsReportedOnlyWhereItsShapeMeetsAndNeverSeparated(t *testing.T) {
	for _, c := range []struct {
		at   float32
		told int
	}{{106, 1}, {108, 0}} {
		s := newScene(t, false)
		a, b := s.putRound(1, 100, 100, 10), s.putRound(2, c.at, c.at, 10)
		s.mark(2, aabbworld.Sensor)
		startA, startB := *a, *b
		told := 0
		s.tick(nil, func(uid.UID64, uid.UID64, geom.Vec) { told++ })
		if told != c.told || *a != startA || *b != startB {
			t.Errorf("a sensor %v off on the diagonal: told %d times, want %d; moved to %v, %v",
				c.at-100, told, c.told, a.AABB, b.AABB)
		}
	}
}

func TestRound_MeetsTheShapeOfAStillBoxAndOfAStillCircle(t *testing.T) {
	for _, stillRound := range []bool{false, true} {
		space := stillSpace(t, 0)
		caps := aabbworld.CanCollide
		if stillRound {
			caps |= aabbworld.Round
		}
		still := []aabbworld.Item{box10(9, 100, 100, caps)}
		space.RebuildStill(nil, still)
		s := newSceneIn(space, 16)
		circle := s.putRound(1, 111, 111, 10)
		s.tick(nil, nil)
		x, y := middle(circle)
		got, want := gap(x, y, &still[0].Box), 5.0
		if stillRound {
			sx, sy := middle(&still[0].Box)
			got, want = math.Hypot(x-sx, y-sy), 10
		}
		if still[0].Box.TopLeft != geom.NewVec(100, 100) || !about(got, want) {
			t.Errorf("still round %v: the still box at %v, the circle %v off, want %v", stillRound,
				still[0].Box.TopLeft, got, want)
		}
	}
}

func TestRound_TwoRoundBoxesMeetAcrossTheSeamOfAToroidalSpace(t *testing.T) {
	s := newScene(t, true)
	// 7 across the seam and 5 down: boxes would part across the seam alone
	a, b := s.putRound(1, 6, 500, 10), s.putRound(2, 999, 505, 10)
	s.space.Place(a)
	s.space.Place(b)
	s.tick(nil, nil)
	ax, ay := middle(a)
	bx, by := middle(b)
	if d := math.Hypot(math.Mod(ax-bx+1500, 1000)-500, by-ay); !about(d, 10) {
		t.Errorf("the middles rest at (%v, %v) and (%v, %v), %v apart across the seam, want 10",
			ax, ay, bx, by, d)
	}
}

func TestRound_TickDoesNotAllocateOnceWarm(t *testing.T) {
	field := &slanted{boxes: []collide.FieldBox{{Box: geom.NewAABB(geom.NewVec(0, 200),
		geom.NewVec(400, 220)), Cell: 99, Open: collide.Top | collide.Bottom}}}
	for k := range 10 {
		a := geom.NewVec(100+30*float32(k), 100+30*float32(k))
		field.walls = append(field.walls, collide.FieldWall{A: a, B: a.Add(geom.NewVec(30, 30)),
			Half: 1, Cell: uint64(k)})
	}
	s, _ := slantedScene(t, field)
	for i := range 20 {
		s.putRound(uid.UID64(i+1), 100+float32(i)*14, 100+float32(i)*14-7, 10)
		s.putRound(uid.UID64(i+101), float32(i)*9, 197, 10)
	}
	s.hooks.moved = nil
	s.space.Rebuild(s.items)
	s.engine.Tick()
	allocs := testing.AllocsPerRun(20, func() {
		s.space.Rebuild(s.items)
		s.engine.Tick()
	})
	if allocs > 0 {
		t.Errorf("a warm tick of round boxes allocates %.0f times, want none", allocs)
	}
}
