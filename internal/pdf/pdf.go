// Package pdf is a minimal, dependency-free PDF writer: Type1 base-14 fonts
// (Helvetica family, WinAnsi encoding), top-down flow layout, rules, filled
// boxes, and a paginating table with wrapping cells and a repeating header.
//
// It exists because the accounting statements must be real PDFs the user can
// send to an accountant, and pulling in a Go PDF library for a local tool
// would mean vendoring a large tree for one feature. Everything here writes
// genuine PDF 1.4: cross-reference table, Flate-compressed content streams,
// and WinAnsi (cp1252) text so € — ’ and friends survive.
package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// RGB is a colour with 0..1 channels.
type RGB struct{ R, G, B float64 }

// Hex builds an RGB from a 0xRRGGBB literal — the same values the GUI palette
// uses, so documents and screens agree on what "seal" or "moss" looks like.
func Hex(v uint32) RGB {
	return RGB{
		R: float64((v>>16)&0xff) / 255,
		G: float64((v>>8)&0xff) / 255,
		B: float64(v&0xff) / 255,
	}
}

// Shared palette, mirrored from the web UI's paper/ink/seal tokens.
var (
	Ink       = Hex(0x2A2622)
	InkLight  = Hex(0x4A433C)
	InkMuted  = Hex(0x6B6158)
	Seal      = Hex(0x537D96)
	Cinnabar  = Hex(0x8B2C1F)
	Moss      = Hex(0x4A6B4A)
	Hairline  = Hex(0xD8CFBE)
	PaperSunk = Hex(0xEFE8DB)
	PaperCard = Hex(0xFBF7EE)
	White     = Hex(0xFFFFFF)
)

// Align is horizontal text alignment inside a column.
type Align int

const (
	AlignLeft Align = iota
	AlignRight
	AlignCenter
)

// Font selects one of the eight base-14 faces this engine ships: the Helvetica
// family for metrics and labels, and the Times family for display type. Times is
// the classic book serif — it is what makes a statement read like a document
// rather than a spreadsheet dump.
type Font int

const (
	Helvetica Font = iota
	HelveticaBold
	HelveticaOblique
	HelveticaBoldOblique
	Times
	TimesBold
	TimesItalic
	TimesBoldItalic
)

// A4 portrait in PostScript points.
const (
	PageWidth  = 595.276
	PageHeight = 841.890
)

// Options configures a document.
type Options struct {
	Title   string
	Author  string
	Subject string
	// MarginLeft/Right/Top/Bottom default to 48/48/54/54 points.
	MarginLeft, MarginRight, MarginTop, MarginBottom float64
	// Footer draws on every page; return the left text (page numbers are
	// appended by the document).
	FooterLeft string
	// Header draws at the top of every page after the first.
	Header func(d *Doc)
	// FooterColor tints the footer text and the rule above it.
	FooterColor RGB
	// RuleColor is the footer rule (defaults to Hairline).
	RuleColor RGB
}

// Cell is one table cell with optional overrides.
type Cell struct {
	Text  string
	Align Align
	Bold  bool
	Muted bool
	Color *RGB
}

// Row is a table row.
type Row struct {
	Cells []Cell
	Bold  bool
	Muted bool
	Color *RGB
	// Fill paints the row's background (used for total rows).
	Fill *RGB
	// Indent is extra left padding in points for the first cell.
	Indent float64
}

// R builds a row of plain left-aligned cells.
func R(vals ...string) Row {
	cells := make([]Cell, len(vals))
	for i, v := range vals {
		cells[i] = Cell{Text: v}
	}
	return Row{Cells: cells}
}

// Col describes a table column.
type Col struct {
	Title string
	Width float64 // relative weight
	Align Align
}

// TableStyle overrides the table chrome. The zero value is the classic look
// (solid header band); StyleKami switches to the editorial treatment — no band,
// a hairline under the header, and dotted row rules.
type TableStyle struct {
	// HeaderFill paints the header row; nil leaves it transparent.
	HeaderFill *RGB
	// HeaderColor is the header text colour; nil falls back to InkLight.
	HeaderColor *RGB
	// HeaderFont is the header face; nil falls back to HelveticaBold.
	HeaderFont *Font
	// HeaderRule is drawn under the header.
	HeaderRule *RGB
	// RowRule is drawn under every body row; nil means Hairline at 0.35pt.
	RowRule *RGB
	// RowRuleWidth is the body rule thickness (0 → 0.35pt).
	RowRuleWidth float64
	// RowRuleDotted draws the body rules as a dotted line.
	RowRuleDotted bool
	// BodyFont overrides the body face for non-bold cells.
	BodyFont *Font
	// BoldFont overrides the face used for emphasised cells.
	BoldFont *Font
	// BodyColor is the default cell text colour; nil falls back to InkLight.
	BodyColor *RGB
	// MutedColor is used for muted cells; nil falls back to InkMuted.
	MutedColor *RGB
	// Pad is the cell padding (0 → 5pt).
	Pad float64
	// LineSpacing multiplies the row height (0 → 1.28).
	LineSpacing float64
	// Stripe fills alternating rows with this colour.
	Stripe *RGB
	// NoHeaderRule suppresses the rule under the header.
	NoHeaderRule bool
}

// SetTableStyle sets the style used by Table for the rest of the document.
func (d *Doc) SetTableStyle(st TableStyle) { d.tableStyle = &st }

// SetPageFill paints the full page background on every page. Passing nil (or
// white) is a no-op, so the plain theme prints on blank paper.
func (d *Doc) SetPageFill(c RGB) {
	if c.R == 1 && c.G == 1 && c.B == 1 {
		d.pageFill = nil
		return
	}
	d.pageFill = &c
}

// Blend mixes two colours; f=0 returns a, f=1 returns b. Used to derive chart
// tints from the theme's accent without introducing new palette entries.
func Blend(a, b RGB, f float64) RGB {
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return RGB{
		R: a.R + (b.R-a.R)*f,
		G: a.G + (b.G-a.G)*f,
		B: a.B + (b.B-a.B)*f,
	}
}

// Tint lightens a colour toward white by f (0 = unchanged, 1 = white).
func Tint(c RGB, f float64) RGB { return Blend(c, White, f) }

// Polyline strokes a path through the given top-down points.
func (d *Doc) Polyline(pts [][2]float64, c RGB, width float64) {
	if len(pts) < 2 {
		return
	}
	fmt.Fprintf(d.cur, "q\n")
	d.setStroke(c)
	fmt.Fprintf(d.cur, "%s w 1 J 1 j\n", ftoa(width))
	fmt.Fprintf(d.cur, "%s %s m\n", ftoa(pts[0][0]), ftoa(d.h-pts[0][1]))
	for _, p := range pts[1:] {
		fmt.Fprintf(d.cur, "%s %s l\n", ftoa(p[0]), ftoa(d.h-p[1]))
	}
	fmt.Fprintf(d.cur, "S\nQ\n")
}

// Polygon fills a closed path through the given top-down points.
func (d *Doc) Polygon(pts [][2]float64, c RGB) {
	if len(pts) < 3 {
		return
	}
	fmt.Fprintf(d.cur, "q\n")
	d.setFill(c)
	fmt.Fprintf(d.cur, "%s %s m\n", ftoa(pts[0][0]), ftoa(d.h-pts[0][1]))
	for _, p := range pts[1:] {
		fmt.Fprintf(d.cur, "%s %s l\n", ftoa(p[0]), ftoa(d.h-p[1]))
	}
	fmt.Fprintf(d.cur, "h f\nQ\n")
}

// AreaUnder fills the region between a polyline and a baseline — the soft
// gradient-free wash under a trend line.
func (d *Doc) AreaUnder(pts [][2]float64, baselineY float64, c RGB) {
	if len(pts) < 2 {
		return
	}
	poly := make([][2]float64, 0, len(pts)+2)
	poly = append(poly, pts...)
	poly = append(poly, [2]float64{pts[len(pts)-1][0], baselineY})
	poly = append(poly, [2]float64{pts[0][0], baselineY})
	d.Polygon(poly, c)
}

// Circle fills (and optionally strokes) a circle centred on a top-down point.
// The curve is four cubic Béziers using the standard 0.5523 magic constant.
func (d *Doc) Circle(cx, cy, r float64, fill *RGB, stroke *RGB, lineWidth float64) {
	if r <= 0 {
		return
	}
	k := 0.5522847498 * r
	cyP := d.h - cy
	fmt.Fprintf(d.cur, "q\n")
	if fill != nil {
		d.setFill(*fill)
	}
	if stroke != nil {
		d.setStroke(*stroke)
		fmt.Fprintf(d.cur, "%s w\n", ftoa(lineWidth))
	}
	fmt.Fprintf(d.cur, "%s %s m\n", ftoa(cx+r), ftoa(cyP))
	fmt.Fprintf(d.cur, "%s %s %s %s %s %s c\n",
		ftoa(cx+r), ftoa(cyP+k), ftoa(cx+k), ftoa(cyP+r), ftoa(cx), ftoa(cyP+r))
	fmt.Fprintf(d.cur, "%s %s %s %s %s %s c\n",
		ftoa(cx-k), ftoa(cyP+r), ftoa(cx-r), ftoa(cyP+k), ftoa(cx-r), ftoa(cyP))
	fmt.Fprintf(d.cur, "%s %s %s %s %s %s c\n",
		ftoa(cx-r), ftoa(cyP-k), ftoa(cx-k), ftoa(cyP-r), ftoa(cx), ftoa(cyP-r))
	fmt.Fprintf(d.cur, "%s %s %s %s %s %s c\n",
		ftoa(cx+k), ftoa(cyP-r), ftoa(cx+r), ftoa(cyP-k), ftoa(cx+r), ftoa(cyP))
	mode := "f"
	if fill != nil && stroke != nil {
		mode = "B"
	} else if stroke != nil {
		mode = "S"
	}
	fmt.Fprintf(d.cur, "%s\nQ\n", mode)
}

// DashedLine strokes a dashed segment — the reference and baseline guides.
func (d *Doc) DashedLine(x1, y1, x2, y2 float64, c RGB, width, dash, gap float64) {
	fmt.Fprintf(d.cur, "q\n")
	d.setStroke(c)
	fmt.Fprintf(d.cur, "%s w [%s %s] 0 d\n", ftoa(width), ftoa(dash), ftoa(gap))
	fmt.Fprintf(d.cur, "%s %s m %s %s l S\nQ\n",
		ftoa(x1), ftoa(d.h-y1), ftoa(x2), ftoa(d.h-y2))
}

// HRuleDotted draws a dotted horizontal rule.
func (d *Doc) HRuleDotted(x1, x2, yTop float64, c RGB, width, gap float64) {
	fmt.Fprintf(d.cur, "q\n")
	d.setStroke(c)
	fmt.Fprintf(d.cur, "%s w [%s %s] 0 d\n", ftoa(width), ftoa(width*0.9), ftoa(gap))
	fmt.Fprintf(d.cur, "%s %s m %s %s l S\nQ\n",
		ftoa(x1), ftoa(d.h-yTop), ftoa(x2), ftoa(d.h-yTop))
}

// VRule draws a vertical rule — used for the editorial header accent.
func (d *Doc) VRule(x, yTop, height float64, c RGB, width float64) {
	fmt.Fprintf(d.cur, "q\n")
	d.setStroke(c)
	fmt.Fprintf(d.cur, "%s w\n%s %s m %s %s l S\nQ\n",
		ftoa(width), ftoa(x), ftoa(d.h-yTop), ftoa(x), ftoa(d.h-yTop-height))
}

// Doc is one PDF being built.
type Doc struct {
	w, h           float64
	ml, mr, mt, mb float64
	y              float64 // cursor, measured from the top edge
	x              float64
	pages          []*bytes.Buffer
	cur            *bytes.Buffer
	opts           Options
	started        bool
	tableStyle     *TableStyle
	pageFill       *RGB
}

// New starts a document.
func New(opts Options) *Doc {
	d := &Doc{w: PageWidth, h: PageHeight, opts: opts}
	d.ml = opts.MarginLeft
	d.mr = opts.MarginRight
	d.mt = opts.MarginTop
	d.mb = opts.MarginBottom
	if d.ml <= 0 {
		d.ml = 48
	}
	if d.mr <= 0 {
		d.mr = 48
	}
	if d.mt <= 0 {
		d.mt = 54
	}
	if d.mb <= 0 {
		d.mb = 54
	}
	d.AddPage()
	return d
}

// Width is the usable content width.
func (d *Doc) Width() float64 { return d.w - d.ml - d.mr }

// Margins0 is the left margin — the x where the content column starts.
func (d *Doc) Margins0() float64 { return d.ml }

// PageWidth/Height accessors.
func (d *Doc) PageW() float64 { return d.w }
func (d *Doc) PageH() float64 { return d.h }

// Margins returns left, right, top, bottom.
func (d *Doc) Margins() (float64, float64, float64, float64) { return d.ml, d.mr, d.mt, d.mb }

// AddPage starts a new page and resets the cursor to the top margin.
func (d *Doc) AddPage() {
	d.cur = &bytes.Buffer{}
	d.pages = append(d.pages, d.cur)
	d.y = d.mt
	d.x = d.ml
	if d.started && d.opts.Header != nil {
		d.opts.Header(d)
	}
	d.started = true
}

// Y returns the current cursor (distance from the top edge).
func (d *Doc) Y() float64 { return d.y }

// SetY moves the cursor.
func (d *Doc) SetY(y float64) { d.y = y }

// MoveDown advances the cursor, breaking the page when it would fall past the
// bottom margin.
func (d *Doc) MoveDown(dy float64) {
	d.y += dy
	if d.y > d.h-d.mb {
		d.AddPage()
	}
}

// Space reserves dy vertical space without breaking.
func (d *Doc) Space(dy float64) { d.y += dy }

// Need reports whether h points remain before the bottom margin, and starts a
// new page when they do not. It returns true when a page break happened.
func (d *Doc) Need(h float64) bool {
	if d.y+h > d.h-d.mb {
		d.AddPage()
		return true
	}
	return false
}

// --- drawing primitives -----------------------------------------------------

// ftoa renders a float with 3 decimals, no exponent.
func ftoa(v float64) string {
	s := strconv.FormatFloat(v, 'f', 3, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	if s == "-0" {
		s = "0"
	}
	return s
}

func (d *Doc) setFill(c RGB) {
	fmt.Fprintf(d.cur, "%s %s %s rg\n", ftoa(c.R), ftoa(c.G), ftoa(c.B))
}

func (d *Doc) setStroke(c RGB) {
	fmt.Fprintf(d.cur, "%s %s %s RG\n", ftoa(c.R), ftoa(c.G), ftoa(c.B))
}

// Rect fills (and optionally strokes) a rectangle given the top-left corner.
func (d *Doc) Rect(x, yTop, w, h float64, fill *RGB, stroke *RGB, lineWidth float64) {
	fmt.Fprintf(d.cur, "q\n")
	if fill != nil {
		d.setFill(*fill)
	}
	if stroke != nil {
		d.setStroke(*stroke)
		fmt.Fprintf(d.cur, "%s w\n", ftoa(lineWidth))
	}
	mode := "f"
	if stroke != nil && fill != nil {
		mode = "B"
	} else if stroke != nil {
		mode = "S"
	}
	fmt.Fprintf(d.cur, "%s %s %s %s re %s\nQ\n", ftoa(x), ftoa(d.h-yTop-h), ftoa(w), ftoa(h), mode)
}

// HRule draws a horizontal line at yTop from x1 to x2.
func (d *Doc) HRule(x1, x2, yTop float64, c RGB, width float64) {
	fmt.Fprintf(d.cur, "q\n")
	d.setStroke(c)
	fmt.Fprintf(d.cur, "%s w\n%s %s m %s %s l S\nQ\n",
		ftoa(width), ftoa(x1), ftoa(d.h-yTop), ftoa(x2), ftoa(d.h-yTop))
}

// --- text -------------------------------------------------------------------

// fontRes names the resource for a face.
func fontRes(f Font) string {
	switch f {
	case HelveticaBold:
		return "F2"
	case HelveticaOblique:
		return "F3"
	case HelveticaBoldOblique:
		return "F4"
	case Times:
		return "F5"
	case TimesBold:
		return "F6"
	case TimesItalic:
		return "F7"
	case TimesBoldItalic:
		return "F8"
	default:
		return "F1"
	}
}

// WidthOf measures a string in points at the given size.
func WidthOf(s string, f Font, size float64) float64 {
	total := 0
	for _, r := range s {
		total += glyphWidth(r, f)
	}
	return float64(total) / 1000 * size
}

// TextAt draws a string with its baseline at (x, baselineY) in top-down
// coordinates.
func (d *Doc) TextAt(x, baselineY, size float64, f Font, c RGB, s string) {
	if s == "" {
		return
	}
	d.setFill(c)
	fmt.Fprintf(d.cur, "BT /%s %s Tf 1 0 0 1 %s %s Tm (%s) Tj ET\n",
		fontRes(f), ftoa(size), ftoa(x), ftoa(d.h-baselineY), escapeWinAnsi(s))
}

// TextRight draws a right-aligned string ending at xRight.
func (d *Doc) TextRight(xRight, baselineY, size float64, f Font, c RGB, s string) {
	d.TextAt(xRight-WidthOf(s, f, size), baselineY, size, f, c, s)
}

// TextCenter draws a string centred on xCenter.
func (d *Doc) TextCenter(xCenter, baselineY, size float64, f Font, c RGB, s string) {
	d.TextAt(xCenter-WidthOf(s, f, size)/2, baselineY, size, f, c, s)
}

// Line draws a line of text at the cursor, advancing it. Returns the baseline
// used.
func (d *Doc) Line(size float64, f Font, c RGB, s string) float64 {
	baseline := d.y + size*0.85
	d.TextAt(d.ml, baseline, size, f, c, s)
	d.y += size * 1.32
	return baseline
}

// Paragraph wraps s to the content width and draws it.
func (d *Doc) Paragraph(size float64, f Font, c RGB, s string) {
	for _, ln := range d.Wrap(s, size, f, d.Width()) {
		d.Line(size, f, c, ln)
	}
}

// Wrap breaks s into lines no wider than maxW.
func (d *Doc) Wrap(s string, size float64, f Font, maxW float64) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := words[0]
		for _, w := range words[1:] {
			cand := line + " " + w
			if WidthOf(cand, f, size) <= maxW {
				line = cand
				continue
			}
			out = append(out, line)
			line = w
		}
		out = append(out, line)
	}
	return out
}

// Truncate shortens s with a trailing ellipsis until it fits maxW.
func (d *Doc) Truncate(s string, size float64, f Font, maxW float64) string {
	if WidthOf(s, f, size) <= maxW {
		return s
	}
	r := []rune(s)
	for len(r) > 1 {
		r = r[:len(r)-1]
		if WidthOf(string(r)+"…", f, size) <= maxW {
			return string(r) + "…"
		}
	}
	return ""
}

// --- table ------------------------------------------------------------------

// Table draws a table with the given columns and rows, repeating the header
// across page breaks. Returns the y after the last row.
func (d *Doc) Table(cols []Col, rows []Row, size float64) {
	if len(cols) == 0 {
		return
	}
	avail := d.Width()
	totalW := 0.0
	for _, c := range cols {
		totalW += c.Width
	}
	widths := make([]float64, len(cols))
	for i, c := range cols {
		widths[i] = avail * c.Width / totalW
	}
	// Resolve the style once. The defaults reproduce the classic look, so a
	// document that never calls SetTableStyle is unchanged.
	st := TableStyle{}
	if d.tableStyle != nil {
		st = *d.tableStyle
	}
	pad := 5.0
	if st.Pad > 0 {
		pad = st.Pad
	}
	lineSpacing := 1.28
	if st.LineSpacing > 0 {
		lineSpacing = st.LineSpacing
	}
	lineH := size * lineSpacing
	headerFont := HelveticaBold
	if st.HeaderFont != nil {
		headerFont = *st.HeaderFont
	}
	headerColor := InkLight
	if st.HeaderColor != nil {
		headerColor = *st.HeaderColor
	}
	rowRule := Hairline
	if st.RowRule != nil {
		rowRule = *st.RowRule
	}
	rowRuleWidth := 0.35
	if st.RowRuleWidth > 0 {
		rowRuleWidth = st.RowRuleWidth
	}
	headerPad := lineH + 6

	xs := make([]float64, len(cols))
	acc := d.ml
	for i, w := range widths {
		xs[i] = acc
		acc += w
	}

	// Cell padding separates columns, but on the two *outer* edges it used to
	// indent the whole table by one pad, so table text sat 6pt inside every
	// paragraph and every rule above it. Drop it at the edges so the table's
	// first and last glyphs line up with the body column exactly.
	leftPad := func(i int) float64 {
		if i == 0 {
			return 0
		}
		return pad
	}
	rightPad := func(i int) float64 {
		if i == len(cols)-1 {
			return 0
		}
		return pad
	}

	drawHeader := func() {
		d.Need(headerPad + 8)
		top := d.y
		if st.HeaderFill != nil {
			d.Rect(d.ml, top, avail, headerPad, st.HeaderFill, nil, 0)
		}
		base := top + headerPad - 6
		for i, c := range cols {
			txt := d.Truncate(c.Title, size, headerFont, widths[i]-leftPad(i)-rightPad(i))
			switch c.Align {
			case AlignRight:
				d.TextRight(xs[i]+widths[i]-rightPad(i), base, size, headerFont, headerColor, txt)
			case AlignCenter:
				d.TextCenter(xs[i]+widths[i]/2, base, size, headerFont, headerColor, txt)
			default:
				d.TextAt(xs[i]+leftPad(i), base, size, headerFont, headerColor, txt)
			}
		}
		d.y = top + headerPad
		if !st.NoHeaderRule {
			ruleColor := Hairline
			if st.HeaderRule != nil {
				ruleColor = *st.HeaderRule
			}
			d.HRule(d.ml, d.ml+avail, d.y, ruleColor, 0.6)
		}
	}

	drawHeader()

	// Pre-measure every row so pagination can look ahead without re-wrapping.
	heights := make([]float64, len(rows))
	for i, row := range rows {
		lines := 1
		for c := range cols {
			if c >= len(row.Cells) {
				continue
			}
			inner := widths[c] - leftPad(c) - rightPad(c) - indentFor(row, c)
			if n := len(d.Wrap(row.Cells[c].Text, size, rowFace(st, row, c), inner)); n > lines {
				lines = n
			}
		}
		heights[i] = float64(lines)*lineH + 5
		if h := d.h - d.mb - d.mt; heights[i] > h {
			heights[i] = h
		}
	}

	for rowIndex, row := range rows {
		// Measure the row: wrap each cell.
		cellLines := make([][]string, len(cols))
		maxLines := 1
		for i := range cols {
			if i >= len(row.Cells) {
				continue
			}
			inner := widths[i] - leftPad(i) - rightPad(i) - indentFor(row, i)
			cellLines[i] = d.Wrap(row.Cells[i].Text, size, rowFace(st, row, i), inner)
			if len(cellLines[i]) > maxLines {
				maxLines = len(cellLines[i])
			}
		}
		rowH := float64(maxLines)*lineH + 5

		// A single row taller than a page gets clipped rather than looping.
		if rowH > d.h-d.mb-d.mt {
			rowH = d.h - d.mb - d.mt
		}
		// Break before a row that will not fit, and never strand a lone row on
		// the next page. A row is drawn inline, so the only way to avoid that is
		// to look ahead: if this row fits but the next one is the last and would
		// not, break here and take this row across too.
		breakHere := d.y+rowH > d.h-d.mb
		if !breakHere && rowIndex+1 == len(rows)-1 && rowIndex+1 < len(heights) {
			if d.y+rowH+heights[rowIndex+1] > d.h-d.mb {
				breakHere = true
			}
		}
		if breakHere {
			d.AddPage()
			drawHeader()
		}
		top := d.y
		if row.Fill != nil {
			d.Rect(d.ml, top, avail, rowH, row.Fill, nil, 0)
		} else if st.Stripe != nil && rowIndex%2 == 1 {
			d.Rect(d.ml, top, avail, rowH, st.Stripe, nil, 0)
		}
		for i := range cols {
			if i >= len(row.Cells) {
				continue
			}
			cell := row.Cells[i]
			f := rowFace(st, row, i)
			c := rowColor(st, row, i)
			align := cols[i].Align
			if cell.Align != AlignLeft || (cols[i].Align != AlignLeft && cell.Align == AlignLeft) {
				// Cell override wins when explicitly set; AlignLeft is the
				// zero value so treat a non-zero override as deliberate.
			}
			if cell.Align != AlignLeft {
				align = cell.Align
			}
			lines := cellLines[i]
			if len(lines) == 0 {
				lines = []string{""}
			}
			for li, ln := range lines {
				base := top + 5 + lineH*float64(li) + size*0.86
				switch align {
				case AlignRight:
					d.TextRight(xs[i]+widths[i]-rightPad(i), base, size, f, c, ln)
				case AlignCenter:
					d.TextCenter(xs[i]+widths[i]/2, base, size, f, c, ln)
				default:
					d.TextAt(xs[i]+leftPad(i)+indentFor(row, i), base, size, f, c, ln)
				}
			}
		}
		d.y = top + rowH
		if st.RowRuleDotted {
			d.HRuleDotted(d.ml, d.ml+avail, d.y, rowRule, rowRuleWidth, 1.6)
		} else {
			d.HRule(d.ml, d.ml+avail, d.y, rowRule, rowRuleWidth)
		}
	}
	d.y += 4
}

func indentFor(row Row, col int) float64 {
	if col == 0 {
		return row.Indent
	}
	return 0
}

// rowFace resolves the font for one cell, honouring the table style's body and
// bold faces so a serif theme does not fall back to Helvetica on bold cells.
func rowFace(st TableStyle, row Row, i int) Font {
	body, bold := Helvetica, HelveticaBold
	if st.BodyFont != nil {
		body = *st.BodyFont
	}
	if st.BoldFont != nil {
		bold = *st.BoldFont
	}
	if row.Bold || (i < len(row.Cells) && row.Cells[i].Bold) {
		return bold
	}
	return body
}

// rowColor resolves the text colour for one cell, honouring the style's body
// and muted colours.
func rowColor(st TableStyle, row Row, i int) RGB {
	body, muted := InkLight, InkMuted
	if st.BodyColor != nil {
		body = *st.BodyColor
	}
	if st.MutedColor != nil {
		muted = *st.MutedColor
	}
	if i < len(row.Cells) {
		if c := row.Cells[i].Color; c != nil {
			return *c
		}
		if row.Cells[i].Muted {
			return muted
		}
	}
	if c := row.Color; c != nil {
		return *c
	}
	if row.Muted {
		return muted
	}
	return body
}

// --- output -----------------------------------------------------------------

// Bytes renders the finished PDF.
func (d *Doc) Bytes() ([]byte, error) {
	n := len(d.pages)
	footerColor := Hairline
	if d.opts.FooterColor != (RGB{}) {
		footerColor = d.opts.FooterColor
	}
	ruleColor := Hairline
	if d.opts.RuleColor != (RGB{}) {
		ruleColor = d.opts.RuleColor
	}

	// Page ground and footers are appended at render time: the fill must be
	// the first operator on the page so every later mark sits on top of it,
	// and footers need the total page count, which is only known here.
	for i, buf := range d.pages {
		var head bytes.Buffer
		if d.pageFill != nil {
			fmt.Fprintf(&head, "q %s %s %s rg 0 0 %s %s re f Q\n",
				ftoa(d.pageFill.R), ftoa(d.pageFill.G), ftoa(d.pageFill.B),
				ftoa(d.w), ftoa(d.h))
		}
		head.Write(buf.Bytes())
		buf.Reset()
		buf.Write(head.Bytes())

		footer := d.opts.FooterLeft
		if footer == "" {
			footer = "Countnumbas"
		}
		base := d.h - d.mb + 26
		fmt.Fprintf(buf, "BT /F1 8 Tf %s %s %s rg 1 0 0 1 %s %s Tm (%s) Tj ET\n",
			ftoa(footerColor.R), ftoa(footerColor.G), ftoa(footerColor.B),
			ftoa(d.ml), ftoa(d.h-base), escapeWinAnsi(footer))
		label := fmt.Sprintf("Page %d of %d", i+1, n)
		fmt.Fprintf(buf, "BT /F1 8 Tf %s %s %s rg 1 0 0 1 %s %s Tm (%s) Tj ET\n",
			ftoa(footerColor.R), ftoa(footerColor.G), ftoa(footerColor.B),
			ftoa(d.ml+d.Width()-WidthOf(label, Helvetica, 8)), ftoa(d.h-base), escapeWinAnsi(label))
		fmt.Fprintf(buf, "q %s %s %s RG 0.5 w %s %s m %s %s l S Q\n",
			ftoa(ruleColor.R), ftoa(ruleColor.G), ftoa(ruleColor.B),
			ftoa(d.ml), ftoa(d.h-(d.h-d.mb+16)),
			ftoa(d.ml+d.Width()), ftoa(d.h-(d.h-d.mb+16)))
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	out.WriteString("%\xe2\xe3\xcf\xd3\n")

	offsets := make([]int, 0, 16)
	addObj := func(body []byte) int {
		offsets = append(offsets, out.Len())
		num := len(offsets)
		fmt.Fprintf(&out, "%d 0 obj\n", num)
		out.Write(body)
		out.WriteString("\nendobj\n")
		return num
	}

	// Object layout: 1 catalog, 2 pages, 3-6 fonts, 7 info, then page/content
	// pairs. Numbers are fixed so kid refs can be written up front.
	const firstPage = 12
	pageNum := func(i int) int { return firstPage + i*2 }
	contentNum := func(i int) int { return firstPage + i*2 + 1 }

	var kids strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&kids, "%d 0 R ", pageNum(i))
	}

	addObj([]byte("<< /Type /Catalog /Pages 2 0 R >>"))
	addObj([]byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.TrimSpace(kids.String()), n)))
	// Each font carries explicit /Widths, so a viewer cannot substitute its own
	// idea of how wide a glyph is and shift right-aligned text off the column.
	addObj(fontDict("Helvetica", Helvetica))
	addObj(fontDict("Helvetica-Bold", HelveticaBold))
	addObj(fontDict("Helvetica-Oblique", HelveticaOblique))
	addObj(fontDict("Helvetica-BoldOblique", HelveticaBoldOblique))
	addObj(fontDict("Times-Roman", Times))
	addObj(fontDict("Times-Bold", TimesBold))
	addObj(fontDict("Times-Italic", TimesItalic))
	addObj(fontDict("Times-BoldItalic", TimesBoldItalic))

	// Info strings use PDFDocEncoding by default, where 0x97 is not an em
	// dash — so anything non-ASCII is written as a UTF-16BE hex string
	// instead, which every reader decodes correctly.
	info := "<< /Title " + infoString(d.opts.Title) + " /Producer (Countnumbas) /Creator (Countnumbas)"
	if d.opts.Author != "" {
		info += " /Author " + infoString(d.opts.Author)
	}
	if d.opts.Subject != "" {
		info += " /Subject " + infoString(d.opts.Subject)
	}
	info += " /CreationDate (" + pdfDate() + ") >>"
	addObj([]byte(info))

	for i, buf := range d.pages {
		addObj([]byte(fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] "+
				"/Resources << /Font << /F1 3 0 R /F2 4 0 R /F3 5 0 R /F4 6 0 R "+
				"/F5 7 0 R /F6 8 0 R /F7 9 0 R /F8 10 0 R >> >> "+
				"/Contents %d 0 R >>",
			ftoa(d.w), ftoa(d.h), contentNum(i))))

		compressed, err := deflate(buf.Bytes())
		if err != nil {
			return nil, err
		}
		header := fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n", len(compressed))
		body := make([]byte, 0, len(header)+len(compressed)+16)
		body = append(body, header...)
		body = append(body, compressed...)
		body = append(body, []byte("\nendstream")...)
		addObj(body)
	}

	xrefPos := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(offsets)+1)
	out.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 11 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(offsets)+1, xrefPos)
	return out.Bytes(), nil
}

func deflate(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(b); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// infoString renders a document-information value: a plain literal string
// when it is pure ASCII, otherwise a UTF-16BE hex string with a BOM.
func infoString(s string) string {
	ascii := true
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			ascii = false
			break
		}
	}
	if ascii {
		return "(" + escapeWinAnsi(s) + ")"
	}
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, r := range s {
		if r > 0xffff {
			r = '?'
		}
		fmt.Fprintf(&b, "%04X", r)
	}
	b.WriteString(">")
	return b.String()
}

func pdfDate() string {
	// Fixed-offset UTC date string; PDF wants D:YYYYMMDDHHmmSS.
	return "D:" + nowUTC()
}

// escapeWinAnsi converts a Go string to a cp1252 byte string, escaping the
// three characters that are special inside a PDF literal string.
func escapeWinAnsi(s string) string {
	var b strings.Builder
	for _, r := range s {
		c := winAnsiByte(r)
		switch c {
		case '(', ')', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\n':
			b.WriteString(" ")
		case '\r':
			// drop
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// winAnsiByte maps a rune onto its cp1252 byte, falling back to '?'.
func winAnsiByte(r rune) byte {
	if r < 0x80 {
		return byte(r)
	}
	// Latin-1 Supplement maps 1:1 onto cp1252 A0-FF.
	if r >= 0xA0 && r <= 0xFF {
		return byte(r)
	}
	if b, ok := cp1252Special[r]; ok {
		return b
	}
	if r == utf8.RuneError {
		return '?'
	}
	return '?'
}

var cp1252Special = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86,
	'‡': 0x87, 'ˆ': 0x88, '‰': 0x89, 'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C,
	'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95,
	'–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B,
	'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
	'\u00a0': ' ', '\u2011': '-', '\u2212': '-', '\u00b5': 0xB5,
}

// --- glyph metrics ----------------------------------------------------------

// Helvetica advance widths in 1/1000 em for printable ASCII, indexed from
// 0x20. Values are Adobe's core-14 AFM metrics.
var helvWidths = [96]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584, 0,
}

var helvBoldWidths = [96]int{
	278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611,
	975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556,
	333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611,
	611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584, 0,
}

// nonASCIIWidths covers the cp1252 extras this app actually prints.
var nonASCIIWidths = map[rune]int{
	'€': 556, '—': 1000, '–': 556, '’': 222, '‘': 222, '“': 333, '”': 333,
	'•': 350, '…': 1000, '™': 1000, '°': 400, '±': 584, '×': 584, '÷': 584,
	'£': 556, '¥': 556, '©': 737, '®': 737, '§': 556, '¶': 556, '·': 278,
	'«': 556, '»': 556, '¿': 611, '¡': 333,
}

// isSerif reports whether a face belongs to the Times family.
func isSerif(f Font) bool {
	return f == Times || f == TimesBold || f == TimesItalic || f == TimesBoldItalic
}

// serifWidth returns Times advance widths. Values come from Adobe's core-14
// AFM metrics; an unknown glyph falls back to the width of 'n', which keeps
// wrapping conservative rather than overrunning the column.
func serifWidth(r rune, f Font) int {
	bold := f == TimesBold || f == TimesBoldItalic
	if r >= 0x20 && r <= 0x7e {
		idx := int(r) - 0x20
		if bold {
			return timesBoldWidths[idx]
		}
		return timesWidths[idx]
	}
	if w, ok := nonASCIIWidths[r]; ok {
		// Times runs slightly narrower than Helvetica for punctuation.
		w = int(float64(w) * 0.9)
		if bold {
			return int(float64(w) * 1.05)
		}
		return w
	}
	if bold {
		return timesBoldWidths[int('n'-0x20)]
	}
	return timesWidths[int('n'-0x20)]
}

// Times-Roman advances, 1/1000 em, indexed from 0x20.
var timesWidths = [96]int{
	250, 333, 408, 500, 500, 833, 778, 180, 333, 333, 500, 564, 250, 333, 250, 278,
	500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 278, 278, 564, 564, 564, 444,
	921, 722, 667, 667, 722, 611, 556, 722, 722, 333, 389, 722, 611, 889, 722, 722,
	556, 722, 667, 556, 611, 722, 722, 944, 722, 722, 611, 333, 278, 333, 469, 500,
	333, 444, 500, 444, 500, 444, 333, 500, 500, 278, 278, 500, 278, 778, 500, 500,
	500, 500, 333, 389, 278, 500, 500, 722, 500, 500, 444, 480, 200, 480, 541, 0,
}

// Times-Bold advances, 1/1000 em, indexed from 0x20.
var timesBoldWidths = [96]int{
	250, 333, 555, 500, 500, 1000, 833, 278, 333, 333, 500, 570, 250, 333, 250, 278,
	500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 333, 333, 570, 570, 570, 500,
	930, 722, 667, 722, 722, 667, 611, 778, 778, 389, 500, 778, 667, 944, 722, 778,
	611, 778, 722, 556, 667, 722, 722, 1000, 722, 722, 667, 333, 278, 333, 581, 500,
	333, 500, 556, 444, 556, 444, 333, 500, 556, 278, 333, 556, 278, 833, 556, 500,
	556, 556, 444, 389, 333, 556, 500, 722, 500, 500, 444, 394, 220, 394, 520, 0,
}

func glyphWidth(r rune, f Font) int {
	if isSerif(f) {
		return serifWidth(r, f)
	}
	bold := f == HelveticaBold || f == HelveticaBoldOblique
	if r >= 0x20 && r <= 0x7e {
		idx := int(r) - 0x20
		if bold {
			return helvBoldWidths[idx]
		}
		return helvWidths[idx]
	}
	if w, ok := nonASCIIWidths[r]; ok {
		if bold {
			return int(float64(w) * 1.05)
		}
		return w
	}
	if r >= 0xA0 && r <= 0xFF {
		// Latin-1 accents are within a few units of the base letter; 556 is a
		// safe middle for the layout purposes this is used for.
		return 556
	}
	if w, ok := nonASCIIWidths['?']; ok {
		return w
	}
	if bold {
		return helvBoldWidths[int('?'-0x20)]
	}
	return helvWidths[int('?'-0x20)]
}

// Pt is a convenience for point arithmetic in reports.
func Pt(v float64) float64 { return math.Round(v*100) / 100 }
