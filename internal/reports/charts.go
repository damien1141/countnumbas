package reports

import (
	"fmt"
	"math"
	"strings"

	"countnumbas/internal/pdf"
)

// Charts for the editorial statements.
//
// The rules here are deliberately narrow, following the same guidance the
// reference document system uses: a chart must add a dimension the table cannot
// — trend, composition, distribution — and is never decoration. Concretely:
//
//   - every chart is drawn from the same ledger numbers the table uses, so a
//     mark can never disagree with a figure;
//   - there are at most two charts per statement;
//   - one focal series in the brand accent, everything else neutral;
//   - axis steps snap to 1/2/2.5/5 so ticks are round numbers, and bars always
//     start at zero.
//
// The geometry (plot height, type sizes, tick rounding, bar widths) is ported
// from Kami's chart generator so a Consonance chart and a Kami document look
// like they came from the same hand.

// chartBase is the nominal plot column width in points. Charts are drawn at
// this width and scaled to the content width, which keeps the type-to-plot
// ratio consistent whether the chart sits in a full-width statement or a
// narrower invoice.
const chartBase = 680.0

// niceScale rounds [lo,hi] out to an axis with a 1/2/2.5/5 step, returning the
// snapped bounds and the step. This is what stops axes reading 0, 3.7, 7.4.
func niceScale(lo, hi float64, includeZero bool) (float64, float64, float64) {
	if includeZero {
		lo = math.Min(lo, 0)
		hi = math.Max(hi, 0)
	}
	if hi == lo {
		hi = lo + 1
		if hi == 0 {
			hi = 1
		}
	}
	raw := (hi - lo) / 6
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step := mag * 10
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*mag >= raw-1e-12 {
			step = m * mag
			break
		}
	}
	loN := math.Floor(lo/step+1e-9) * step
	hiN := math.Ceil(hi/step-1e-9) * step
	return loN, hiN, step
}

// stepDecimals gives tick labels the precision of the step, not the data, so a
// 0–20-by-5 axis prints integers.
func stepDecimals(step float64) int {
	for dec := 0; dec < 5; dec++ {
		p := math.Pow(10, float64(dec))
		if math.Abs(step*p-math.Round(step*p)) < 1e-9 {
			return dec
		}
	}
	return 4
}

// ChartSpec is the data a chart draws. Values are cents for money series.
type ChartSpec struct {
	Title      string
	Categories []string
	Series     []ChartSeries
	// Money formats the value labels (nil means plain numbers).
	Money func(int64) string
	// Unit is the axis caption, e.g. the currency symbol.
	Unit string
	// Zero forces the axis to include zero (bars always do).
	Zero bool
	// Divisor converts stored values to axis units. Money series are stored in
	// cents, so money charts pass 100 and the axis reads £1,200 not 120,000.
	Divisor float64
}

// axisValue converts a stored value into the unit the axis is drawn in.
func (spec ChartSpec) axisValue(v int64) float64 {
	d := spec.Divisor
	if d <= 0 {
		d = 1
	}
	return float64(v) / d
}

// ChartSeries is one plotted line or bar set.
type ChartSeries struct {
	Name   string
	Values []int64
}

// chartGeometry holds the layout constants shared by every chart type.
type chartGeometry struct {
	w, h    float64
	top     float64
	base    float64
	plotH   float64
	labelY  float64
	legendY float64
}

func newGeometry(w, h float64) chartGeometry {
	g := chartGeometry{w: w, h: h, top: 24, base: 224}
	g.plotH = g.base - g.top
	g.labelY = g.base + 22
	g.legendY = g.base + 44
	return g
}

// chartScale maps nominal chart units onto the page: the chart is drawn in
// 680-wide space and shrunk to fit the content column.
type chartScale struct {
	f    float64 // points per nominal unit
	x, y float64 // origin of the chart block on the page
}

func (s chartScale) px(v float64) float64 { return s.x + v*s.f }
func (s chartScale) py(v float64) float64 { return s.y + v*s.f }

// DrawTrendLine renders a single-series time trend. Used for revenue, cash, and
// monthly profit: the shape of the year is the point.
func DrawTrendLine(d *pdf.Doc, t Theme, spec ChartSpec) float64 {
	if len(spec.Categories) < 2 || len(spec.Series) == 0 {
		return 0
	}
	g := newGeometry(chartBase, 280)
	return drawLineChart(d, t, spec, g, true)
}

// DrawBars renders categorical bars — a comparison across months or quarters
// where absolute magnitude matters more than the line's shape.
func DrawBars(d *pdf.Doc, t Theme, spec ChartSpec) float64 {
	if len(spec.Categories) < 1 || len(spec.Series) == 0 {
		return 0
	}
	g := newGeometry(chartBase, 280)
	return drawBarChart(d, t, spec, g)
}

// DrawComposition renders a horizontal bar breakdown — a share split into parts
// where the reader needs to read the labels, not compare angles.
func DrawComposition(d *pdf.Doc, t Theme, spec ChartSpec) float64 {
	if len(spec.Series) == 0 || len(spec.Series[0].Values) == 0 {
		return 0
	}
	return drawHBarChart(d, t, spec)
}

// seriesColor returns the colour for series index i, wrapping the theme palette
// so a chart with more series than accents never runs out.
func (t Theme) seriesColor(i int) pdf.RGB {
	if len(t.Series) == 0 {
		return t.Accent
	}
	return t.Series[i%len(t.Series)]
}

// fmtTick renders an axis tick at the step's precision.
func fmtTick(v float64, dec int) string {
	if dec <= 0 {
		return withThousands(int64(math.Round(v)))
	}
	// Fractional ticks keep their step precision (0.5, 1.5 …) and get the same
	// thousands grouping on the integer part.
	whole := int64(v)
	frac := math.Abs(v-float64(whole)) * math.Pow(10, float64(dec))
	sep := "."
	if v < 0 && whole == 0 {
		sep = "-0."
		return sep + fmt.Sprintf("%0*d", dec, int64(math.Round(frac)))
	}
	return withThousands(whole) + "." + fmt.Sprintf("%0*d", dec, int64(math.Round(frac)))
}

func withThousands(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := fmt.Sprintf("%d", v)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Axis
// ---------------------------------------------------------------------------

// drawYAxis draws the horizontal grid, tick labels and the zero/baseline rule.
// The label column is measured from the widest tick so the plot always starts at
// the same left edge as the type column.
func drawYAxis(d *pdf.Doc, t Theme, s chartScale, g chartGeometry, x0, x1, lo, hi, step float64) {
	dec := stepDecimals(step)
	ticks := int(math.Round((hi - lo) / step))
	ymap := func(v float64) float64 {
		return g.base - (v-lo)/(hi-lo)*g.plotH
	}
	for i := 0; i <= ticks; i++ {
		v := lo + float64(i)*step
		y := ymap(v)
		col := t.Grid
		d.HRule(s.px(x0), s.px(x1), s.py(y), col, 0.4*s.f)
		d.TextRight(s.px(x0)-6*s.f, s.py(y)+3*s.f, 8.5*s.f, t.Body, t.InkMuted, fmtTick(v, dec))
	}
}

// plotLeft computes the left edge in nominal units, leaving room for the
// widest tick label.
func plotLeft(d *pdf.Doc, t Theme, s chartScale, lo, hi, step float64, _ string) float64 {
	dec := stepDecimals(step)
	ticks := int(math.Round((hi - lo) / step))
	var widest float64
	for i := 0; i <= ticks; i++ {
		w := pdf.WidthOf(fmtTick(lo+float64(i)*step, dec), t.Body, 8.5*s.f)
		if w > widest {
			widest = w
		}
	}
	// Labels are drawn right-aligned at (x0 - tickGap), so the widest one
	// starts at x0 - tickGap - widest. Reserving exactly that much puts the
	// left-most tick on the content column, sharing an edge with the table.
	const tickGap = 6.0
	return (widest)/s.f + tickGap
}

// ---------------------------------------------------------------------------
// Line chart
// ---------------------------------------------------------------------------

func drawLineChart(d *pdf.Doc, t Theme, spec ChartSpec, g chartGeometry, withEndLabels bool) float64 {
	scaleF := d.Width() / g.w
	d.Need(g.h*scaleF + 10)
	s := chartScale{f: scaleF, x: d.Margins0(), y: d.Y()}

	blo, bhi := seriesBounds(spec)
	lo, hi, step := niceScale(blo, bhi, spec.Zero)
	// A percentage or money axis reads better anchored at a round floor; keep
	// zero in only when the caller asked.
	x0 := plotLeft(d, t, s, lo, hi, step, spec.Unit)

	// The end label is drawn just right of the final point, so the plot has to
	// stop early enough to hold it. The reserve is the label's own width plus a
	// small gap; the label's right edge then lands exactly on g.w, which is the
	// content column. Getting this wrong is invisible until you measure it: the
	// label used to finish 8 chart-units (about 6pt) short of every table edge
	// on the page.
	// The plot area is the full chart width minus whatever the end label needs.
	// The label is drawn right-aligned into a Box, so its right edge IS the
	// column edge; nothing here has to add an offset back.
	const endGap = 8.0
	plotBox := pdf.NewBox(0, g.w)
	if withEndLabels {
		endW := 0.0
		for _, ser := range spec.Series {
			if len(ser.Values) == 0 {
				continue
			}
			label := spec.Money(ser.Values[len(ser.Values)-1])
			if w := pdf.WidthOf(label, t.LabelB, 7.5*s.f) / s.f; w > endW {
				endW = w
			}
		}
		if endW > 0 {
			plotBox = plotBox.InsetRight(endW + endGap)
		}
	}
	x1 := plotBox.Right()

	ymap := func(v float64) float64 {
		return g.base - (v-lo)/(hi-lo)*g.plotH
	}

	drawYAxis(d, t, s, g, x0, x1, lo, hi, step)

	n := len(spec.Categories)
	xs := make([]float64, n)
	if n == 1 {
		xs[0] = (x0 + x1) / 2
	} else {
		for i := 0; i < n; i++ {
			xs[i] = x0 + float64(i)*(x1-x0)/float64(n-1)
		}
	}

	// Baseline.
	d.HRule(s.px(x0), s.px(x1), s.py(g.base), t.Ink, 0.6*s.f)

	// Vertical guides at each category.
	for i := 1; i < n-1; i++ {
		d.DashedLine(s.px(xs[i]), s.py(g.top), s.px(xs[i]), s.py(g.base), t.Grid, 0.3*s.f, 2*s.f, 3*s.f)
	}

	for si, series := range spec.Series {
		col := t.seriesColor(si)
		pts := make([][2]float64, 0, n)
		for i := 0; i < n && i < len(series.Values); i++ {
			pts = append(pts, [2]float64{s.px(xs[i]), s.py(ymap(spec.axisValue(series.Values[i])))})
		}
		if len(pts) < 2 {
			continue
		}
		width := 1.6 * s.f
		if si > 0 {
			width = 1.1 * s.f
		}
		d.Polyline(pts, col, width)
		// Dots only on the primary series, and small — a scatter of markers on
		// every line is the noise the reference warns about.
		if si == 0 {
			for i, p := range pts {
				r := 1.6 * s.f
				if i == len(pts)-1 {
					r = 2.2 * s.f
				}
				d.Circle(p[0], p[1], r, &col, nil, 0)
			}
		}
	}

	// Legend: two unlabelled lines are unreadable, so a multi-series chart
	// always says which line is which.
	if len(spec.Series) > 1 {
		drawn := 0
		for _, ser := range spec.Series {
			if len(ser.Values) > 0 {
				drawn++
			}
		}
		if drawn > 1 {
			ly := g.labelY + 16
			d.HRule(s.px(x0), s.px(g.w-4), s.py(ly), t.Grid, 0.5*s.f)
			cx := x0
			for si, ser := range spec.Series {
				if len(ser.Values) == 0 {
					continue
				}
				col := t.seriesColor(si)
				d.Rect(s.px(cx), s.py(ly+7), 9*s.f, 2.4*s.f, &col, nil, 0)
				d.TextAt(s.px(cx+13), s.py(ly+11), 8.5*s.f, t.Body, t.InkLight, ser.Name)
				cx += 13 + (pdf.WidthOf(ser.Name, t.Body, 8.5*s.f) / s.f) + 20
			}
			// The legend row extends the chart block, so the caller's cursor
			// advance must cover it.
			g.h = ly + 22
		}
	}

	// Category labels, thinned so they never collide.
	every := 1
	if n > 8 {
		every = int(math.Ceil(float64(n) / 8))
	}
	for i := 0; i < n; i += every {
		d.TextCenter(s.px(xs[i]), s.py(g.labelY), 8.5*s.f, t.Body, t.InkMuted, spec.Categories[i])
	}

	if withEndLabels {
		// One label per series at the line's end, spread apart so two series
		// finishing at similar heights never overprint.
		type endLabel struct {
			y  float64
			si int
			v  int64
		}
		var ends []endLabel
		for si, ser := range spec.Series {
			if len(ser.Values) == 0 {
				continue
			}
			v := ser.Values[len(ser.Values)-1]
			ends = append(ends, endLabel{y: ymap(spec.axisValue(v)), si: si, v: v})
		}
		// Sort by vertical position, then enforce a minimum gap.
		for i := 1; i < len(ends); i++ {
			for j := i; j > 0 && ends[j].y < ends[j-1].y; j-- {
				ends[j], ends[j-1] = ends[j-1], ends[j]
			}
		}
		const minGap = 9.0
		for i := 1; i < len(ends); i++ {
			if ends[i].y-ends[i-1].y < minGap {
				ends[i].y = ends[i-1].y + minGap
			}
		}
		for _, e := range ends {
			// Right-aligned so the label's right edge is the content column.
			d.TextRight(s.px(g.w), s.py(e.y)+3*s.f, 7.5*s.f, t.LabelB, t.seriesColor(e.si), spec.Money(e.v))
		}
	}

	// Claim the vertical space the chart occupied so the next block starts
	// below it rather than through it.
	d.SetY(s.y + g.h*scaleF - 6)
	return g.h * scaleF
}

// ---------------------------------------------------------------------------
// Bar chart
// ---------------------------------------------------------------------------

func drawBarChart(d *pdf.Doc, t Theme, spec ChartSpec, g chartGeometry) float64 {
	scaleF := d.Width() / g.w
	d.Need(g.h*scaleF + 10)
	s := chartScale{f: scaleF, x: d.Margins0(), y: d.Y()}

	blo, bhi := seriesBounds(spec)
	lo, hi, step := niceScale(blo, bhi, true)
	x0 := plotLeft(d, t, s, lo, hi, step, spec.Unit)
	x1 := g.w - 4

	ymap := func(v float64) float64 { return g.base - (v-lo)/(hi-lo)*g.plotH }
	drawYAxis(d, t, s, g, x0, x1, lo, hi, step)

	zero := ymap(0)
	d.HRule(s.px(x0), s.px(x1), s.py(zero), t.Ink, 0.6*s.f)

	n := len(spec.Categories)
	ns := len(spec.Series)
	gw := (x1 - x0) / float64(n)
	bw := math.Min(48, gw*0.52)
	if ns > 1 {
		bw = math.Min(30, (gw*0.7-8*float64(ns-1))/float64(ns))
	}
	total := float64(ns)*bw + 8*float64(ns-1)

	for i := 0; i < n; i++ {
		cx := x0 + gw*(float64(i)+0.5)
		for si, series := range spec.Series {
			if i >= len(series.Values) {
				continue
			}
			v := spec.axisValue(series.Values[i])
			bx := cx - total/2 + float64(si)*(bw+8)
			top, bottom := ymap(v), zero
			if v < 0 {
				top, bottom = zero, ymap(v)
			}
			col := t.seriesColor(si)
			if top == bottom {
				// A zero month still gets a hairline so the category reads as
				// present-but-empty rather than missing.
				d.HRule(s.px(bx), s.px(bx+bw), s.py(zero), col, 0.8*s.f)
			} else {
				d.Rect(s.px(bx), s.py(top), bw*s.f, (bottom-top)*s.f, &col, nil, 0)
			}
		}
		d.TextCenter(s.px(cx), s.py(g.labelY), 8.5*s.f, t.Body, t.InkMuted, spec.Categories[i])
	}

	d.SetY(s.y + g.h*scaleF - 6)
	return g.h * scaleF
}

// ---------------------------------------------------------------------------
// Horizontal composition bars
// ---------------------------------------------------------------------------

// drawHBarChart renders labelled proportions as a ranked horizontal bar list.
// Chosen over a donut whenever there are more than a few parts or the labels
// need to be read — angles are hard to judge, lengths are not.
func drawHBarChart(d *pdf.Doc, t Theme, spec ChartSpec) float64 {
	series := spec.Series[0]
	n := len(series.Values)
	if n == 0 {
		return 0
	}
	labelW := 0.0
	for _, c := range spec.Categories {
		if w := pdf.WidthOf(c, t.Body, 8.5); w > labelW {
			labelW = w
		}
	}
	// Clamp the label column so one long category cannot eat the plot.
	maxLabel := d.Width() * 0.42
	if labelW > maxLabel {
		labelW = maxLabel
	}
	valueW := 54.0
	barX := d.Margins0() + labelW + 8
	barW := d.Width() - labelW - valueW - 8
	if barW < 40 {
		return 0
	}

	rowH := 15.0
	blockH := float64(n)*rowH + 4
	d.Need(blockH + 6)
	top := d.Y()

	var maxV int64
	for _, v := range series.Values {
		if v > maxV {
			maxV = v
		}
	}
	if maxV <= 0 {
		return 0
	}

	for i, v := range series.Values {
		y := top + float64(i)*rowH
		label := spec.Categories[i]
		if i >= len(spec.Categories) {
			label = ""
		}
		d.TextAt(d.Margins0(), y+9.5, 8.5, t.Body, t.InkLight, d.Truncate(label, 8.5, t.Body, labelW))

		frac := float64(v) / float64(maxV)
		w := barW * frac
		if w < 0.6 && v > 0 {
			w = 0.6
		}
		// The first item is the focal series; the rest recede to neutral tints.
		col := t.seriesColor(0)
		if i > 0 {
			col = pdf.Tint(t.seriesColor(0), 0.72+0.05*float64(i%4))
		}
		d.Rect(barX, y+3, w, rowH-6, &col, nil, 0)

		d.TextRight(d.Margins0()+d.Width(), y+9.5, 8.5, t.LabelB, t.InkLight, spec.Money(v))
	}
	d.SetY(top + blockH)
	return blockH
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func seriesBounds(spec ChartSpec) (float64, float64) {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, s := range spec.Series {
		for _, v := range s.Values {
			f := spec.axisValue(v)
			lo = math.Min(lo, f)
			hi = math.Max(hi, f)
		}
	}
	if math.IsInf(lo, 0) || math.IsInf(hi, 0) {
		return 0, 1
	}
	return lo, hi
}

// chartCaption states the insight, not the data range — the reference is
// explicit that a chart titled with its axes is wasted space.
func chartCaption(d *pdf.Doc, t Theme, caption string) {
	if caption == "" {
		return
	}
	d.Space(5)
	for _, line := range d.Wrap(caption, 8, t.Italic, d.Width()) {
		d.Line(8, t.Italic, t.InkMuted, line)
	}
	d.Space(12)
}
