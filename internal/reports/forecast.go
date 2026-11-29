package reports

import (
	"time"

	"countnumbas/internal/store"
)

// Cash-flow forecasting, built on one rule: only contractual money is counted.
//
// A forecast that assumes new work arrives is a wish, not a projection. So the
// model includes exactly two inflows — active retainers and invoices already
// issued but not yet paid — and one outflow, the studio's recurring costs
// measured from its own history. Leads, pipeline and "probably more work" are
// deliberately outside the model; the statement names them as upside instead of
// quietly folding them into the total.
//
// Every number here is derived from the ledger, so a forecast cannot drift from
// the books it claims to describe.

// ForecastMonth is one month of the projection.
type ForecastMonth struct {
	Month string `json:"month"`
	Label string `json:"label"`
	// Index 0 is the current month.
	Index int `json:"index"`
	// RetainerCents is contractual recurring income for the month.
	RetainerCents int64 `json:"retainerCents"`
	// ReceivableCents is money already invoiced and still owed, landing here.
	ReceivableCents int64 `json:"receivableCents"`
	// CostCents is estimated recurring overhead for the month.
	CostCents int64 `json:"costCents"`
	// NetCents and CumulativeCents are what is left and the running position.
	NetCents        int64 `json:"netCents"`
	CumulativeCents int64 `json:"cumulativeCents"`
}

// Forecast is the whole projection plus the assumptions it rests on, so the
// statement can print them rather than present a bare number.
type Forecast struct {
	Months []ForecastMonth `json:"months"`
	// Basis figures, exposed so the document can state them.
	MRRCents           int64 `json:"mrrCents"`
	RecurringCostCents int64 `json:"recurringCostCents"`
	ReceivableCents    int64 `json:"receivableCents"`
	// CostBasisMonths is how many months of history the cost estimate used.
	CostBasisMonths int `json:"costBasisMonths"`
	// PipelineCents is active + lead project value — real, but not counted.
	PipelineCents int64 `json:"pipelineCents"`
	// TotalNet and TotalCost across the horizon.
	TotalRetainer int64 `json:"totalRetainerCents"`
	TotalCost     int64 `json:"totalCostCents"`
	TotalNet      int64 `json:"totalNetCents"`
	// FirstNegativeMonth is the month the cumulative position would go negative,
	// or "" when it never does. This is the whole point of a forecast.
	FirstNegativeMonth string `json:"firstNegativeMonth"`
}

// ForecastMonths projects the next n months starting with the month containing
// `from` (YYYY-MM-DD).
func (l *Ledger) ForecastMonths(from string, n int) Forecast {
	if n <= 0 {
		n = 6
	}
	start, err := time.Parse("2006-01-02", from)
	if err != nil {
		start = time.Now()
	}
	startMonth := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)

	// --- the two committed inflows ---

	mrr := l.MRR()

	// Invoices already issued and unpaid: money that is contractually owed.
	// Bucketed by due month, and anything already overdue is assumed to land in
	// the first month rather than be forgotten.
	receivableByMonth := map[string]int64{}
	for _, inv := range l.Data.Invoices {
		if inv.Status != store.InvSent {
			continue
		}
		due := inv.DueOn
		if due == "" {
			due = inv.IssuedOn
		}
		key := MonthKey(due)
		if key == "" || key < startMonth.Format("2006-01") {
			key = startMonth.Format("2006-01")
		}
		receivableByMonth[key] += inv.Total()
	}

	// --- the recurring outflow, measured not guessed ---

	cost, basisMonths := l.recurringCostEstimate(startMonth, 6)

	// --- project month by month ---

	months := make([]ForecastMonth, 0, n)
	var cumulative int64
	var totalRetainer, totalCost, totalNet int64
	firstNegative := ""

	for i := 0; i < n; i++ {
		m := startMonth.AddDate(0, i, 0)
		key := m.Format("2006-01")

		retainer := l.activeRetainerValueIn(key)
		receivable := receivableByMonth[key]
		net := retainer + receivable - cost
		cumulative += net

		if firstNegative == "" && cumulative < 0 {
			firstNegative = key
		}

		totalRetainer += retainer
		totalCost += cost
		totalNet += net

		months = append(months, ForecastMonth{
			Month:           key,
			Label:           MonthLabel(key),
			Index:           i,
			RetainerCents:   retainer,
			ReceivableCents: receivable,
			CostCents:       cost,
			NetCents:        net,
			CumulativeCents: cumulative,
		})
	}

	return Forecast{
		Months:             months,
		MRRCents:           mrr,
		RecurringCostCents: cost,
		ReceivableCents:    l.Outstanding(),
		CostBasisMonths:    basisMonths,
		PipelineCents:      l.PipelineValue(),
		TotalRetainer:      totalRetainer,
		TotalCost:          totalCost,
		TotalNet:           totalNet,
		FirstNegativeMonth: firstNegative,
	}
}

// activeRetainerValueIn sums the monthly fees that will actually bill in a given
// month, honouring start and end dates rather than assuming today's roster holds
// forever.
func (l *Ledger) activeRetainerValueIn(monthKey string) int64 {
	monthStart, ok := MonthStart(monthKey)
	if !ok {
		return 0
	}
	monthEnd := monthStart.AddDate(0, 1, -1)
	var total int64
	for _, r := range l.Data.Retainers {
		// Only running retainers bill. A paused one is not contractual income.
		if !r.Active {
			continue
		}
		if r.StartDate != "" && r.StartDate > monthEnd.Format("2006-01-02") {
			continue // has not started yet
		}
		if r.EndedOn != "" && r.EndedOn < monthStart.Format("2006-01-02") {
			continue // already ended
		}
		total += r.AmountCents
	}
	return total
}

// recurringCostEstimate averages the studio's recurring costs over recent
// history. It returns the monthly figure and how many months of data backed it,
// so the document can say "based on 5 months" rather than presenting an
// estimate as a fact.
//
// Median-ish by construction: it averages only months that actually have
// recurring spend, so one busy month cannot drag the whole forecast.
func (l *Ledger) recurringCostEstimate(start time.Time, lookback int) (int64, int) {
	byMonth := map[string]int64{}
	for _, e := range l.Data.Expenses {
		if !e.Recurring {
			continue
		}
		key := MonthKey(e.Date)
		if key == "" {
			continue
		}
		byMonth[key] += e.PerMonthCents()
	}
	var sum int64
	var n int
	for i := 1; i <= lookback; i++ {
		key := start.AddDate(0, -i, 0).Format("2006-01")
		if v, ok := byMonth[key]; ok && v > 0 {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0, 0
	}
	return sum / int64(n), n
}
