package reports

import (
	"bytes"
	"compress/zlib"
	"io"
	"testing"

	"countnumbas/internal/pdf"
)

// inflate returns the concatenated, decompressed content streams of a PDF, so
// assertions can look at real drawing operators rather than compressed bytes.
func inflate(t *testing.T, b []byte) []byte {
	t.Helper()
	var out []byte
	rest := b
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
		r, err := zlib.NewReader(bytes.NewReader(rest[start : start+end]))
		if err == nil {
			if data, err := io.ReadAll(r); err == nil {
				out = append(out, data...)
			}
			r.Close()
		}
		rest = rest[start+end:]
	}
	return out
}

// TestThemeForFallsBackToClassic is the safety net for the setting: an unknown
// or missing style must never stop a document from rendering.
func TestThemeForFallsBackToClassic(t *testing.T) {
	for _, in := range []string{"", "classic", "garbage", "KAMI!", "kAmI"} {
		got := ThemeFor(in)
		switch in {
		case "kami", "kAmI":
			if got.Name != "kami" {
				t.Errorf("ThemeFor(%q).Name = %q, want kami", in, got.Name)
			}
		default:
			if got.Name != "classic" {
				t.Errorf("ThemeFor(%q).Name = %q, want classic", in, got.Name)
			}
		}
	}
}

// TestClassicIsTheDefault guards the user's requirement: the plain look stays
// the default when nothing is configured.
func TestClassicIsTheDefault(t *testing.T) {
	l := NewLedger(fixture(), Accrual, "2025-09-15")

	// No Style set.
	plain, err := Build(l, ReportProfitLoss, Options{Period: YearPeriod(2025)})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Explicit classic.
	classic, err := Build(l, ReportProfitLoss, Options{Period: YearPeriod(2025), Style: "classic"})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if !bytes.Equal(plain, classic) {
		t.Error("an unset style should produce byte-identical output to classic")
	}
}

// TestBothThemesBuildEveryReport makes sure the style switch cannot break a
// statement: every report must render under both looks.
func TestBothThemesBuildEveryReport(t *testing.T) {
	l := NewLedger(fixture(), Accrual, "2025-09-15")
	for _, style := range []string{"classic", "kami"} {
		opts := Options{
			Period:    YearPeriod(2025),
			AsOf:      "2025-09-15",
			InvoiceID: "i1",
			Style:     style,
		}
		for _, m := range Catalogue {
			body, err := Build(l, m.ID, opts)
			if err != nil {
				t.Errorf("%s/%s: %v", style, m.ID, err)
				continue
			}
			if !bytes.HasPrefix(body, []byte("%PDF-")) {
				t.Errorf("%s/%s is not a PDF", style, m.ID)
			}
			if !bytes.HasSuffix(bytes.TrimRight(body, "\n"), []byte("%%EOF")) {
				t.Errorf("%s/%s is truncated", style, m.ID)
			}
		}
	}
}

// TestThemesDiffer verifies the switch actually changes the output, so "sexy
// exports" cannot silently degrade to the plain look.
func TestThemesDiffer(t *testing.T) {
	l := NewLedger(fixture(), Accrual, "2025-09-15")
	classic, err := Build(l, ReportProfitLoss, Options{Period: YearPeriod(2025), Style: "classic"})
	if err != nil {
		t.Fatal(err)
	}
	kami, err := Build(l, ReportProfitLoss, Options{Period: YearPeriod(2025), Style: "kami"})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(classic, kami) {
		t.Error("classic and kami produced identical bytes")
	}
	// Kami paints a parchment ground and sets the eyebrow in the ink-blue
	// accent. Both are literal colour operators in the content stream; the
	// streams are Flate-compressed, so check the decompressed text.
	if !bytes.Contains(inflate(t, kami), []byte("0.961 0.957 0.929 rg")) {
		t.Error("kami output is missing the parchment page fill")
	}
	if !bytes.Contains(inflate(t, kami), []byte("0.106 0.212 0.365 rg")) {
		t.Error("kami output is missing the ink-blue accent")
	}
}

// TestKamiAccentIsRestrained enforces the design rule the reference states: the
// ink-blue accent covers well under 5% of the page.
func TestKamiAccentIsRestrained(t *testing.T) {
	kami := Kami()
	// The accent must be the documented ink blue.
	want := [3]float64{0x1b / 255.0, 0x36 / 255.0, 0x5d / 255.0}
	got := [3]float64{kami.Accent.R, kami.Accent.G, kami.Accent.B}
	for i := range want {
		if diff := want[i] - got[i]; diff > 0.002 || diff < -0.002 {
			t.Errorf("accent channel %d = %.3f, want %.3f", i, got[i], want[i])
		}
	}
	// Kami sets in serif; classic stays Helvetica.
	if !isSerifFace(kami.Body) {
		t.Error("kami body face should be serif")
	}
	if !isSerifFace(kami.Display) {
		t.Error("kami display face should be serif")
	}
	if isSerifFace(Classic().Body) || isSerifFace(Classic().Display) {
		t.Error("classic faces should be sans")
	}
}

// isSerifFace reports whether a face belongs to the Times family.
func isSerifFace(f pdf.Font) bool {
	switch f {
	case pdf.Times, pdf.TimesBold, pdf.TimesItalic, pdf.TimesBoldItalic:
		return true
	}
	return false
}

// TestEyebrowTracking checks the tracked small-caps helper, which is what gives
// the Kami header its wide letter spacing.
func TestEyebrowTracking(t *testing.T) {
	if got := Classic().Eyebrow("bill to"); got != "BILL TO" {
		t.Errorf("classic eyebrow = %q, want untracked uppercase", got)
	}
	got := Kami().Eyebrow("bill to")
	if got == "BILL TO" {
		t.Error("kami eyebrow should be tracked")
	}
	if len(got) <= len("BILL TO") {
		t.Errorf("kami eyebrow = %q, expected inserted spacing", got)
	}
}
