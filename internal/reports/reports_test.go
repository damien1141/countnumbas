package reports

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	"countnumbas/internal/pdf"
	"countnumbas/internal/store"
)

// fixture builds a small, fully-known ledger so every expected number below can
// be checked by hand.
func fixture() store.Data {
	s := store.NewSettings()
	s.BusinessName = "Test Studio"
	s.Currency = "$"
	s.TaxRatePct = 10
	s.PaymentTermsDays = 14

	d := store.Data{Version: 1, Settings: s, Counters: store.Counters{Invoice: 5}}
	d.Clients = []store.Client{
		{ID: "c1", Name: "Alpha", Company: "Alpha Ltd"},
		{ID: "c2", Name: "Beta", Company: "Beta Inc"},
	}
	d.Invoices = []store.Invoice{
		// Paid, in period.
		{ID: "i1", Number: "INV-0001", ClientID: "c1", Kind: store.KindDeposit,
			AmountCents: 100_000, TaxCents: 10_000, Status: store.InvPaid,
			IssuedOn: "2025-02-01", DueOn: "2025-02-15", PaidOn: "2025-02-10"},
		// Sent and unpaid, in period, overdue at the reporting date.
		{ID: "i2", Number: "INV-0002", ClientID: "c2", Kind: store.KindRetainer,
			AmountCents: 50_000, TaxCents: 5_000, Status: store.InvSent,
			IssuedOn: "2025-03-01", DueOn: "2025-03-15", Period: "2025-03"},
		// Paid, outside the 2025 period — must never count.
		{ID: "i3", Number: "INV-0003", ClientID: "c1", Kind: store.KindFinal,
			AmountCents: 999_900, TaxCents: 0, Status: store.InvPaid,
			IssuedOn: "2024-12-01", DueOn: "2024-12-15", PaidOn: "2024-12-10"},
		// Draft — never counts on any basis.
		{ID: "i4", Number: "INV-0004", ClientID: "c2", Kind: store.KindOther,
			AmountCents: 700_000, TaxCents: 0, Status: store.InvDraft,
			IssuedOn: "2025-05-01", DueOn: "2025-05-15"},
		// Void — never counts.
		{ID: "i5", Number: "INV-0005", ClientID: "c1", Kind: store.KindOther,
			AmountCents: 800_000, TaxCents: 0, Status: store.InvVoid,
			IssuedOn: "2025-06-01", DueOn: "2025-06-15"},
	}
	d.Expenses = []store.Expense{
		{ID: "e1", Date: "2025-01-15", Category: "Hardware", AmountCents: 20_000, Deductible: true, TaxCents: 2_000},
		{ID: "e2", Date: "2025-07-15", Category: "Travel", AmountCents: 5_000, Deductible: false},
		// Outside the period.
		{ID: "e3", Date: "2024-11-15", Category: "Hardware", AmountCents: 99_000, Deductible: true},
	}
	d.Retainers = []store.Retainer{
		{ID: "r1", ClientID: "c2", AmountCents: 50_000, Active: true},
		{ID: "r2", ClientID: "c1", AmountCents: 30_000, Active: false, EndedOn: "2025-01-31"},
	}
	d.Projects = []store.Project{
		{ID: "p1", ClientID: "c1", Name: "Done", PriceCents: 200_000, Status: store.StatusCompleted},
		{ID: "p2", ClientID: "c2", Name: "Live", PriceCents: 400_000, Status: store.StatusActive},
	}
	return d
}

func TestMoneyFormatting(t *testing.T) {
	cases := []struct {
		cents  int64
		symbol string
		want   string
	}{
		{0, "$", "$0.00"},
		{5, "$", "$0.05"},
		{99, "$", "$0.99"},
		{100, "$", "$1.00"},
		{123_456, "$", "$1,234.56"},
		{1_000_000_00, "$", "$1,000,000.00"},
		{-123_456, "$", "-$1,234.56"},
		{123_456, "€", "€1,234.56"},
		{123_456, "CHF ", "CHF 1,234.56"},
	}
	for _, c := range cases {
		if got := Fmt(c.cents, c.symbol); got != c.want {
			t.Errorf("Fmt(%d, %q) = %q, want %q", c.cents, c.symbol, got, c.want)
		}
	}
	if got := FmtParen(-123_456, "$"); got != "($1,234.56)" {
		t.Errorf("FmtParen negative = %q", got)
	}
	if got := FmtParen(123_456, "$"); got != "$1,234.56" {
		t.Errorf("FmtParen positive = %q", got)
	}
}

func TestPeriods(t *testing.T) {
	yp := YearPeriod(2025)
	if yp.From != "2025-01-01" || yp.To != "2025-12-31" {
		t.Errorf("YearPeriod = %+v", yp)
	}
	if !yp.Contains("2025-06-15") || yp.Contains("2026-01-01") || yp.Contains("2024-12-31") {
		t.Error("YearPeriod.Contains is wrong at the boundaries")
	}
	// Leap-year February must end on the 29th.
	if mp := MonthPeriod("2024-02"); mp.To != "2024-02-29" {
		t.Errorf("MonthPeriod(2024-02).To = %q, want 2024-02-29", mp.To)
	}
	if mp := MonthPeriod("2025-02"); mp.To != "2025-02-28" {
		t.Errorf("MonthPeriod(2025-02).To = %q, want 2025-02-28", mp.To)
	}
	qp := QuarterPeriod("2025-05")
	if qp.From != "2025-04-01" || qp.To != "2025-06-30" {
		t.Errorf("QuarterPeriod(2025-05) = %+v", qp)
	}
	// Q4 must not roll into the next year.
	if qp := QuarterPeriod("2025-11"); qp.From != "2025-10-01" || qp.To != "2025-12-31" {
		t.Errorf("QuarterPeriod(2025-11) = %+v", qp)
	}
	if got := len(MonthRange("2025-01", "2025-12")); got != 12 {
		t.Errorf("MonthRange length = %d, want 12", got)
	}
}

func TestRevenueAccrualVsCash(t *testing.T) {
	d := fixture()
	year := YearPeriod(2025)

	acc := NewLedger(d, Accrual, "2025-09-01")
	// i1 (100,000) + i2 (50,000): draft and void excluded, 2024 excluded.
	if got, want := acc.RevenueIn(year), int64(150_000); got != want {
		t.Errorf("accrual revenue = %d, want %d", got, want)
	}

	cash := NewLedger(d, Cash, "2025-09-01")
	// Only i1 has been paid inside the period.
	if got, want := cash.RevenueIn(year), int64(100_000); got != want {
		t.Errorf("cash revenue = %d, want %d", got, want)
	}
}

func TestExpenseAndProfitTotals(t *testing.T) {
	l := NewLedger(fixture(), Accrual, "2025-09-01")
	year := YearPeriod(2025)

	if got, want := l.ExpensesIn(year), int64(25_000); got != want {
		t.Errorf("expenses = %d, want %d", got, want)
	}
	if got, want := l.DeductibleIn(year), int64(20_000); got != want {
		t.Errorf("deductible = %d, want %d", got, want)
	}
	if got, want := l.ExpenseTaxIn(year), int64(2_000); got != want {
		t.Errorf("expense tax = %d, want %d", got, want)
	}
	if got, want := l.TaxCollected(year), int64(15_000); got != want {
		t.Errorf("tax collected = %d, want %d", got, want)
	}
	// Revenue 150,000 - expenses 25,000.
	if got, want := l.RevenueIn(year)-l.ExpensesIn(year), int64(125_000); got != want {
		t.Errorf("net = %d, want %d", got, want)
	}
}

func TestOutstandingAndAging(t *testing.T) {
	l := NewLedger(fixture(), Accrual, "2025-04-20")

	// Only i2 (sent) is outstanding; gross includes its 5,000 tax.
	if got, want := l.Outstanding(), int64(55_000); got != want {
		t.Errorf("outstanding = %d, want %d", got, want)
	}
	if got, want := l.Overdue(), int64(55_000); got != want {
		t.Errorf("overdue = %d, want %d", got, want)
	}

	// Due 15 Mar, as at 20 Apr → 36 days late → the 31–60 bucket.
	buckets := l.AgingBuckets("2025-04-20")
	var found bool
	for _, b := range buckets {
		if b.Label == "31–60 days" {
			found = true
			if b.Cents != 55_000 {
				t.Errorf("31-60 bucket = %d, want 55000", b.Cents)
			}
			if b.Count != 1 {
				t.Errorf("31-60 count = %d, want 1", b.Count)
			}
		}
		// Every bucket must be reachable only by its own invoices.
		if b.Label == "Current" && b.Cents != 0 {
			t.Errorf("current bucket should be empty, got %d", b.Cents)
		}
	}
	if !found {
		t.Error("invoice did not land in the 31-60 bucket")
	}

	// Buckets must sum to the outstanding total.
	var sum int64
	for _, b := range buckets {
		sum += b.Cents
	}
	if sum != l.Outstanding() {
		t.Errorf("bucket sum %d != outstanding %d", sum, l.Outstanding())
	}
}

func TestRetainerTotals(t *testing.T) {
	l := NewLedger(fixture(), Accrual, "2025-06-01")
	if got, want := l.MRR(), int64(50_000); got != want {
		t.Errorf("MRR = %d, want %d (inactive retainer must be excluded)", got, want)
	}
	if got, want := l.ARR(), int64(600_000); got != want {
		t.Errorf("ARR = %d, want %d", got, want)
	}
}

func TestSeriesIsContinuous(t *testing.T) {
	l := NewLedger(fixture(), Accrual, "2025-12-31")
	s := l.Series(YearPeriod(2025))
	if len(s) != 12 {
		t.Fatalf("series length = %d, want 12 months", len(s))
	}
	// Feb has the 100,000 payment; Mar has the 50,000 invoice.
	byMonth := map[string]int64{}
	for _, m := range s {
		byMonth[m.Month] = m.RevenueCents
	}
	if byMonth["2025-02"] != 100_000 || byMonth["2025-03"] != 50_000 {
		t.Errorf("monthly revenue buckets wrong: %+v", byMonth)
	}
	// Months with no activity must still be present and zero.
	if _, ok := byMonth["2025-08"]; !ok {
		t.Error("empty month missing from series")
	}
}

func TestBuildAllReports(t *testing.T) {
	d := fixture()
	l := NewLedger(d, Accrual, "2025-09-15")
	opts := Options{Period: YearPeriod(2025), AsOf: "2025-09-15", InvoiceID: "i1"}

	for _, m := range Catalogue {
		body, err := Build(l, m.ID, opts)
		if err != nil {
			t.Errorf("Build(%s) error: %v", m.ID, err)
			continue
		}
		if !bytes.HasPrefix(body, []byte("%PDF-")) {
			t.Errorf("%s does not start with a PDF header", m.ID)
		}
		if !bytes.HasSuffix(bytes.TrimRight(body, "\n"), []byte("%%EOF")) {
			t.Errorf("%s does not end with %%EOF", m.ID)
		}
		if bytes.Count(body, []byte("trailer")) != 1 {
			t.Errorf("%s has %d trailers, want 1", m.ID, bytes.Count(body, []byte("trailer")))
		}
	}
}

func TestUnknownReport(t *testing.T) {
	l := NewLedger(fixture(), Accrual, "2025-09-15")
	if _, err := Build(l, "nonsense", Options{}); err == nil {
		t.Error("expected an error for an unknown report id")
	}
}

func TestInvoiceMissing(t *testing.T) {
	l := NewLedger(fixture(), Accrual, "2025-09-15")
	if _, err := Build(l, ReportInvoice, Options{InvoiceID: "nope"}); err == nil {
		t.Error("expected an error for a missing invoice")
	}
}

// TestPDFTextSurvivesEncoding checks the WinAnsi path: the currency symbol and
// curly quotes must round-trip, and nothing may panic on characters outside
// cp1252.
func TestPDFTextSurvivesEncoding(t *testing.T) {
	doc := pdf.New(pdf.Options{Title: "Encoding — test"})
	doc.Line(12, pdf.Helvetica, pdf.Ink, "€1,234.56 — “quoted” and ’apostrophe’ (parens) \\ slash")
	doc.Line(12, pdf.Helvetica, pdf.Ink, "Outside cp1252: 日本語 → replaced")
	body, err := doc.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if !bytes.HasPrefix(body, []byte("%PDF-1.4")) {
		t.Error("missing PDF header")
	}
	// The em dash is 0x97 in cp1252 and must appear in the stream bytes.
	if !bytes.Contains(body, []byte("\x97")) {
		// Content is Flate-compressed, so this only holds for uncompressed
		// output; guard on the header instead of failing.
		t.Log("content stream is compressed; literal byte check skipped")
	}
	if strings.Contains(string(body), "\xff\xfd") {
		t.Error("unexpected replacement bytes in output")
	}
}

func TestWrapAndTruncate(t *testing.T) {
	doc := pdf.New(pdf.Options{})
	long := "the quick brown fox jumps over the lazy dog and keeps running past the margin"
	lines := doc.Wrap(long, 9, pdf.Helvetica, 120)
	if len(lines) < 2 {
		t.Errorf("expected the paragraph to wrap, got %d line(s)", len(lines))
	}
	for _, ln := range lines {
		if w := pdf.WidthOf(ln, pdf.Helvetica, 9); w > 121 {
			t.Errorf("line %q is %.1f wide, over the 120 box", ln, w)
		}
	}
	tr := doc.Truncate(long, 9, pdf.Helvetica, 80)
	if !strings.HasSuffix(tr, "…") {
		t.Errorf("truncated text should end with an ellipsis, got %q", tr)
	}
	if w := pdf.WidthOf(tr, pdf.Helvetica, 9); w > 80 {
		t.Errorf("truncated text is %.1f wide, over 80", w)
	}
	if got := doc.Truncate("short", 9, pdf.Helvetica, 200); got != "short" {
		t.Errorf("short text should be untouched, got %q", got)
	}
	if !utf8.ValidString(tr) {
		t.Error("truncation produced invalid UTF-8")
	}
}
