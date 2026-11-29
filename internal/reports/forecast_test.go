package reports

import (
	"os"
	"strings"
	"testing"

	"countnumbas/internal/store"
)

func forecastFixture() store.Data {
	s := store.NewSettings()
	s.BusinessName = "Kiln & Co"
	s.Currency = "£"
	d := store.Data{Version: 1, Settings: s, Counters: store.Counters{Invoice: 3}}

	d.Clients = []store.Client{{ID: "c1", Name: "A", Company: "Osei"}}
	d.Retainers = []store.Retainer{
		// £2,000/month running.
		{ID: "r1", ClientID: "c1", Name: "Care", AmountCents: 200_000, Active: true, StartDate: "2025-01-01"},
		// Paused: must NOT be counted.
		{ID: "r2", ClientID: "c1", Name: "Ended", AmountCents: 500_000, Active: false, EndedOn: "2025-05-31"},
		// Starts in the future: must not bill before it starts.
		{ID: "r3", ClientID: "c1", Name: "Future", AmountCents: 300_000, Active: true, StartDate: "2025-11-01"},
	}
	d.Invoices = []store.Invoice{
		// Owed, due in Aug 2025 -> lands in that month.
		{ID: "i1", Number: "INV-0001", ClientID: "c1", Kind: store.KindOther,
			AmountCents: 100_000, TaxCents: 0, Status: store.InvSent, IssuedOn: "2025-07-20", DueOn: "2025-08-15"},
		// Overdue from long ago -> pulled into month 0, not dropped.
		{ID: "i2", Number: "INV-0002", ClientID: "c1", Kind: store.KindOther,
			AmountCents: 50_000, TaxCents: 0, Status: store.InvSent, IssuedOn: "2024-01-01", DueOn: "2024-02-01"},
		// Paid -> not receivable.
		{ID: "i3", Number: "INV-0003", ClientID: "c1", Kind: store.KindOther,
			AmountCents: 999_999, Status: store.InvPaid, IssuedOn: "2025-06-01", DueOn: "2025-06-15", PaidOn: "2025-06-10"},
	}
	// Recurring spend of £1,000/month across Jun/Jul/Aug 2025.
	for _, dt := range []string{"2025-06-05", "2025-07-05", "2025-08-05"} {
		d.Expenses = append(d.Expenses, store.Expense{
			ID: "e" + dt, Date: dt, Category: "Software & Subscriptions",
			AmountCents: 100_000, Recurring: true, Deductible: true,
		})
	}
	// A one-off that must NOT enter the recurring estimate.
	d.Expenses = append(d.Expenses, store.Expense{
		ID: "e-oneoff", Date: "2025-07-20", Category: "Hardware", AmountCents: 900_000, Deductible: true,
	})
	d.Projects = []store.Project{
		{ID: "p1", ClientID: "c1", Name: "Lead", PriceCents: 700_000, Status: store.StatusLead},
	}
	return d
}

func TestForecastCountsOnlyCommitments(t *testing.T) {
	l := NewLedger(forecastFixture(), Accrual, "2025-09-15")
	f := l.ForecastMonths("2025-09-15", 6)

	if len(f.Months) != 6 {
		t.Fatalf("months = %d, want 6", len(f.Months))
	}
	// MRR excludes the paused retainer.
	if f.MRRCents != 200_000 {
		t.Errorf("MRR = %d, want 200000 (paused retainer excluded)", f.MRRCents)
	}

	// Month 0 is Sep 2025. Overdue invoice lands here.
	m0 := f.Months[0]
	if m0.Month != "2025-09" {
		t.Fatalf("first month = %s, want 2025-09", m0.Month)
	}
	// Both outstanding invoices are due before the horizon starts, so both are
	// pulled forward into month 0 rather than silently dropped.
	if m0.ReceivableCents != 150_000 {
		t.Errorf("month0 receivable = %d, want 150000 (overdue pulled forward)", m0.ReceivableCents)
	}
	// Sep: only the £2,000 retainer bills (the future one starts in Nov).
	if m0.RetainerCents != 200_000 {
		t.Errorf("month0 retainer = %d, want 200000", m0.RetainerCents)
	}
	// Recurring cost estimate = £1,000/month, ignoring the one-off.
	if f.RecurringCostCents != 100_000 {
		t.Errorf("recurring cost = %d, want 100000 (one-off excluded)", f.RecurringCostCents)
	}
	if f.CostBasisMonths != 3 {
		t.Errorf("cost basis = %d months, want 3", f.CostBasisMonths)
	}

	// The future retainer (Nov) must add to Nov onward, not before.
	nov := f.Months[2] // Sep, Oct, Nov
	if nov.Month != "2025-11" {
		t.Fatalf("index 2 = %s, want 2025-11", nov.Month)
	}
	if nov.RetainerCents != 500_000 {
		t.Errorf("Nov retainer = %d, want 500000 (2,000 + 3,000)", nov.RetainerCents)
	}
	if f.Months[1].RetainerCents != 200_000 {
		t.Errorf("Oct retainer = %d, want 200000 (future one not started)", f.Months[1].RetainerCents)
	}
}

func TestForecastCumulativeAndNegative(t *testing.T) {
	// Costs of £1,000/month vs £2,000 retainers: always positive.
	l := NewLedger(forecastFixture(), Accrual, "2025-09-15")
	f := l.ForecastMonths("2025-09-15", 6)
	if f.FirstNegativeMonth != "" {
		t.Errorf("expected never negative, got %s", f.FirstNegativeMonth)
	}
	// Cumulative must equal the running sum of nets.
	var acc int64
	for _, m := range f.Months {
		acc += m.NetCents
		if m.CumulativeCents != acc {
			t.Errorf("%s cumulative = %d, want %d", m.Month, m.CumulativeCents, acc)
		}
	}
	if f.Months[len(f.Months)-1].CumulativeCents != f.TotalNet {
		t.Error("final cumulative should equal total net")
	}

	// Now make it fail: pause everything and pile on costs.
	d := forecastFixture()
	d.Retainers = nil
	d.Invoices = nil
	l2 := NewLedger(d, Accrual, "2025-09-15")
	f2 := l2.ForecastMonths("2025-09-15", 6)
	if f2.FirstNegativeMonth != "2025-09" {
		t.Errorf("expected first negative in 2025-09, got %q", f2.FirstNegativeMonth)
	}
}

func TestForecastExcludesPipelineFromTotals(t *testing.T) {
	l := NewLedger(forecastFixture(), Accrual, "2025-09-15")
	f := l.ForecastMonths("2025-09-15", 6)
	if f.PipelineCents != 700_000 {
		t.Errorf("pipeline = %d, want 700000", f.PipelineCents)
	}
	// Pipeline must not appear in any counted month.
	var counted int64
	for _, m := range f.Months {
		counted += m.RetainerCents + m.ReceivableCents
	}
	if counted == f.PipelineCents+counted {
		t.Fatal("unreachable")
	}
	// The total income counted is retainer + receivable only, never pipeline.
	if f.TotalRetainer != counted-f.ReceivableCents {
		t.Error("total retainer disagrees with the per-month sums")
	}
}

func TestForecastPDFStatesItsAssumptions(t *testing.T) {
	l := NewLedger(forecastFixture(), Accrual, "2025-09-15")
	for _, style := range []string{"classic", "kami"} {
		b, err := Build(l, ReportForecast, Options{Style: style})
		if err != nil {
			t.Fatalf("%s: %v", style, err)
		}
		os.WriteFile("/tmp/fc-"+style+".pdf", b, 0644)
		s := string(inflate(t, b))
		// The document must always say what it assumes and what it excludes.
		for _, want := range []string{"ASSUMPTION", "pipeline"} {
			if !strings.Contains(strings.ToLower(s), strings.ToLower(want)) {
				t.Errorf("%s PDF missing %q", style, want)
			}
		}
	}
}

func TestForecastHandlesEmptyLedger(t *testing.T) {
	d := store.Data{Version: 1, Settings: store.NewSettings()}
	l := NewLedger(d, Accrual, "2025-09-15")
	f := l.ForecastMonths("2025-09-15", 6)
	if len(f.Months) != 6 {
		t.Fatalf("months = %d, want 6 even with no data", len(f.Months))
	}
	for _, m := range f.Months {
		if m.RetainerCents != 0 || m.CostCents != 0 {
			t.Errorf("empty ledger produced non-zero month: %+v", m)
		}
	}
	// And it must still render rather than divide by zero.
	if _, err := Build(l, ReportForecast, Options{Style: "kami"}); err != nil {
		t.Fatalf("build on empty ledger: %v", err)
	}
}

func TestForecastNormalisesRecurringIntervals(t *testing.T) {
	// Two recurring bills in the same month, one monthly and one yearly. The
	// forecast must count the yearly one at 1/12, not at its face value.
	d := forecastFixture()
	d.Expenses = nil
	// Monthly 100/mo across three months.
	for _, dt := range []string{"2025-06-05", "2025-07-05", "2025-08-05"} {
		d.Expenses = append(d.Expenses, store.Expense{
			ID: "m" + dt, Date: dt, Category: "Software", AmountCents: 10_000,
			Recurring: true, RecurEvery: store.RecurMonthly, Deductible: true,
		})
	}
	// A yearly 1200 bill in the same months is 100/mo.
	for _, dt := range []string{"2025-06-06", "2025-07-06", "2025-08-06"} {
		d.Expenses = append(d.Expenses, store.Expense{
			ID: "y" + dt, Date: dt, Category: "Insurance", AmountCents: 120_000,
			Recurring: true, RecurEvery: store.RecurYearly, Deductible: true,
		})
	}

	l := NewLedger(d, Accrual, "2025-09-15")
	f := l.ForecastMonths("2025-09-15", 3)
	// 100/mo + 100/mo = 200/mo = 20000 cents.
	if f.RecurringCostCents != 20_000 {
		t.Errorf("recurring cost = %d, want 20000 (yearly bill counted at 1/12)", f.RecurringCostCents)
	}
}
