package reports

import (
	"fmt"
	"sort"
	"strings"

	"countnumbas/internal/store"
)

// Basis selects which invoices count as revenue.
type Basis string

const (
	// Accrual counts every invoice that has actually been issued (sent or
	// paid) on its issue date — the standard small-business books.
	Accrual Basis = "accrual"
	// Cash counts only money received, on the date it was paid.
	Cash Basis = "cash"
)

// Ledger is a read-only view over a snapshot with the derived numbers every
// report needs. Build one per request with NewLedger.
type Ledger struct {
	Data   store.Data
	Basis  Basis
	Symbol string
	Now    string // today, YYYY-MM-DD
}

// NewLedger wraps a snapshot.
func NewLedger(d store.Data, basis Basis, today string) *Ledger {
	if basis == "" {
		basis = Accrual
	}
	sym := d.Settings.Currency
	if sym == "" {
		sym = "$"
	}
	return &Ledger{Data: d, Basis: basis, Symbol: sym, Now: today}
}

// Money renders an amount in the ledger's currency.
func (l *Ledger) Money(cents int64) string { return Fmt(cents, l.Symbol) }

// MoneyParen renders an amount accounting-style.
func (l *Ledger) MoneyParen(cents int64) string { return FmtParen(cents, l.Symbol) }

// RevenueDate returns the date an invoice lands on the books, and whether it
// counts at all under the ledger's basis.
func (l *Ledger) RevenueDate(inv store.Invoice) (string, bool) {
	if inv.Status == store.InvVoid || inv.Status == store.InvDraft {
		return "", false
	}
	if l.Basis == Cash {
		if inv.Status != store.InvPaid || inv.PaidOn == "" {
			return "", false
		}
		return inv.PaidOn, true
	}
	return inv.IssuedOn, true
}

// RevenueIn sums net revenue whose booking date falls in the period.
func (l *Ledger) RevenueIn(p Period) int64 {
	var t int64
	for _, inv := range l.Data.Invoices {
		if d, ok := l.RevenueDate(inv); ok && p.Contains(d) {
			t += inv.AmountCents
		}
	}
	return t
}

// RevenueByKind sums net revenue in the period, keyed by invoice kind.
func (l *Ledger) RevenueByKind(p Period) map[string]int64 {
	out := map[string]int64{}
	for _, inv := range l.Data.Invoices {
		if d, ok := l.RevenueDate(inv); ok && p.Contains(d) {
			out[inv.Kind] += inv.AmountCents
		}
	}
	return out
}

// RevenueByMonth buckets net revenue into YYYY-MM keys.
func (l *Ledger) RevenueByMonth() map[string]int64 {
	out := map[string]int64{}
	for _, inv := range l.Data.Invoices {
		if d, ok := l.RevenueDate(inv); ok {
			if k := MonthKey(d); k != "" {
				out[k] += inv.AmountCents
			}
		}
	}
	return out
}

// TaxCollected sums the sales tax on invoices booked in the period.
func (l *Ledger) TaxCollected(p Period) int64 {
	var t int64
	for _, inv := range l.Data.Invoices {
		if d, ok := l.RevenueDate(inv); ok && p.Contains(d) {
			t += inv.TaxCents
		}
	}
	return t
}

// ExpensesIn sums expense amounts in the period.
func (l *Ledger) ExpensesIn(p Period) int64 {
	var t int64
	for _, e := range l.Data.Expenses {
		if p.Contains(e.Date) {
			t += e.AmountCents
		}
	}
	return t
}

// ExpenseTaxIn sums the tax paid on expenses booked in the period (an input
// credit in VAT/GST jurisdictions).
func (l *Ledger) ExpenseTaxIn(p Period) int64 {
	var t int64
	for _, e := range l.Data.Expenses {
		if p.Contains(e.Date) {
			t += e.TaxCents
		}
	}
	return t
}

// DeductibleIn sums only expenses flagged deductible.
func (l *Ledger) DeductibleIn(p Period) int64 {
	var t int64
	for _, e := range l.Data.Expenses {
		if p.Contains(e.Date) && e.Deductible {
			t += e.AmountCents
		}
	}
	return t
}

// ExpensesByCategoryIn buckets expenses in the period by category.
func (l *Ledger) ExpensesByCategoryIn(p Period) []CategoryTotal {
	var keys []string
	var vals []int64
	for _, e := range l.Data.Expenses {
		if p.Contains(e.Date) {
			keys = append(keys, e.Category)
			vals = append(vals, e.AmountCents)
		}
	}
	return TotalsBy(keys, vals)
}

// ExpensesByMonth buckets expenses into YYYY-MM keys.
func (l *Ledger) ExpensesByMonth() map[string]int64 {
	out := map[string]int64{}
	for _, e := range l.Data.Expenses {
		if k := MonthKey(e.Date); k != "" {
			out[k] += e.AmountCents
		}
	}
	return out
}

// Outstanding sums the gross value of unpaid, issued invoices.
func (l *Ledger) Outstanding() int64 {
	var t int64
	for _, inv := range l.Data.Invoices {
		if inv.Status == store.InvSent {
			t += inv.Total()
		}
	}
	return t
}

// Overdue sums unpaid invoices whose due date has passed.
func (l *Ledger) Overdue() int64 {
	var t int64
	for _, inv := range l.Data.Invoices {
		if inv.Status == store.InvSent && inv.DueOn != "" && inv.DueOn < l.Now {
			t += inv.Total()
		}
	}
	return t
}

// MRR is the monthly recurring revenue actually billing this month.
//
// Deliberately date-aware: a retainer that has been signed but starts in three
// months is not recurring revenue today, and counting it would overstate what
// the business currently earns. Use ARR() only as a forward run-rate, never as
// a statement about the present.
func (l *Ledger) MRR() int64 {
	return l.activeRetainerValueIn(MonthKey(l.Now))
}

// MRRIn is the recurring value that will bill in a specific month.
func (l *Ledger) MRRIn(monthKey string) int64 {
	return l.activeRetainerValueIn(monthKey)
}

// ARR is MRR annualised.
func (l *Ledger) ARR() int64 { return l.MRR() * 12 }

// DemoRevenue is the value of won project work: completed + active projects.
func (l *Ledger) PipelineValue() int64 {
	var t int64
	for _, p := range l.Data.Projects {
		if p.Status == store.StatusActive || p.Status == store.StatusLead {
			t += p.PriceCents
		}
	}
	return t
}

// ProjectBilled sums the invoices attached to a project.
func (l *Ledger) ProjectBilled(projectID string) int64 {
	var t int64
	for _, inv := range l.Data.Invoices {
		if inv.ProjectID == projectID && inv.Status != store.InvVoid {
			t += inv.AmountCents
		}
	}
	return t
}

// ProjectPaid sums invoices on a project that have been paid.
func (l *Ledger) ProjectPaid(projectID string) int64 {
	var t int64
	for _, inv := range l.Data.Invoices {
		if inv.ProjectID == projectID && inv.Status == store.InvPaid {
			t += inv.AmountCents
		}
	}
	return t
}

// ProjectCost sums expenses attributed directly to a project.
//
// Deliberately direct only. Overhead (rent, software, insurance) is not spread
// across projects on some arbitrary basis: allocation by revenue or by hours
// would produce margins that look precise and are not. A project's margin here
// is contribution, not fully-loaded profit — and the report says so in words.
func (l *Ledger) ProjectCost(projectID string) int64 {
	var t int64
	for _, e := range l.Data.Expenses {
		if e.ProjectID == projectID {
			t += e.AmountCents
		}
	}
	return t
}

// ProjectCostIn sums direct project cost booked inside the period.
func (l *Ledger) ProjectCostIn(projectID string, p Period) int64 {
	var t int64
	for _, e := range l.Data.Expenses {
		if e.ProjectID == projectID && p.Contains(e.Date) {
			t += e.AmountCents
		}
	}
	return t
}

// UnattributedCost sums expenses that belong to no project — the overhead the
// project margins do not absorb.
func (l *Ledger) UnattributedCostIn(p Period) int64 {
	var t int64
	for _, e := range l.Data.Expenses {
		if e.ProjectID == "" && p.Contains(e.Date) {
			t += e.AmountCents
		}
	}
	return t
}

// ProjectProfit is one row of the project profitability statement.
type ProjectProfit struct {
	ProjectID    string `json:"projectId"`
	Name         string `json:"name"`
	ClientName   string `json:"clientName"`
	Status       string `json:"status"`
	FeeCents     int64  `json:"feeCents"`
	RevenueCents int64  `json:"revenueCents"`
	CostCents    int64  `json:"costCents"`
	ProfitCents  int64  `json:"profitCents"`
	// MarginPct is profit as a share of revenue. Zero revenue yields 0, and the
	// report renders that as "—" rather than a misleading 0%.
	MarginPct float64 `json:"marginPct"`
	// Minutes of time logged, and what the job actually paid per hour.
	Minutes       int   `json:"minutes"`
	EffectiveRate int64 `json:"effectiveRateCents"`
	// TargetRate is the rate this job was expected to earn per hour.
	TargetRate int64 `json:"targetRateCents"`
}

// ProjectProfits rolls every project up into revenue, direct cost and margin,
// most profitable first.
func (l *Ledger) ProjectProfits(p Period) []ProjectProfit {
	out := make([]ProjectProfit, 0, len(l.Data.Projects))
	for _, pr := range l.Data.Projects {
		rev := l.ProjectBilled(pr.ID)
		if l.Basis == Cash {
			rev = l.ProjectPaid(pr.ID)
		}
		// A project whose invoices all fall outside the period still belongs in
		// an all-time view; ProjectBilled is lifetime by design, so the period
		// only filters cost to keep the two sides comparable when a window is
		// given.
		cost := l.ProjectCost(pr.ID)
		if p.From != "" || p.To != "" {
			cost = l.ProjectCostIn(pr.ID, p)
		}
		row := ProjectProfit{
			ProjectID:    pr.ID,
			Name:         pr.Name,
			ClientName:   l.Data.ClientName(pr.ClientID),
			Status:       pr.Status,
			FeeCents:     pr.PriceCents,
			RevenueCents: rev,
			CostCents:    cost,
			ProfitCents:  rev - cost,
		}
		if rev > 0 {
			row.MarginPct = float64(row.ProfitCents) / float64(rev) * 100
		}
		row.Minutes = l.ProjectMinutes(pr.ID)
		row.EffectiveRate = l.EffectiveRateCents(pr.ID)
		row.TargetRate = l.RateFor(pr.ID)
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ProfitCents != out[j].ProfitCents {
			return out[i].ProfitCents > out[j].ProfitCents
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ProjectMinutes sums time logged against a project.
func (l *Ledger) ProjectMinutes(projectID string) int {
	var m int
	for _, e := range l.Data.Time {
		if e.ProjectID == projectID {
			m += e.Minutes
		}
	}
	return m
}

// ProjectMinutesIn sums logged time inside the period.
func (l *Ledger) ProjectMinutesIn(projectID string, p Period) int {
	var m int
	for _, e := range l.Data.Time {
		if e.ProjectID == projectID && p.Contains(e.Date) {
			m += e.Minutes
		}
	}
	return m
}

// RateFor resolves the hourly rate that applies to a project: its own override
// if set, otherwise the studio default.
func (l *Ledger) RateFor(projectID string) int64 {
	if pr, ok := l.Data.Project(projectID); ok && pr.RateCents > 0 {
		return pr.RateCents
	}
	return l.Data.Settings.HourlyRateCents
}

// EffectiveRateCents is what the job actually paid per hour: revenue earned
// divided by time logged.
//
// This is the number a fixed-price studio never sees and most needs. A job can
// show a healthy 60% margin and still have paid £18/hour because it consumed
// three times the effort it was quoted at. Returns 0 when no time is logged —
// the caller must render that as "—", never as a rate.
func (l *Ledger) EffectiveRateCents(projectID string) int64 {
	minutes := l.ProjectMinutes(projectID)
	if minutes <= 0 {
		return 0
	}
	rev := l.ProjectBilled(projectID)
	if l.Basis == Cash {
		rev = l.ProjectPaid(projectID)
	}
	// revenue (cents) / (minutes/60) = cents per hour
	return rev * 60 / int64(minutes)
}

// FormatMinutes renders a duration as "12h 30m" or "45m".
func FormatMinutes(m int) string {
	if m <= 0 {
		return "—"
	}
	h := m / 60
	rem := m % 60
	if h == 0 {
		return fmt.Sprintf("%dm", rem)
	}
	if rem == 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh %dm", h, rem)
}

// HoursDecimal renders minutes as a decimal hour count, for arithmetic display.
func HoursDecimal(m int) float64 { return float64(m) / 60 }

// ClientRevenue is a per-client roll-up for the revenue report.
type ClientRevenue struct {
	ClientID         string `json:"clientId"`
	Name             string `json:"name"`
	InvoicedCents    int64  `json:"invoicedCents"`
	PaidCents        int64  `json:"paidCents"`
	OutstandingCents int64  `json:"outstandingCents"`
	InvoiceCount     int    `json:"invoiceCount"`
	// LatestInvoiceID and LatestInvoiceOn point at the most recent invoice for
	// this client, so a dashboard row can jump straight to it.
	LatestInvoiceID string `json:"latestInvoiceId"`
	LatestInvoiceOn string `json:"latestInvoiceOn"`
}

// RevenueByClient rolls invoices in the period up per client, most valuable
// first.
func (l *Ledger) RevenueByClient(p Period) []ClientRevenue {
	agg := map[string]*ClientRevenue{}
	order := []string{}
	for _, inv := range l.Data.Invoices {
		if inv.Status == store.InvVoid || inv.Status == store.InvDraft {
			continue
		}
		d := inv.IssuedOn
		if inv.Status == store.InvPaid && inv.PaidOn != "" {
			if !p.Contains(inv.PaidOn) && !p.Contains(d) {
				continue
			}
		} else if !p.Contains(d) {
			continue
		}
		a, ok := agg[inv.ClientID]
		if !ok {
			a = &ClientRevenue{ClientID: inv.ClientID, Name: l.Data.ClientName(inv.ClientID)}
			agg[inv.ClientID] = a
			order = append(order, inv.ClientID)
		}
		a.InvoicedCents += inv.AmountCents
		a.InvoiceCount++
		// Track the newest invoice by issue date; ties go to the later id so the
		// choice is stable between runs.
		if inv.IssuedOn > a.LatestInvoiceOn ||
			(inv.IssuedOn == a.LatestInvoiceOn && inv.ID > a.LatestInvoiceID) {
			a.LatestInvoiceOn = inv.IssuedOn
			a.LatestInvoiceID = inv.ID
		}
		if inv.Status == store.InvPaid {
			a.PaidCents += inv.AmountCents
		} else {
			a.OutstandingCents += inv.Total()
		}
	}
	out := make([]ClientRevenue, 0, len(order))
	for _, id := range order {
		out = append(out, *agg[id])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].InvoicedCents > out[j].InvoicedCents })
	return out
}

// AgingBucket is one row of the accounts-receivable aging report.
type AgingBucket struct {
	Label          string   `json:"label"`
	MinDays        int      `json:"minDays"`
	MaxDays        int      `json:"maxDays"`
	Cents          int64    `json:"cents"`
	Count          int      `json:"count"`
	InvoiceNumbers []string `json:"invoiceNumbers"`
}

// AgingBuckets partitions outstanding invoices into 30-day buckets at `asOf`.
func (l *Ledger) AgingBuckets(asOf string) []AgingBucket {
	buckets := []AgingBucket{
		{Label: "Current", MinDays: -100000, MaxDays: 0},
		{Label: "1–30 days", MinDays: 1, MaxDays: 30},
		{Label: "31–60 days", MinDays: 31, MaxDays: 60},
		{Label: "61–90 days", MinDays: 61, MaxDays: 90},
		{Label: "90+ days", MinDays: 91, MaxDays: 1 << 20},
	}
	for _, inv := range l.Data.Invoices {
		if inv.Status != store.InvSent {
			continue
		}
		due := inv.DueOn
		if due == "" {
			due = inv.IssuedOn
		}
		age := DaysBetween(due, asOf)
		for i := range buckets {
			if age >= buckets[i].MinDays && age <= buckets[i].MaxDays {
				buckets[i].Cents += inv.Total()
				buckets[i].Count++
				buckets[i].InvoiceNumbers = append(buckets[i].InvoiceNumbers, inv.Number)
				break
			}
		}
	}
	return buckets
}

// MonthSeries builds a continuous month-by-month revenue/expense series, which
// is what every chart and the cash-flow statement both want.
type MonthSeries struct {
	Month        string `json:"month"`
	Label        string `json:"label"`
	RevenueCents int64  `json:"revenueCents"`
	ExpenseCents int64  `json:"expenseCents"`
	NetCents     int64  `json:"netCents"`
}

// Series returns a series over the months spanned by the period.
func (l *Ledger) Series(p Period) []MonthSeries {
	rev := l.RevenueByMonth()
	exp := l.ExpensesByMonth()
	var keys []string
	if p.From != "" && p.To != "" {
		keys = MonthRange(MonthKey(p.From), MonthKey(p.To))
	}
	if len(keys) == 0 {
		seen := map[string]bool{}
		for k := range rev {
			seen[k] = true
		}
		for k := range exp {
			seen[k] = true
		}
		for k := range seen {
			keys = append(keys, k)
		}
		sort.Strings(keys)
	}
	out := make([]MonthSeries, 0, len(keys))
	for _, k := range keys {
		out = append(out, MonthSeries{
			Month:        k,
			Label:        MonthLabel(k),
			RevenueCents: rev[k],
			ExpenseCents: exp[k],
			NetCents:     rev[k] - exp[k],
		})
	}
	return out
}

// KindLabel turns an invoice kind into a human label.
func KindLabel(kind string) string {
	switch kind {
	case store.KindDeposit:
		return "Project deposit"
	case store.KindFinal:
		return "Project balance"
	case store.KindRetainer:
		return "Retainer"
	default:
		return "Other"
	}
}

// StatusLabel turns an invoice status into a human label.
func StatusLabel(status string) string {
	switch status {
	case store.InvDraft:
		return "Draft"
	case store.InvSent:
		return "Sent"
	case store.InvPaid:
		return "Paid"
	case store.InvVoid:
		return "Void"
	}
	return strings.Title(status)
}
