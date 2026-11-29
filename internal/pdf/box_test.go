package pdf

import (
	"math"
	"testing"
)

func TestBoxEdges(t *testing.T) {
	b := NewBox(10, 110)
	if b.Left() != 10 || b.Right() != 110 || math.Abs(b.Width()-100) > 1e-9 {
		t.Errorf("box = %+v", b)
	}
	if got := b.Inset(5); got.Left() != 15 || got.Right() != 105 {
		t.Errorf("Inset(5) = %+v", got)
	}
	if got := b.InsetRight(20); got.Left() != 10 || got.Right() != 90 {
		t.Errorf("InsetRight(20) = %+v", got)
	}
	if got := b.Trim(5, 15); got.Left() != 15 || got.Right() != 95 {
		t.Errorf("Trim(5,15) = %+v", got)
	}
}

func TestBoxSplitCoversTheWidth(t *testing.T) {
	b := NewBox(0, 300)
	const gap = 12.0
	var sum float64
	var prev *Box
	for i := 0; i < 3; i++ {
		c := b.Split(i, 3, gap)
		sum += c.Width()
		if prev != nil && math.Abs(c.Left()-(prev.Right()+gap)) > 1e-9 {
			t.Errorf("column %d starts at %v, expected %v", i, c.Left(), prev.Right()+gap)
		}
		prev = &c
	}
	// Three columns plus two gaps must exactly fill the box.
	if got := sum + gap*2; math.Abs(got-b.Width()) > 1e-9 {
		t.Errorf("columns + gaps = %v, want %v", got, b.Width())
	}
	if prev != nil && math.Abs(prev.Right()-b.Right()) > 1e-9 {
		t.Errorf("last column ends at %v, want %v", prev.Right(), b.Right())
	}
}

// TestPlaceRightLandsOnTheEdge is the important one: right-aligned text drawn
// into a box must end at the box's right edge. This is the property that the
// old reserve-then-draw arithmetic kept breaking.
func TestPlaceRightLandsOnTheEdge(t *testing.T) {
	doc := New(Options{})
	b := doc.Box()
	if b.Right() <= b.Left() {
		t.Fatalf("content box is degenerate: %+v", b)
	}

	// Draw a string that is much narrower than the column.
	doc.PlaceRight(b, 100, 10, Helvetica, Ink, "£11,000.00")
	out, err := doc.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	runs := parseTextRuns(t, out)
	if len(runs) != 1 {
		t.Fatalf("expected 1 text run, got %d", len(runs))
	}
	want := b.Right()
	if math.Abs(runs[0].rightEnd-want) > 0.01 {
		t.Errorf("right-aligned text ends at %.3f, want the box edge %.3f", runs[0].rightEnd, want)
	}
}

func TestPlaceLeftStartsOnTheEdge(t *testing.T) {
	doc := New(Options{})
	b := doc.Box()
	doc.PlaceLeft(b, 100, 10, Helvetica, Ink, "Hello")
	out, _ := doc.Bytes()
	runs := parseTextRuns(t, out)
	if len(runs) != 1 {
		t.Fatalf("expected 1 run, got %d", len(runs))
	}
	if math.Abs(runs[0].x-b.Left()) > 0.01 {
		t.Errorf("left-aligned text starts at %.3f, want %.3f", runs[0].x, b.Left())
	}
}
