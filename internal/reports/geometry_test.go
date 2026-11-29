package reports

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strconv"
	"testing"

	"countnumbas/internal/pdf"
	"countnumbas/internal/store"
)

// Geometry tests. These exist because the render layer had NO test that checked
// where anything actually landed, which let a 5.9pt misalignment survive two
// rounds of "fixes". Presence assertions ("the text appears") cannot catch a
// layout bug; only measuring positions can.
//
// The contract under test: every statement's ink must agree with the content
// column, so a reader sees one left edge and one right edge per page.

const (
	pageWidth = 595.276
	marginLR  = 48.0
	colLeft   = marginLR
	colRight  = pageWidth - marginLR
	// Sub-point slack for glyph side bearings (e.g. "7" and "." carry their own
	// whitespace, so a right-aligned run can end a fraction short).
	geometrySlack = 0.6
)

// textRun is one positioned string extracted from a content stream.
type textRun struct {
	x, y     float64 // text origin
	size     float64
	text     string
	rightEnd float64 // x + measured width
}

var (
	// The writer emits: BT /Fn <size> Tf 1 0 0 1 <x> <y> Tm (<text>) Tj ET
	reTmTj = regexp.MustCompile(`/(F\d+) ([\d.-]+) Tf 1 0 0 1 ([\d.-]+) ([\d.-]+) Tm \(((?:[^()\\]|\\.)*)\) Tj`)
)

// runsOf extracts positioned text runs from every inflated content stream.
func runsOf(t *testing.T, body []byte) []textRun {
	t.Helper()
	var out []textRun
	for _, chunk := range inflateAll(t, body) {
		for _, m := range reTmTj.FindAllStringSubmatch(chunk, -1) {
			face := fontForName(m[1])
			size, _ := strconv.ParseFloat(m[2], 64)
			x, _ := strconv.ParseFloat(m[3], 64)
			y, _ := strconv.ParseFloat(m[4], 64)
			text := unescapePDF(m[5])
			w := pdf.WidthOf(text, face, size)
			out = append(out, textRun{x: x, y: y, size: size, text: text, rightEnd: x + w})
		}
	}
	return out
}

// inflateAll returns every readable content stream in the document.
func inflateAll(t *testing.T, body []byte) []string {
	t.Helper()
	var out []string
	rest := body
	for {
		i := bytes.Index(rest, []byte("stream\n"))
		if i < 0 {
			break
		}
		start := i + len("stream\n")
		end := bytes.Index(rest[start:], []byte("\nendstream"))
		if end < 0 {
			break
		}
		raw := rest[start : start+end]
		if zr, err := zlib.NewReader(bytes.NewReader(raw)); err == nil {
			if plain, err := io.ReadAll(zr); err == nil {
				out = append(out, string(plain))
			}
			zr.Close()
		}
		rest = rest[start+end:]
	}
	return out
}

// fontForName maps the PDF resource name back to a face, because serif and
// sans have different metrics: measuring Times text with Helvetica widths
// reports widths that are simply wrong.
func fontForName(n string) pdf.Font {
	switch n {
	case "F5":
		return pdf.Times
	case "F6":
		return pdf.TimesBold
	case "F7":
		return pdf.TimesItalic
	case "F8":
		return pdf.TimesBoldItalic
	case "F2":
		return pdf.HelveticaBold
	case "F3":
		return pdf.HelveticaOblique
	case "F4":
		return pdf.HelveticaBoldOblique
	default:
		return pdf.Helvetica
	}
}

func unescapePDF(s string) string {
	// The stream is WinAnsi, not UTF-8. Bytes above 0x7f are single-byte
	// codepoints (0x96 = en dash) and must be widened to runes, or WidthOf
	// measures a broken rune and reports a width the writer never used.
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			default:
				out = append(out, s[i])
			}
			continue
		}
		if s[i] >= 0x80 {
			r, ok := winAnsiRune(s[i])
			if ok {
				out = append(out, []byte(string(r))...)
				continue
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

// winAnsiRune maps a WinAnsi byte above 0x7f to its rune, covering the marks
// this writer emits (dashes, quotes, currency, bullet).
func winAnsiRune(b byte) (rune, bool) {
	switch b {
	case 0x95:
		return '•', true
	case 0x96:
		return '–', true
	case 0x97:
		return '—', true
	case 0x91:
		return '‘', true
	case 0x92:
		return '’', true
	case 0x93:
		return '“', true
	case 0x94:
		return '”', true
	case 0x80:
		return '€', true
	case 0xA3:
		return '£', true
	case 0xA5:
		return '¥', true
	case 0xB7:
		return '·', true
	case 0xE9:
		return 'é', true
	}
	return 0, false
}

// TestNoInkOutsideTheColumn is the regression test for the misalignments that
// shipped: no text may be placed outside the content column.
func TestNoInkOutsideTheColumn(t *testing.T) {
	l := NewLedger(chartFixture(), Accrual, "2025-09-15")
	for _, style := range []string{"classic", "kami"} {
		for _, id := range []ReportID{
			ReportProfitLoss, ReportIncomeStatement, ReportExpenses,
			ReportRevenueByClient, ReportAging, ReportTax, ReportCashFlow,
			ReportRetainers, ReportProjectProfit, ReportForecast, ReportInsights,
		} {
			body, err := Build(l, id, Options{Period: YearPeriod(2025), Style: style})
			if err != nil {
				t.Fatalf("%s/%s: %v", style, id, err)
			}
			for _, r := range runsOf(t, body) {
				if r.x < colLeft-geometrySlack {
					t.Errorf("%s/%s: text %q starts at x=%.1f, left of the column (%.1f)",
						style, id, r.text, r.x, colLeft)
				}
				if r.rightEnd > colRight+geometrySlack {
					t.Errorf("%s/%s: text %q ends at x=%.1f, right of the column (%.1f)",
						style, id, r.text, r.rightEnd, colRight)
				}
			}
		}
	}
}

// TestChartEndLabelReachesTheColumn guards the specific bug that took three
// attempts: the chart end label reserved space for its own width and then drew
// from an offset, leaving it 5.9pt short of the column edge.
//
// This must be tested on a chart drawn ALONE. Measuring a whole statement is
// useless here because the table rows already reach the column, so their width
// masks a short label.
func TestChartEndLabelReachesTheColumn(t *testing.T) {
	doc := pdf.New(pdf.Options{})
	spec := ChartSpec{
		Categories: []string{"Jan", "Feb", "Mar", "Apr"},
		Series: []ChartSeries{
			{Name: "Revenue", Values: []int64{1_200_000, 900_000, 1_500_000, 1_100_000}},
		},
		Money:   func(c int64) string { return Fmt(c, "£") },
		Divisor: 100,
	}
	DrawTrendLine(doc, Kami(), spec)

	body, err := doc.Bytes()
	if err != nil {
		t.Fatalf("bytes: %v", err)
	}
	runs := runsOf(t, body)
	if len(runs) == 0 {
		t.Fatal("no positioned text found in the chart")
	}

	// The end label is the right-most run drawn by the chart. It must land on
	// the column edge, not a fudge factor short of it.
	var rightMost textRun
	for _, r := range runs {
		if r.rightEnd > rightMost.rightEnd {
			rightMost = r
		}
	}
	if rightMost.rightEnd < colRight-geometrySlack {
		t.Errorf("chart's right-most text %q ends at x=%.2f, %.2fpt short of the column (%.2f)",
			rightMost.text, rightMost.rightEnd, colRight-rightMost.rightEnd, colRight)
	}
	if rightMost.rightEnd > colRight+geometrySlack {
		t.Errorf("chart's right-most text %q ends at x=%.2f, past the column (%.2f)",
			rightMost.text, rightMost.rightEnd, colRight)
	}
}

// TestClassicAndKamiShareTheColumn pins that both looks draw to the same
// content box. A theme that changed the margins would silently break every
// alignment assumption in this file.
func TestClassicAndKamiShareTheColumn(t *testing.T) {
	l := NewLedger(chartFixture(), Accrual, "2025-09-15")
	edges := map[string][2]float64{}
	for _, style := range []string{"classic", "kami"} {
		body, err := Build(l, ReportProfitLoss, Options{Period: YearPeriod(2025), Style: style})
		if err != nil {
			t.Fatal(err)
		}
		var lo, hi float64 = 1e9, -1e9
		for _, r := range runsOf(t, body) {
			if r.x < lo {
				lo = r.x
			}
			if r.rightEnd > hi {
				hi = r.rightEnd
			}
		}
		edges[style] = [2]float64{lo, hi}
	}
	if d := edges["classic"][0] - edges["kami"][0]; d > 1 || d < -1 {
		t.Errorf("left edges differ between themes by %.2fpt", d)
	}
	if d := edges["classic"][1] - edges["kami"][1]; d > 1 || d < -1 {
		t.Errorf("right edges differ between themes by %.2fpt", d)
	}
}

var _ = store.DataVersion
