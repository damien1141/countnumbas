package reports

import (
	"testing"

	"countnumbas/internal/store"
)

// staleBase builds a ledger with one retainer priced long ago and configurable
// recurring costs, so erosion can be toggled precisely.
func staleBase(startDate string, oldCost, newCost int64) store.Data {
	s := store.NewSettings()
	s.Currency = "£"
	d := store.Data{Version: 1, Settings: s}
	d.Clients = []store.Client{{ID: "c1", Name: "A", Company: "Acme"}}
	d.Retainers = []store.Retainer{{
		ID: "r1", ClientID: "c1", Name: "Care plan",
		AmountCents: 100_000, Active: true, StartDate: startDate,
	}}
	if oldCost > 0 {
		for _, mo := range []string{"03", "04", "05"} {
			d.Expenses = append(d.Expenses, store.Expense{
				ID: "old" + mo, Date: "2023-" + mo + "-01",
				Category: "Software & Subscriptions", AmountCents: oldCost,
				Recurring: true, Deductible: true,
			})
		}
	}
	if newCost > 0 {
		for _, mo := range []string{"06", "07", "08"} {
			d.Expenses = append(d.Expenses, store.Expense{
				ID: "new" + mo, Date: "2025-" + mo + "-01",
				Category: "Software & Subscriptions", AmountCents: newCost,
				Recurring: true, Deductible: true,
			})
		}
	}
	return d
}

func TestStalenessRequiresCostMovement(t *testing.T) {
	// Long-running retainer but flat costs: age alone must NOT flag it.
	l := NewLedger(staleBase("2023-03-01", 50_000, 50_000), Accrual, "2025-09-15")
	if n := len(l.Insights(YearPeriod(2025)).StaleRetainers); n != 0 {
		t.Errorf("flat costs flagged %d retainers; age alone is not erosion", n)
	}
}

func TestStalenessRequiresAge(t *testing.T) {
	// Costs rose, but the price was set recently — nothing has eroded yet.
	l := NewLedger(staleBase("2025-08-01", 50_000, 70_000), Accrual, "2025-09-15")
	if n := len(l.Insights(YearPeriod(2025)).StaleRetainers); n != 0 {
		t.Errorf("a one-month-old price was flagged as stale (%d)", n)
	}
}

func TestStalenessNeedsCostData(t *testing.T) {
	// No recurring expenses at all: erosion cannot be proven, so stay silent.
	l := NewLedger(staleBase("2020-01-01", 0, 0), Accrual, "2025-09-15")
	if n := len(l.Insights(YearPeriod(2025)).StaleRetainers); n != 0 {
		t.Errorf("flagged staleness without cost evidence (%d)", n)
	}
}

func TestStalenessComputesErosion(t *testing.T) {
	// Old £500, now £700 = +40%. On a £1,000 retainer that is £400 eroded.
	l := NewLedger(staleBase("2023-03-01", 50_000, 70_000), Accrual, "2025-09-15")
	ins := l.Insights(YearPeriod(2025))
	if len(ins.StaleRetainers) != 1 {
		t.Fatalf("stale retainers = %d, want 1", len(ins.StaleRetainers))
	}
	r := ins.StaleRetainers[0]
	if r.CostChangePct < 39.9 || r.CostChangePct > 40.1 {
		t.Errorf("cost change = %.1f%%, want 40", r.CostChangePct)
	}
	if r.ErosionCents != 40_000 {
		t.Errorf("erosion = %d, want 40000", r.ErosionCents)
	}
	if r.SuggestedCents != 140_000 {
		t.Errorf("suggested = %d, want 140000", r.SuggestedCents)
	}
	if r.Proven {
		t.Error("no price history exists, so Proven should be false")
	}
}

func TestStalenessUsesProvenChangeDate(t *testing.T) {
	d := staleBase("2020-01-01", 50_000, 70_000)
	// A recorded raise in 2025 resets the clock: the price is not ancient.
	d.Retainers[0].PriceHistory = []store.PricePoint{
		{Date: "2020-01-01", AmountCents: 80_000, Note: "initial"},
		{Date: "2025-07-01", AmountCents: 100_000, Note: "price review"},
	}
	l := NewLedger(d, Accrual, "2025-09-15")
	if n := len(l.Insights(YearPeriod(2025)).StaleRetainers); n != 0 {
		t.Errorf("a recently repriced retainer was flagged stale (%d)", n)
	}

	// Move the horizon forward two years, with costs rising again *after* the
	// 2025 repricing. Without that, the price and its cost base moved together
	// and nothing further has eroded — which is the honest answer, not a bug.
	for _, mo := range []string{"06", "07", "08"} {
		d.Expenses = append(d.Expenses, store.Expense{
			ID: "late" + mo, Date: "2027-" + mo + "-01",
			Category: "Software & Subscriptions", AmountCents: 100_000,
			Recurring: true, Deductible: true,
		})
	}
	l2 := NewLedger(d, Accrual, "2027-09-15")
	ins := l2.Insights(YearPeriod(2027))
	if len(ins.StaleRetainers) != 1 {
		t.Fatalf("expected staleness by 2027, got %d", len(ins.StaleRetainers))
	}
	if !ins.StaleRetainers[0].Proven {
		t.Error("price history exists, so Proven should be true")
	}
	if ins.StaleRetainers[0].Since != "2025-07-01" {
		t.Errorf("since = %q, want the recorded change date", ins.StaleRetainers[0].Since)
	}
}

func TestStalenessSortedByErosion(t *testing.T) {
	d := staleBase("2023-03-01", 50_000, 70_000)
	d.Clients = append(d.Clients, store.Client{ID: "c2", Name: "B", Company: "Beta"})
	d.Retainers = append(d.Retainers, store.Retainer{
		ID: "r2", ClientID: "c2", Name: "Big care plan",
		AmountCents: 500_000, Active: true, StartDate: "2023-03-01",
	})
	l := NewLedger(d, Accrual, "2025-09-15")
	ins := l.Insights(YearPeriod(2025))
	if len(ins.StaleRetainers) != 2 {
		t.Fatalf("got %d retainers, want 2", len(ins.StaleRetainers))
	}
	// The £5,000 retainer loses far more per month, so it leads.
	if ins.StaleRetainers[0].RetainerID != "r2" {
		t.Errorf("first = %s, want the most eroded (r2)", ins.StaleRetainers[0].RetainerID)
	}
}

func TestStalenessIgnoresPausedRetainers(t *testing.T) {
	d := staleBase("2020-01-01", 50_000, 70_000)
	d.Retainers[0].Active = false
	d.Retainers[0].EndedOn = "2024-01-01"
	l := NewLedger(d, Accrual, "2025-09-15")
	if n := len(l.Insights(YearPeriod(2025)).StaleRetainers); n != 0 {
		t.Errorf("a paused retainer was flagged (%d)", n)
	}
}
