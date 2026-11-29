package reports

import (
	"os"
	"strings"
	"testing"

	"countnumbas/internal/store"
)

func timeFixture() store.Data {
	s := store.NewSettings()
	s.BusinessName = "Kiln & Co"
	s.Currency = "£"
	s.TaxRatePct = 20
	s.HourlyRateCents = 7_500 // £75/h target

	d := store.Data{Version: 1, Settings: s, Counters: store.Counters{Invoice: 3}}
	d.Clients = []store.Client{{ID: "c1", Name: "A", Company: "Osei Ceramics"}}
	d.Projects = []store.Project{
		{ID: "p_good", ClientID: "c1", Name: "Clean job", PriceCents: 800_000, Status: store.StatusCompleted},
		{ID: "p_bad", ClientID: "c1", Name: "Scope creep job", PriceCents: 400_000, Status: store.StatusCompleted},
	}
	d.Invoices = []store.Invoice{
		{ID: "i1", Number: "INV-0001", ClientID: "c1", ProjectID: "p_good", Kind: store.KindFinal,
			AmountCents: 800_000, Status: store.InvPaid, IssuedOn: "2025-03-01", DueOn: "2025-03-15", PaidOn: "2025-03-10"},
		{ID: "i2", Number: "INV-0002", ClientID: "c1", ProjectID: "p_bad", Kind: store.KindFinal,
			AmountCents: 400_000, Status: store.InvPaid, IssuedOn: "2025-04-01", DueOn: "2025-04-15", PaidOn: "2025-04-10"},
	}
	// Clean job: 40h -> £200/h. Scope creep job: 120h -> £33.33/h.
	d.Time = []store.TimeEntry{
		{ID: "t1", ProjectID: "p_good", Date: "2025-03-02", Minutes: 40 * 60, Billable: true},
		{ID: "t2", ProjectID: "p_bad", Date: "2025-04-02", Minutes: 120 * 60, Billable: true},
	}
	return d
}

func TestEffectiveRate(t *testing.T) {
	l := NewLedger(timeFixture(), Accrual, "2025-09-15")

	// 800000 cents / 40h = 20000 cents/h = £200/h
	if got := l.EffectiveRateCents("p_good"); got != 20_000 {
		t.Errorf("clean job rate = %d, want 20000", got)
	}
	// 400000 cents / 120h = 3333.33 -> 3333 cents/h
	if got := l.EffectiveRateCents("p_bad"); got != 3_333 {
		t.Errorf("scope creep rate = %d, want 3333", got)
	}
	// No time logged must yield 0, never a fabricated rate.
	if got := l.EffectiveRateCents("p_missing"); got != 0 {
		t.Errorf("missing project rate = %d, want 0", got)
	}

	// Rate resolution: project override beats the studio default.
	d := timeFixture()
	d.Projects[0].RateCents = 12_000
	l2 := NewLedger(d, Accrual, "2025-09-15")
	if got := l2.RateFor("p_good"); got != 12_000 {
		t.Errorf("override rate = %d, want 12000", got)
	}
	if got := l2.RateFor("p_bad"); got != 7_500 {
		t.Errorf("fallback rate = %d, want 7500", got)
	}
}

func TestFormatMinutes(t *testing.T) {
	cases := map[int]string{0: "—", 30: "30m", 60: "1h", 90: "1h 30m", 120: "2h", 1440: "24h"}
	for m, want := range cases {
		if got := FormatMinutes(m); got != want {
			t.Errorf("FormatMinutes(%d) = %q, want %q", m, got, want)
		}
	}
}

func TestProjectProfitabilityShowsRates(t *testing.T) {
	l := NewLedger(timeFixture(), Accrual, "2025-09-15")
	b, err := Build(l, ReportProjectProfit, Options{Period: Period{}, Style: "kami"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(inflate(t, b))
	os.WriteFile("/tmp/rate.pdf", b, 0644)

	// The columns only appear when time exists.
	for _, want := range []string{"Rate / h", "Hours", "40h", "120h"} {
		if !strings.Contains(s, want) {
			t.Errorf("report missing %q", want)
		}
	}
	// The under-target job must be called out in prose.
	if !strings.Contains(s, "under the") {
		t.Error("report did not flag the under-target job")
	}
}

func TestProfitabilityOmitsRateColumnWithoutTime(t *testing.T) {
	d := timeFixture()
	d.Time = nil
	l := NewLedger(d, Accrual, "2025-09-15")
	b, err := Build(l, ReportProjectProfit, Options{Period: Period{}, Style: "kami"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(inflate(t, b)), "Rate / h") {
		t.Error("rate column should be hidden when no time is logged")
	}
}
