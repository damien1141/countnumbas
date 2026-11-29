package reports

import (
	"fmt"
	"sort"
	"time"
)

// Insights are observations the ledger supports and an owner would want to see.
//
// The rule for everything in this file: if the books cannot prove it, do not
// say it. In particular there is no price history for retainers, so this code
// never claims a retainer is "underpriced" — it can only say how long one has
// run unchanged. Likewise a concentration figure is a question to consider,
// never a prescription to fire a client.
type Insights struct {
	// Concentration is the largest client's share of invoiced revenue.
	Concentration *ConcentrationInsight `json:"concentration"`
	// StaleRetainers are running retainers with no price change on record for
	// a long time. "No change on record" is literal, not inferred.
	StaleRetainers []RetainerInsight `json:"staleRetainers"`
	// MarginDrain lists projects with time logged that paid under the target rate.
	MarginDrain []MarginInsight `json:"marginDrain"`
}

// ConcentrationInsight flags a single client dominating revenue.
type ConcentrationInsight struct {
	ClientID    string  `json:"clientId"`
	Name        string  `json:"name"`
	SharePct    float64 `json:"sharePct"`
	Cents       int64   `json:"cents"`
	TotalCents  int64   `json:"totalCents"`
	ClientCount int     `json:"clientCount"`
	// ThresholdPct is the share at which this fires, stated so the reader can
	// judge whether the rule suits their business.
	ThresholdPct float64 `json:"thresholdPct"`
}

// RetainerInsight reports what a frozen retainer price has cost in real terms.
//
// The measure is erosion, not age. A retainer held flat for three years while
// the studio's costs also stayed flat is fine; the same retainer held flat while
// costs climbed 20% has quietly lost a fifth of its value. Age alone cannot
// distinguish those, so age alone is not the trigger.
type RetainerInsight struct {
	RetainerID  string `json:"retainerId"`
	ClientName  string `json:"clientName"`
	Name        string `json:"name"`
	AmountCents int64  `json:"amountCents"`
	// MonthsUnchanged counts from the last recorded price change.
	MonthsUnchanged int `json:"monthsUnchanged"`
	// Since is the date the current price took effect.
	Since string `json:"since"`
	// LastChangeSource distinguishes a proven change from a recorded start.
	Proven bool `json:"proven"`
	// CostChangePct is how far the studio's recurring costs have moved since
	// that date, as a percentage.
	CostChangePct float64 `json:"costChangePct"`
	// ErosionCents estimates the monthly value lost to that drift.
	ErosionCents int64 `json:"erosionCents"`
	// SuggestedCents is the amount that would restore the original real value.
	// Zero when costs have not risen (nothing to restore).
	SuggestedCents int64 `json:"suggestedCents"`
	// Note states the evidence in words.
	Note string `json:"note"`
}

// MarginInsight is a fixed-fee job that paid below the studio's target rate.
type MarginInsight struct {
	ProjectID     string `json:"projectId"`
	Name          string `json:"name"`
	EffectiveRate int64  `json:"effectiveRateCents"`
	TargetRate    int64  `json:"targetRateCents"`
	Minutes       int    `json:"minutes"`
	Shortfall     int64  `json:"shortfallCents"`
}

// Threshold used for concentration. 50% means one client is more than half the
// book — a widely used small-business warning line, and deliberately stated in
// the output so it can be argued with.
const concentrationThresholdPct = 50.0

// Review thresholds. Both must be met: the price must have been frozen long
// enough to be worth mentioning, and costs must have actually moved enough for
// the freeze to have cost something.
const (
	staleMinMonths      = 12
	staleMinCostMovePct = 8.0
)

// Insights derives the observations from the period's revenue and the current
// ledger state.
func (l *Ledger) Insights(p Period) Insights {
	out := Insights{}

	// --- concentration: the largest client's share of revenue in the period ---
	byClient := l.RevenueByClient(p)
	var total int64
	for _, c := range byClient {
		total += c.InvoicedCents
	}
	if total > 0 && len(byClient) > 0 {
		top := byClient[0]
		share := float64(top.InvoicedCents) / float64(total) * 100
		if share >= concentrationThresholdPct && len(byClient) > 1 {
			out.Concentration = &ConcentrationInsight{
				ClientID:     top.ClientID,
				Name:         top.Name,
				SharePct:     share,
				Cents:        top.InvoicedCents,
				TotalCents:   total,
				ClientCount:  len(byClient),
				ThresholdPct: concentrationThresholdPct,
			}
		}
	}

	// --- retainer price erosion ---
	//
	// With price history, "unchanged since" is a proven date. Without it, the
	// start date is the best record available and the note says so rather than
	// implying a change was tracked.
	asOf, err := time.Parse("2006-01-02", l.Now)
	if err != nil {
		asOf = time.Now()
	}

	for _, r := range l.Data.Retainers {
		if !r.Active || r.StartDate == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", r.StartDate); err != nil {
			continue
		}

		since := r.StartDate
		proven := false
		if len(r.PriceHistory) > 0 {
			since = r.PriceHistory[len(r.PriceHistory)-1].Date
			proven = len(r.PriceHistory) > 1
		}
		sinceDate, err := time.Parse("2006-01-02", since)
		if err != nil {
			continue
		}
		months := (asOf.Year()-sinceDate.Year())*12 + int(asOf.Month()) - int(sinceDate.Month())
		if months < staleMinMonths {
			continue
		}

		// How far have the studio's recurring costs moved since that price was
		// set? Trailing rate vs. the rate back then, both from the ledger.
		changePct, ok := l.recurringCostChangeSince(since)
		if !ok || changePct < staleMinCostMovePct {
			continue
		}

		erosion := int64(float64(r.AmountCents) * changePct / 100)
		out.StaleRetainers = append(out.StaleRetainers, RetainerInsight{
			RetainerID:      r.ID,
			ClientName:      l.Data.ClientName(r.ClientID),
			Name:            r.Name,
			AmountCents:     r.AmountCents,
			MonthsUnchanged: months,
			Since:           since,
			Proven:          proven,
			CostChangePct:   changePct,
			ErosionCents:    erosion,
			SuggestedCents:  r.AmountCents + erosion,
			Note: fmt.Sprintf(
				"%s held at %s for %d months while recurring costs rose %.0f%%",
				r.Name, l.Money(r.AmountCents), months, changePct),
		})
	}

	// Most eroded first: the biggest quiet loss deserves the top line.
	sort.SliceStable(out.StaleRetainers, func(i, j int) bool {
		return out.StaleRetainers[i].ErosionCents > out.StaleRetainers[j].ErosionCents
	})

	// --- fixed-fee jobs paying under the target rate ---
	for _, pr := range l.ProjectProfits(p) {
		if pr.Minutes <= 0 || pr.EffectiveRate <= 0 || pr.TargetRate <= 0 {
			continue
		}
		if pr.EffectiveRate >= pr.TargetRate {
			continue
		}
		out.MarginDrain = append(out.MarginDrain, MarginInsight{
			ProjectID:     pr.ProjectID,
			Name:          pr.Name,
			EffectiveRate: pr.EffectiveRate,
			TargetRate:    pr.TargetRate,
			Minutes:       pr.Minutes,
			Shortfall:     (pr.TargetRate - pr.EffectiveRate) * int64(pr.Minutes) / 60,
		})
	}

	return out
}

// Questions renders the observations as short, honest lines. Wording matters:
// these prompt a decision, they do not make one.
func (i Insights) Questions(money func(int64) string) []string {
	var out []string
	if c := i.Concentration; c != nil {
		out = append(out, fmt.Sprintf(
			"%s is %.0f%% of revenue over the period (%s of %s) across %d clients. Is that a dependence you are comfortable with?",
			c.Name, c.SharePct, money(c.Cents), money(c.TotalCents), c.ClientCount))
	}
	for _, r := range i.StaleRetainers {
		out = append(out, fmt.Sprintf("%s. %s. Worth a conversation?",
			r.ClientName, r.Note))
	}
	for _, m := range i.MarginDrain {
		out = append(out, fmt.Sprintf(
			"%s paid %s/hour against a %s target across %s. Price the next one like this, or scope it differently?",
			m.Name, money(m.EffectiveRate), money(m.TargetRate), FormatMinutes(m.Minutes)))
	}
	return out
}

// recurringCostChangeSince reports how far the studio's recurring spend has
// moved between the month `since` and the recent trailing rate, as a percentage.
//
// Both figures come from recorded recurring expenses, averaged over the months
// that actually have them. It returns false when either side lacks enough data —
// guessing a cost trend would make the erosion figure fiction.
func (l *Ledger) recurringCostChangeSince(since string) (float64, bool) {
	sinceMonth := MonthKey(since)
	if sinceMonth == "" {
		return 0, false
	}
	asOf, err := time.Parse("2006-01-02", l.Now)
	if err != nil {
		return 0, false
	}
	nowMonth := time.Date(asOf.Year(), asOf.Month(), 1, 0, 0, 0, 0, time.UTC)

	// Then: the three months starting at `since`.
	thenAvg, thenN := l.avgRecurringCost(sinceMonth, 3)
	if thenN == 0 || thenAvg == 0 {
		return 0, false
	}
	// Now: the most recent months that actually recorded recurring spend.
	// Anchoring on "the last three calendar months" fails whenever billing
	// pauses (a skipped month, a quiet quarter), so search back for data.
	nowAvg, nowN := l.recentRecurringCost(nowMonth, 3, 9)
	if nowN == 0 {
		return 0, false
	}

	return (float64(nowAvg) - float64(thenAvg)) / float64(thenAvg) * 100, true
}

// recentRecurringCost averages the `n` most recent months that recorded
// recurring spend, searching back at most `lookback` months. Returns 0,0 when
// nothing is found in that window.
func (l *Ledger) recentRecurringCost(from time.Time, n, lookback int) (int64, int) {
	byMonth := map[string]int64{}
	for _, e := range l.Data.Expenses {
		if !e.Recurring {
			continue
		}
		if k := MonthKey(e.Date); k != "" {
			byMonth[k] += e.PerMonthCents()
		}
	}
	var sums []int64
	for i := 0; i < lookback && len(sums) < n; i++ {
		key := from.AddDate(0, -i, 0).Format("2006-01")
		if v, ok := byMonth[key]; ok && v > 0 {
			sums = append(sums, v)
		}
	}
	if len(sums) == 0 {
		return 0, 0
	}
	var total int64
	for _, v := range sums {
		total += v
	}
	return total / int64(len(sums)), len(sums)
}

// avgRecurringCost averages recurring spend across `n` months starting at
// startKey, counting only months that recorded any recurring spend.
func (l *Ledger) avgRecurringCost(startKey string, n int) (int64, int) {
	start, err := time.Parse("2006-01", startKey)
	if err != nil {
		return 0, 0
	}
	byMonth := map[string]int64{}
	for _, e := range l.Data.Expenses {
		if !e.Recurring {
			continue
		}
		if k := MonthKey(e.Date); k != "" {
			byMonth[k] += e.PerMonthCents()
		}
	}
	var sum int64
	var count int
	for i := 0; i < n; i++ {
		key := start.AddDate(0, i, 0).Format("2006-01")
		if v, ok := byMonth[key]; ok && v > 0 {
			sum += v
			count++
		}
	}
	if count == 0 {
		return 0, 0
	}
	return sum / int64(count), count
}

// ClientFocus is a one-line observation about the shape of the client book,
// derived from invoiced revenue. It exists for the dashboard, where a card of
// numbers benefits from a sentence saying what to notice.
//
// The rule holds across the whole shape: it names the concentration risk when
// one client dominates, the long tail when the top few are evenly matched, and
// the thin book when there is barely enough history to say anything at all.
// When the data cannot support a claim it returns "" rather than hedging.
type ClientFocus struct {
	// Headline is the short imperative line shown under the figures.
	Headline string `json:"headline"`
	// Detail names the numbers the headline rests on, so it can be checked.
	Detail string `json:"detail"`
}

// ClientFocus derives the observation from a revenue roll-up. The symbol is
// passed in because a ledger in pounds must not print dollars.
func ClientFocusOf(clients []ClientRevenue, symbol string) ClientFocus {
	if len(clients) == 0 {
		return ClientFocus{}
	}
	var total int64
	for _, c := range clients {
		total += c.InvoicedCents
	}
	if total <= 0 {
		return ClientFocus{}
	}

	top := clients[0]
	share := float64(top.InvoicedCents) / float64(total) * 100

	switch {
	case len(clients) == 1:
		return ClientFocus{
			Headline: "Your whole year rests on one client.",
			Detail:   fmt.Sprintf("%s is 100%% of invoiced revenue. A second client would halve the risk.", top.Name),
		}

	case share >= 50:
		second := clients[1]
		return ClientFocus{
			Headline: "One client is carrying the year. Worth broadening.",
			Detail: fmt.Sprintf("%s is %.0f%% of revenue (%s); the next largest is %s.",
				top.Name, share, shortMoney(top.InvoicedCents, symbol), shortMoney(second.InvoicedCents, symbol)),
		}

	case share >= 34:
		return ClientFocus{
			Headline: "Revenue is fairly balanced across clients.",
			Detail: fmt.Sprintf("The largest, %s, is %.0f%% of %s across %d clients.",
				top.Name, share, shortMoney(total, symbol), len(clients)),
		}

	default:
		// A top client under a third means a healthy spread: say so plainly
		// rather than inventing a concern.
		return ClientFocus{
			Headline: "No single client dominates the book.",
			Detail: fmt.Sprintf("The largest is %s at %.0f%% of %s across %d clients.",
				top.Name, share, shortMoney(total, symbol), len(clients)),
		}
	}
}

// shortMoney renders a compact figure for a short prose line, e.g. "£40.5k".
func shortMoney(n int64, symbol string) string {
	units := float64(n) / 100
	switch {
	case units >= 1_000_000:
		return fmt.Sprintf("%s%.1fM", symbol, units/1_000_000)
	case units >= 10_000:
		return fmt.Sprintf("%s%.1fk", symbol, units/1_000)
	case units >= 1_000:
		return fmt.Sprintf("%s%.2fk", symbol, units/1_000)
	default:
		return fmt.Sprintf("%s%.0f", symbol, units)
	}
}
