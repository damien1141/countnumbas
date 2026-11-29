package reports

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"countnumbas/internal/store"
)

func insightsFixture() store.Data {
	s := store.NewSettings()
	s.BusinessName = "Kiln & Co"
	s.Currency = "£"
	s.HourlyRateCents = 7_500
	d := store.Data{Version: 1, Settings: s, Counters: store.Counters{Invoice: 4}}

	d.Clients = []store.Client{
		{ID: "c1", Name: "A", Company: "Big Client"},
		{ID: "c2", Name: "B", Company: "Small Client"},
	}
	d.Projects = []store.Project{
		{ID: "p1", ClientID: "c2", Name: "Bad rate job", PriceCents: 400_000, Status: store.StatusCompleted},
	}
	d.Invoices = []store.Invoice{
		// Big client is 80% of revenue (800k of 1m).
		{ID: "i1", Number: "INV-0001", ClientID: "c1", Kind: store.KindOther,
			AmountCents: 800_000, Status: store.InvPaid, IssuedOn: "2025-03-01", DueOn: "2025-03-15"},
		{ID: "i2", Number: "INV-0002", ClientID: "c2", ProjectID: "p1", Kind: store.KindOther,
			AmountCents: 200_000, Status: store.InvPaid, IssuedOn: "2025-04-01", DueOn: "2025-04-15"},
	}
	d.Time = []store.TimeEntry{
		// 200000 cents / 80h = 2500 cents/h = £25, under the £75 target.
		{ID: "t1", ProjectID: "p1", Date: "2025-04-05", Minutes: 80 * 60, Billable: true},
	}
	d.Retainers = []store.Retainer{
		// Running for 30 months as at 2025-09-15 -> worth a look.
		{ID: "r1", ClientID: "c1", Name: "Care plan", AmountCents: 100_000,
			Active: true, StartDate: "2023-03-01"},
		// Running only 6 months -> not stale.
		{ID: "r2", ClientID: "c2", Name: "Fresh", AmountCents: 50_000,
			Active: true, StartDate: "2025-03-01"},
		// Paused -> must not appear.
		{ID: "r3", ClientID: "c1", Name: "Ended", AmountCents: 50_000,
			Active: false, StartDate: "2020-01-01", EndedOn: "2024-01-01"},
	}

	// Recurring costs that rise over time, so price erosion is provable:
	// £500/month in early 2023 (when r1's price was set) up to £700/month now.
	for _, m := range []struct{ y, mo int }{{2023, 3}, {2023, 4}, {2023, 5}} {
		d.Expenses = append(d.Expenses, store.Expense{
			ID: "cost-old", Date: fmt.Sprintf("%04d-%02d-05", m.y, m.mo),
			Category: "Software & Subscriptions", AmountCents: 50_000,
			Recurring: true, Deductible: true,
		})
	}
	for _, mo := range []int{6, 7, 8} {
		d.Expenses = append(d.Expenses, store.Expense{
			ID: fmt.Sprintf("cost-new-%d", mo), Date: fmt.Sprintf("2025-%02d-05", mo),
			Category: "Software & Subscriptions", AmountCents: 70_000,
			Recurring: true, Deductible: true,
		})
	}
	return d
}

func TestInsightsConcentration(t *testing.T) {
	l := NewLedger(insightsFixture(), Accrual, "2025-09-15")
	ins := l.Insights(YearPeriod(2025))

	if ins.Concentration == nil {
		t.Fatal("expected a concentration insight")
	}
	c := ins.Concentration
	if c.ClientID != "c1" || c.Name != "Big Client" {
		t.Errorf("top client = %s / %s", c.ClientID, c.Name)
	}
	if c.SharePct < 79.9 || c.SharePct > 80.1 {
		t.Errorf("share = %.2f, want 80", c.SharePct)
	}
	if c.Cents != 800_000 || c.TotalCents != 1_000_000 {
		t.Errorf("amounts = %d / %d", c.Cents, c.TotalCents)
	}
	if c.ClientCount != 2 {
		t.Errorf("client count = %d, want 2", c.ClientCount)
	}
}

func TestInsightsStaleRetainers(t *testing.T) {
	l := NewLedger(insightsFixture(), Accrual, "2025-09-15")
	ins := l.Insights(YearPeriod(2025))

	if len(ins.StaleRetainers) != 1 {
		t.Fatalf("stale retainers = %d, want 1", len(ins.StaleRetainers))
	}
	r := ins.StaleRetainers[0]
	if r.RetainerID != "r1" {
		t.Errorf("stale retainer = %s, want r1", r.RetainerID)
	}
	// 2023-03 to 2025-09 is exactly 30 months.
	if r.MonthsUnchanged != 30 {
		t.Errorf("months = %d, want 30", r.MonthsUnchanged)
	}
	// The wording must not claim the price is wrong.
	if strings.Contains(strings.ToLower(r.Note), "underpriced") ||
		strings.Contains(strings.ToLower(r.Note), "too cheap") {
		t.Errorf("retainer note makes an unsupported price claim: %q", r.Note)
	}
}

func TestInsightsMarginDrain(t *testing.T) {
	l := NewLedger(insightsFixture(), Accrual, "2025-09-15")
	ins := l.Insights(YearPeriod(2025))

	if len(ins.MarginDrain) != 1 {
		t.Fatalf("margin drain = %d, want 1", len(ins.MarginDrain))
	}
	m := ins.MarginDrain[0]
	if m.ProjectID != "p1" || m.EffectiveRate != 2_500 || m.TargetRate != 7_500 {
		t.Errorf("margin insight = %+v", m)
	}
	// 5000/hour shortfall * 80 hours = 400000 cents.
	if m.Shortfall != 400_000 {
		t.Errorf("shortfall = %d, want 400000", m.Shortfall)
	}
}

func TestInsightsNoConcentrationWithOneClient(t *testing.T) {
	d := insightsFixture()
	d.Invoices = d.Invoices[:1] // only one client earns anything
	l := NewLedger(d, Accrual, "2025-09-15")
	ins := l.Insights(YearPeriod(2025))
	// 100% from one client, but with only one client there is no comparison —
	// a single-client studio knows its own situation.
	if ins.Concentration != nil {
		t.Error("concentration should not fire with only one earning client")
	}
}

func TestInsightsBelowThreshold(t *testing.T) {
	d := insightsFixture()
	// Three roughly equal clients: no single one dominates, which is the case
	// this threshold is meant to leave alone.
	d.Clients = append(d.Clients, store.Client{ID: "c3", Name: "C", Company: "Third Client"})
	d.Invoices[0].AmountCents = 400_000
	d.Invoices[0].TaxCents = 0
	d.Invoices[1].AmountCents = 350_000
	d.Invoices[1].TaxCents = 0
	d.Invoices = append(d.Invoices, store.Invoice{
		ID: "i4", Number: "INV-0004", ClientID: "c3", Kind: store.KindOther,
		AmountCents: 350_000, Status: store.InvPaid, IssuedOn: "2025-05-01", DueOn: "2025-05-15",
	})
	l := NewLedger(d, Accrual, "2025-09-15")
	ins := l.Insights(YearPeriod(2025))
	if ins.Concentration != nil {
		t.Errorf("expected no concentration below 50%%, got %.1f%%", ins.Concentration.SharePct)
	}
}

func TestInsightsEmptyLedger(t *testing.T) {
	d := store.Data{Version: 1, Settings: store.NewSettings()}
	l := NewLedger(d, Accrual, "2025-09-15")
	ins := l.Insights(YearPeriod(2025))
	if ins.Concentration != nil || len(ins.StaleRetainers) != 0 || len(ins.MarginDrain) != 0 {
		t.Errorf("empty ledger produced insights: %+v", ins)
	}
	if _, err := Build(l, ReportInsights, Options{Period: YearPeriod(2025), Style: "kami"}); err != nil {
		t.Fatalf("build: %v", err)
	}
}

func TestInsightsStatementIsQuestionsNotOrders(t *testing.T) {
	l := NewLedger(insightsFixture(), Accrual, "2025-09-15")
	for _, style := range []string{"classic", "kami"} {
		b, err := Build(l, ReportInsights, Options{Period: YearPeriod(2025), Style: style})
		if err != nil {
			t.Fatalf("%s: %v", style, err)
		}
		os.WriteFile("/tmp/ins-"+style+".pdf", b, 0644)
		s := strings.ToLower(string(inflate(t, b)))
		for _, want := range []string{"comfortable with", "worth a conversation", "scope it differently", "restoring it"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s missing question %q", style, want)
			}
		}
	}
}
