package reports

import (
	"os"
	"strings"
	"testing"

	"countnumbas/internal/store"
)

func ppFixture() store.Data {
	s := store.NewSettings()
	s.BusinessName = "Kiln & Co"
	s.Currency = "£"
	s.TaxRatePct = 20
	d := store.Data{Version: 1, Settings: s, Counters: store.Counters{Invoice: 4}}
	d.Clients = []store.Client{
		{ID: "c1", Name: "A", Company: "Osei Ceramics"},
		{ID: "c2", Name: "B", Company: "Northgate Coffee"},
	}
	d.Projects = []store.Project{
		{ID: "p1", ClientID: "c1", Name: "Good job", PriceCents: 1_000_000, Status: store.StatusCompleted},
		{ID: "p2", ClientID: "c2", Name: "Bad job", PriceCents: 500_000, Status: store.StatusCompleted},
		{ID: "p3", ClientID: "c1", Name: "Unbilled", PriceCents: 800_000, Status: store.StatusActive},
	}
	d.Invoices = []store.Invoice{
		{ID: "i1", Number: "INV-0001", ClientID: "c1", ProjectID: "p1", Kind: store.KindFinal,
			AmountCents: 1_000_000, Status: store.InvPaid, IssuedOn: "2025-03-01", DueOn: "2025-03-15", PaidOn: "2025-03-10"},
		{ID: "i2", Number: "INV-0002", ClientID: "c2", ProjectID: "p2", Kind: store.KindFinal,
			AmountCents: 500_000, Status: store.InvPaid, IssuedOn: "2025-04-01", DueOn: "2025-04-15", PaidOn: "2025-04-10"},
	}
	d.Expenses = []store.Expense{
		{ID: "e1", Date: "2025-03-05", Category: "Contractors", AmountCents: 200_000, ProjectID: "p1", Deductible: true},
		{ID: "e2", Date: "2025-04-05", Category: "Contractors", AmountCents: 750_000, ProjectID: "p2", Deductible: true}, // loss
		{ID: "e3", Date: "2025-04-06", Category: "Software & Subscriptions", AmountCents: 50_000, Deductible: true},      // overhead
	}
	return d
}

func TestProjectProfitability(t *testing.T) {
	l := NewLedger(ppFixture(), Accrual, "2025-09-15")
	rows := l.ProjectProfits(Period{})
	byName := map[string]ProjectProfit{}
	for _, r := range rows {
		byName[r.Name] = r
	}
	if got := byName["Good job"]; got.RevenueCents != 1_000_000 || got.CostCents != 200_000 || got.ProfitCents != 800_000 {
		t.Errorf("Good job = %+v", got)
	}
	if m := byName["Good job"].MarginPct; m < 79.9 || m > 80.1 {
		t.Errorf("Good job margin = %.2f, want 80", m)
	}
	if got := byName["Bad job"]; got.ProfitCents != -250_000 {
		t.Errorf("Bad job profit = %d, want -250000", got.ProfitCents)
	}
	if m := byName["Bad job"].MarginPct; m > -49.9 || m < -50.1 {
		t.Errorf("Bad job margin = %.2f, want -50", m)
	}
	// Unbilled project: zero revenue, so margin must be 0 (rendered as "—").
	if got := byName["Unbilled"]; got.RevenueCents != 0 || got.MarginPct != 0 {
		t.Errorf("Unbilled = %+v", got)
	}
	// Sorted most profitable first.
	if rows[0].Name != "Good job" {
		t.Errorf("expected Good job first, got %q", rows[0].Name)
	}
	// Overhead is not absorbed by any project.
	if o := l.UnattributedCostIn(Period{}); o != 50_000 {
		t.Errorf("unattributed = %d, want 50000", o)
	}
}

func TestProjectProfitabilityPDF(t *testing.T) {
	l := NewLedger(ppFixture(), Accrual, "2025-09-15")
	for _, style := range []string{"classic", "kami"} {
		b, err := Build(l, ReportProjectProfit, Options{Period: Period{}, Style: style})
		if err != nil {
			t.Fatalf("%s: %v", style, err)
		}
		if len(b) < 500 {
			t.Errorf("%s produced a suspiciously small PDF", style)
		}
		os.WriteFile("/tmp/pp-"+style+".pdf", b, 0644)
	}
	body, _ := Build(l, ReportProjectProfit, Options{Period: Period{}, Style: "kami"})
	s := string(inflate(t, body))
	for _, want := range []string{"Good job", "Bad job", "Contribution"} {
		if !strings.Contains(s, want) {
			t.Errorf("PDF missing %q", want)
		}
	}
}
