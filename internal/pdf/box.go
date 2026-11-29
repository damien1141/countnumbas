package pdf

// Box is a horizontal interval in points. Every piece of text and every rule in
// a document should be drawn at an edge of a Box rather than at an x the caller
// worked out for itself.
//
// The reason is narrow but real. Layout bugs in this codebase were repeatedly
// the same shape: a caller reserved space for a label, then drew the label from
// a slightly different offset, leaving it a few points short of the column. A
// statement like
//
//	x := right - w - gap          // reserve
//	d.TextAt(x + gap, ...)        // ...then draw from a different origin
//
// is invisible in review and produces exactly the misalignments that took three
// attempts to find. Drawn through a Box, the right edge is a fact rather than a
// computation: Right-aligned text ends at b.Right() because that is what
// TextRight is given, and there is no second offset to disagree with.
//
// This mirrors what a CSS layout engine gives you for free: an element does not
// know its own page coordinates, its containing block does.
type Box struct {
	left, right float64
}

// NewBox returns a Box spanning [left, right].
func NewBox(left, right float64) Box { return Box{left: left, right: right} }

// Box returns the document's content column, the full width between margins.
// This is the containing block for everything a statement draws.
func (d *Doc) Box() Box {
	return Box{left: d.ml, right: d.ml + d.Width()}
}

// Left and Right are the edges; Width is the span.
func (b Box) Left() float64  { return b.left }
func (b Box) Right() float64 { return b.right }
func (b Box) Width() float64 { return b.right - b.left }

// Inset returns the box narrowed by n points on both sides.
func (b Box) Inset(n float64) Box { return Box{left: b.left + n, right: b.right - n} }

// InsetLeft removes n from the left edge only.
func (b Box) InsetLeft(n float64) Box { return Box{left: b.left + n, right: b.right} }

// InsetRight removes n from the right edge only.
func (b Box) InsetRight(n float64) Box { return Box{left: b.left, right: b.right - n} }

// Trim shrinks the box from each side by its own amount.
func (b Box) Trim(l, r float64) Box { return Box{left: b.left + l, right: b.right - r} }

// Split divides the box into n equal columns separated by gap, returning the
// i-th. This is how a summary strip or a chart's plot area should be derived.
func (b Box) Split(i, n int, gap float64) Box {
	if n <= 0 {
		return b
	}
	w := (b.Width() - gap*float64(n-1)) / float64(n)
	left := b.left + float64(i)*(w+gap)
	return Box{left: left, right: left + w}
}

// At returns a zero-width point at the box's left edge, useful for a label that
// should start where the content starts.
func (b Box) At() Box { return Box{left: b.left, right: b.left} }

// PlaceLeft draws text starting at the box's left edge.
func (d *Doc) PlaceLeft(b Box, baselineY, size float64, f Font, c RGB, s string) {
	d.TextAt(b.Left(), baselineY, size, f, c, s)
}

// PlaceRight draws text ending exactly at the box's right edge. The string is
// measured here, so the caller never supplies an x and cannot drift from the
// edge by an arithmetic slip.
func (d *Doc) PlaceRight(b Box, baselineY, size float64, f Font, c RGB, s string) {
	d.TextRight(b.Right(), baselineY, size, f, c, s)
}

// PlaceCenter draws text centred within the box.
func (d *Doc) PlaceCenter(b Box, baselineY, size float64, f Font, c RGB, s string) {
	d.TextCenter((b.Left()+b.Right())/2, baselineY, size, f, c, s)
}

// PlaceFitted draws left-aligned text clipped to the box's width, so a long
// label cannot overrun a narrow column.
func (d *Doc) PlaceFitted(b Box, baselineY, size float64, f Font, c RGB, s string) {
	d.TextAt(b.Left(), baselineY, size, f, c, d.Truncate(s, size, f, b.Width()))
}

// PlaceFittedRight draws right-aligned text clipped to the box's width.
func (d *Doc) PlaceFittedRight(b Box, baselineY, size float64, f Font, c RGB, s string) {
	d.TextRight(b.Right(), baselineY, size, f, c, d.Truncate(s, size, f, b.Width()))
}

// Rule draws a full-width rule at the box's edges.
func (d *Doc) Rule(b Box, yTop float64, c RGB, width float64) {
	d.HRule(b.Left(), b.Right(), yTop, c, width)
}
