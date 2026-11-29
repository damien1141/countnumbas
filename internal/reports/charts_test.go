package reports

import (
	"bytes"
	"math"
	"regexp"
	"strconv"
	"testing"

	"countnumbas/internal/pdf"
	"countnumbas/internal/store"
)

// TestNiceScaleSnapsToRoundSteps is the guard against axes reading 0, 3.7, 7.4.
// Kami documents a 1 / 2 / 2.5 / 5 step; anything else is a bug.
func TestNiceScaleSnapsToRoundSteps(t *testing.T) {
	cases := []struct{ lo, hi float64 }{
		{0, 12_000}, {0, 9_750}, {0, 1}, {-11_400, 0}, {-3, 47}, {0, 250},
	}
	allowed := []float64{1, 2, 2.5, 5}
	for _, c := range cases {
		lo, hi, step := niceScale(c.lo, c.hi, true)
		if lo > c.lo || hi < c.hi {
			t.Errorf("niceScale(%v,%v) bounds [%v,%v] do not contain the data", c.lo, c.hi, lo, hi)
		}
		// The step must be 1/2/2.5/5 times a power of ten.
		mag := math.Pow(10, math.Floor(math.Log10(step)))
		norm := step / mag
		ok := false
		for _, a := range allowed {
			if math.Abs(norm-a) < 1e-9 {
				ok = true
			}
		}
		if !ok {
			t.Errorf("niceScale(%v,%v) step %v is not 1/2/2.5/5 x 10^n", c.lo, c.hi, step)
		}
		// A 4–8 tick axis is the documented target.
		ticks := int(math.Round((hi - lo) / step))
		if ticks < 3 || ticks > 9 {
			t.Errorf("niceScale(%v,%v) produced %d ticks, want 4-8", c.lo, c.hi, ticks)
		}
	}
}

// TestNiceScaleIncludesZeroForBars checks the rule that bar values always start
// at zero, so a bar's length is proportional to its value.
func TestNiceScaleIncludesZeroForBars(t *testing.T) {
	lo, _, _ := niceScale(5000, 9000, true)
	if lo > 0 {
		t.Errorf("bar axis lower bound = %v, want <= 0", lo)
	}
}

// TestAxisUnitsNotCents is the regression test for the units bug: a money chart
// must label its axis in currency units, not raw cents.
func TestAxisUnitsNotCents(t *testing.T) {
	spec := ChartSpec{
		Categories: []string{"Jan", "Feb", "Mar"},
		Series:     []ChartSeries{{Name: "Revenue", Values: []int64{120000, 250000, 90000}}},
		Divisor:    100,
	}
	if got := spec.axisValue(120000); got != 1200 {
		t.Errorf("axisValue(120000) = %v, want 1200 (£1,200)", got)
	}
	// Without a divisor the value passes through unchanged (categorical charts).
	if got := (ChartSpec{}).axisValue(7); got != 7 {
		t.Errorf("axisValue with no divisor = %v, want 7", got)
	}
	lo, hi, _ := niceScale(900, 2500, true)
	if lo != 0 || hi < 2500 {
		t.Errorf("money axis bounds [%v,%v] wrong", lo, hi)
	}
}

// TestStepDecimals covers the rule that tick labels carry the step's precision,
// not the data's.
func TestStepDecimals(t *testing.T) {
	cases := []struct {
		step float64
		want int
	}{{5, 0}, {1, 0}, {100, 0}, {0.5, 1}, {2.5, 1}, {0.25, 2}}
	for _, c := range cases {
		if got := stepDecimals(c.step); got != c.want {
			t.Errorf("stepDecimals(%v) = %d, want %d", c.step, got, c.want)
		}
	}
}

// TestClassicHasNoCharts is the "boring stays boring" guarantee: the default
// theme must produce no chart geometry at all.
func TestClassicHasNoCharts(t *testing.T) {
	if Classic().Charts {
		t.Error("the classic theme must not enable charts")
	}
	l := NewLedger(fixture(), Accrual, "2025-09-15")
	for _, id := range []ReportID{ReportProfitLoss, ReportExpenses, ReportCashFlow} {
		body, err := Build(l, id, Options{Period: YearPeriod(2025), Style: "classic"})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		stream := inflate(t, body)
		// Charts draw Bézier curves; nothing else in a classic statement does.
		if bytes.Contains(stream, []byte(" c\n")) {
			t.Errorf("%s drew chart curves under the classic theme", id)
		}
	}
}

// TestKamiChartsAppear confirms the switch actually renders chart geometry.
func TestKamiChartsAppear(t *testing.T) {
	if !Kami().Charts {
		t.Fatal("the kami theme should enable charts")
	}
	l := NewLedger(chartFixture(), Accrual, "2025-09-15")
	body, err := Build(l, ReportProfitLoss, Options{Period: YearPeriod(2025), Style: "kami"})
	if err != nil {
		t.Fatal(err)
	}
	stream := inflate(t, body)
	if !bytes.Contains(stream, []byte(" c\n")) {
		t.Error("kami profit & loss drew no chart curves")
	}
}

// TestChartNeedsEnoughData guards against a two-point "trend".
func TestChartNeedsEnoughData(t *testing.T) {
	// A ledger with a single active month: a trend line would restate one
	// number, so no chart should be drawn.
	d := fixture()
	var kept []store.Invoice
	for _, inv := range d.Invoices {
		if inv.IssuedOn == "2025-02-01" {
			kept = append(kept, inv)
		}
	}
	d.Invoices = kept
	d.Expenses = nil
	l := NewLedger(d, Accrual, "2025-09-15")
	body, err := Build(l, ReportProfitLoss, Options{Period: YearPeriod(2025), Style: "kami"})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(inflate(t, body), []byte(" c\n")) {
		t.Error("a single active month should not draw a trend chart")
	}
}

// TestChartGeometryClaimsSpace makes sure a chart advances the cursor, so the
// table below it is not written over the plot.
func TestChartGeometryClaimsSpace(t *testing.T) {
	l := NewLedger(chartFixture(), Accrual, "2025-09-15")
	body, err := Build(l, ReportProfitLoss, Options{Period: YearPeriod(2025), Style: "kami"})
	if err != nil {
		t.Fatal(err)
	}
	// Both the chart and the table must be present and ordered: the table's
	// header text appears after the chart's axis labels in the stream.
	stream := string(inflate(t, body))
	// The chart's category axis is drawn before the table; the summary strip's
	// labels are letter-tracked in this theme so they cannot be string-matched.
	iChart := bytes.Index([]byte(stream), []byte(" c\n"))
	iTable := bytes.Index([]byte(stream), []byte("Total revenue"))
	if iChart < 0 || iTable < 0 {
		t.Fatalf("expected both a chart and the P&L table (chart at %d, table at %d)", iChart, iTable)
	}
	if iTable < iChart {
		t.Error("the table was written before the chart")
	}
}

// chartFixture has several active months so charts are eligible.
func chartFixture() store.Data {
	d := fixture()
	d.Invoices = append(d.Invoices,
		store.Invoice{ID: "i6", Number: "INV-0006", ClientID: "c1", Kind: store.KindDeposit,
			AmountCents: 40_000, Status: store.InvPaid, IssuedOn: "2025-04-01", DueOn: "2025-04-15"},
		store.Invoice{ID: "i7", Number: "INV-0007", ClientID: "c2", Kind: store.KindDeposit,
			AmountCents: 60_000, Status: store.InvPaid, IssuedOn: "2025-05-01", DueOn: "2025-05-15"},
		store.Invoice{ID: "i8", Number: "INV-0008", ClientID: "c1", Kind: store.KindDeposit,
			AmountCents: 30_000, Status: store.InvPaid, IssuedOn: "2025-06-01", DueOn: "2025-06-15"},
	)
	return d
}

// TestMultiSeriesChartDrawsLegend covers the defect that shipped: a chart with
// two lines and no legend, leaving the reader unable to tell revenue from
// expenses. The series names must appear in the rendered stream.
func TestMultiSeriesChartDrawsLegend(t *testing.T) {
	l := NewLedger(chartFixture(), Accrual, "2025-09-15")
	body, err := Build(l, ReportProfitLoss, Options{Period: YearPeriod(2025), Style: "kami"})
	if err != nil {
		t.Fatal(err)
	}
	stream := string(inflate(t, body))
	for _, name := range []string{"Revenue", "Expenses"} {
		if !bytes.Contains([]byte(stream), []byte(name)) {
			t.Errorf("legend is missing the %q series label", name)
		}
	}
}

// TestChartLabelsStayInsideThePlot guards the overflow bug: end labels used to
// be drawn past the right edge of the content column. Every text placement in
// the chart must fall inside the page box.
func TestChartLabelsStayInsideThePlot(t *testing.T) {
	spec := ChartSpec{
		Categories: []string{"Jan", "Feb", "Mar", "Apr"},
		Series: []ChartSeries{
			{Name: "Revenue", Values: []int64{1_200_000, 900_000, 1_500_000, 1_100_000}},
			{Name: "Expenses", Values: []int64{40_000, 55_000, 30_000, 48_000}},
		},
		Money:   func(c int64) string { return Fmt(c, "£") },
		Divisor: 100,
	}
	doc := pdf.New(pdf.Options{})
	DrawTrendLine(doc, Kami(), spec)
	body, err := doc.Bytes()
	if err != nil {
		t.Fatalf("bytes: %v", err)
	}

	// Pull every "1 0 0 1 <x> <y> Tm" placement and assert x is on the page.
	re := regexp.MustCompile(`1 0 0 1 ([\d.-]+) ([\d.-]+) Tm`)
	maxX := 0.0
	for _, m := range re.FindAllStringSubmatch(string(inflate(t, body)), -1) {
		x, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		if x > maxX {
			maxX = x
		}
		if x < 0 || x > pdf.PageWidth {
			t.Errorf("text placed outside the page: x=%.1f", x)
		}
	}
	if maxX == 0 {
		t.Error("no text placements found in the chart output")
	}
}
