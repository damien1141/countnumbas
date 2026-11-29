package reports

import (
	"fmt"
	"sort"
	"strings"

	"countnumbas/internal/pdf"
	"countnumbas/internal/store"
)

// Report IDs are the stable keys the API, UI and PDF router all share.
type ReportID string

const (
	ReportProfitLoss      ReportID = "profit-loss"
	ReportIncomeStatement ReportID = "income-statement"
	ReportExpenses        ReportID = "expenses"
	ReportRevenueByClient ReportID = "revenue-by-client"
	ReportAging           ReportID = "aging"
	ReportTax             ReportID = "tax"
	ReportCashFlow        ReportID = "cash-flow"
	ReportRetainers       ReportID = "retainers"
	ReportInvoice         ReportID = "invoice"
	ReportProjectProfit   ReportID = "project-profitability"
	ReportForecast        ReportID = "cash-forecast"
	ReportInsights        ReportID = "insights"
)

// ReportMeta describes one statement for the reports index the UI renders.
type ReportMeta struct {
	ID          ReportID `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	NeedsPeriod bool     `json:"needsPeriod"`
	NeedsBasis  bool     `json:"needsBasis"`
}

// Catalogue is the list the Reports page shows, in reading order.
var Catalogue = []ReportMeta{
	{ReportProfitLoss, "Profit & Loss", "Revenue against costs, month by month with a full-year total.", true, true},
	{ReportIncomeStatement, "Income Statement", "A single-period statement of revenue, expenses and net profit.", true, true},
	{ReportExpenses, "Expense Report", "Every expense itemised, grouped by category, with deductible totals.", true, false},
	{ReportRevenueByClient, "Revenue by Client", "Who paid what, invoiced versus collected, ranked by value.", true, false},
	{ReportProjectProfit, "Project Profitability", "What each job earned against what it directly cost, and the margin between.", true, true},
	{ReportAging, "Accounts Receivable Aging", "Outstanding invoices bucketed by how overdue they are.", false, false},
	{ReportTax, "Tax Summary", "Sales tax collected, tax paid on expenses, and a set-aside projection.", true, true},
	{ReportCashFlow, "Cash Flow", "Money in against money out per month, with a running balance.", true, false},
	{ReportForecast, "Cash Forecast", "Six months forward from contractual retainers and known costs. Nothing assumed.", false, false},
	{ReportInsights, "Business Insights", "What the books say to notice: concentration, unchanged retainers, jobs that paid under target.", true, false},
	{ReportRetainers, "Retainer Schedule", "Active and ended retainers with their monthly and annual value.", false, false},
	{ReportInvoice, "Invoice", "A single invoice as a sendable PDF document.", false, false},
}

// Meta returns the catalogue entry for an id.
func Meta(id ReportID) (ReportMeta, bool) {
	for _, m := range Catalogue {
		if m.ID == id {
			return m, true
		}
	}
	return ReportMeta{}, false
}

// Options carries everything a report build needs.
type Options struct {
	// Period applies to the period-based statements.
	Period Period
	// AsOf is the reference date for aging (defaults to Options.Today).
	AsOf string
	// InvoiceID selects the invoice for the invoice document.
	InvoiceID string
	// Style selects the visual theme: "" or "classic" is the plain default,
	// "kami" is the editorial look. Resolved through ThemeFor.
	Style string
}

// Build renders the report with the given id to PDF bytes.
func Build(l *Ledger, id ReportID, opts Options) ([]byte, error) {
	t := ThemeFor(opts.Style)
	switch id {
	case ReportProfitLoss:
		return buildProfitLoss(l, t, opts).Bytes()
	case ReportIncomeStatement:
		return buildIncomeStatement(l, t, opts).Bytes()
	case ReportExpenses:
		return buildExpenses(l, t, opts).Bytes()
	case ReportRevenueByClient:
		return buildRevenueByClient(l, t, opts).Bytes()
	case ReportAging:
		return buildAging(l, t, opts).Bytes()
	case ReportTax:
		return buildTax(l, t, opts).Bytes()
	case ReportCashFlow:
		return buildCashFlow(l, t, opts).Bytes()
	case ReportRetainers:
		return buildRetainers(l, t, opts).Bytes()
	case ReportInvoice:
		return buildInvoice(l, t, opts)
	case ReportProjectProfit:
		return buildProjectProfitability(l, t, opts).Bytes()
	case ReportForecast:
		return buildForecast(l, t, opts).Bytes()
	case ReportInsights:
		return buildInsights(l, t, opts).Bytes()
	}
	return nil, fmt.Errorf("unknown report %q", id)
}

// ---------------------------------------------------------------------------
// Shared document furniture
// ---------------------------------------------------------------------------

// newDoc opens a document with the agency's identity in the footer and a
// running header rule on continuation pages.
func newDoc(l *Ledger, t Theme, title, subtitle string) *pdf.Doc {
	s := l.Data.Settings
	name := s.BusinessName
	if name == "" {
		name = "My Agency"
	}
	doc := pdf.New(pdf.Options{
		Title:      title,
		Author:     name,
		Subject:    subtitle,
		FooterLeft: name + " · " + title,
		// Footer/header colours come from the theme so a Kami document does not
		// print warm-grey chrome on parchment.
		FooterColor: t.InkMuted,
		RuleColor:   t.Hairline,
	})
	// Kami paints a parchment ground; Classic leaves the page white.
	doc.SetPageFill(t.Paper)
	doc.SetTableStyle(t.Table)
	return doc
}

// masthead draws the document header. Classic renders a form-like pair of
// blocks closed by an accent rule; the editorial theme renders a document
// title block — a tracked eyebrow, a large serif title, and a quiet meta
// column — closed by a hairline.
func masthead(d *pdf.Doc, l *Ledger, t Theme, title, subtitle string) {
	s := l.Data.Settings
	name := s.BusinessName
	if name == "" {
		name = "My Agency"
	}
	top := d.Y()
	ml, _, _, _ := d.Margins()
	w := d.Width()
	ident := strings.Join(nonEmpty([]string{s.Address, s.Email, s.Phone, s.TaxID}), "  ·  ")

	if t.Editorial {
		// Eyebrow, then title, then subtitle — all left-aligned.
		d.TextAt(ml, top+8, 8, t.Label, t.Accent, t.Eyebrow(name))

		titleSize := t.TitleSize
		titleY := top + 8 + titleSize*0.92
		titleText := d.Truncate(title, titleSize, t.Display, w*0.62)
		d.TextAt(ml, titleY, titleSize, t.Display, t.Ink, titleText)

		subY := titleY + 15
		if subtitle != "" {
			d.TextAt(ml, subY, 9.5, t.Body, t.InkMuted, d.Truncate(subtitle, 9.5, t.Body, w*0.62))
			subY += 13
		}

		// Meta column: the issuer's identity, right-aligned and quiet.
		metaY := top + 10
		for _, line := range nonEmpty([]string{ident}) {
			for _, part := range wrapMetaIdent(line, 34) {
				d.TextRight(ml+w, metaY, 8, t.Body, t.InkMuted, part)
				metaY += 11
			}
		}

		d.SetY(maxF(subY, metaY) + 8)
		d.HRule(ml, ml+w, d.Y(), t.Hairline, t.RuleWeight)
		d.Space(13)
		return
	}

	// Classic: identity left, title right.
	d.TextAt(ml, top+9, 9, t.Body, t.InkMuted, strings.ToUpper(name))
	if ident != "" {
		d.TextAt(ml, top+22, 8, t.Body, t.InkMuted, d.Truncate(ident, 8, t.Body, w*0.5))
	}
	d.TextRight(ml+w, top+13, t.TitleSize, t.LabelB, t.Ink, title)
	if subtitle != "" {
		d.TextRight(ml+w, top+26, 9, t.Body, t.InkMuted, subtitle)
	}

	d.SetY(top + 34)
	d.HRule(ml, ml+w, d.Y(), t.Accent, t.RuleWeight)
	d.Space(10)
}

// wrapMetaIdent splits the identity line at " · " so the right-hand meta column
// never runs past the margin.
func wrapMetaIdent(line string, maxRunes int) []string {
	parts := strings.Split(line, "  ·  ")
	var out []string
	cur := ""
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		cand := p
		if cur != "" {
			cand = cur + " · " + p
		}
		if len([]rune(cand)) > maxRunes && cur != "" {
			out = append(out, cur)
			cur = p
			continue
		}
		cur = cand
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func nonEmpty(vals []string) []string {
	var out []string
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// chip is one headline figure in the summary strip.
type chip struct {
	Label string
	Value string
	Color *pdf.RGB
}

// summaryStrip renders the headline figures. Classic boxes each one; the
// editorial theme sets them as free-standing figures on the paper — large
// serif numbers with small labels, closed by a dotted rule.
func summaryStrip(d *pdf.Doc, t Theme, chips []chip) {
	if len(chips) == 0 {
		return
	}
	ml, _, _, _ := d.Margins()
	w := d.Width()

	if t.Editorial {
		gap := 12.0
		cw := (w - gap*float64(len(chips)-1)) / float64(len(chips))
		const h = 46.0
		d.Need(h + 14)
		top := d.Y()
		for i, c := range chips {
			x := ml + float64(i)*(cw+gap)
			col := t.Ink
			if c.Color != nil {
				col = *c.Color
			}
			// Label above, figure below — the reference sets the number large
			// and lets the label sit quietly beside the eye line.
			d.TextAt(x, top+8, 7.5, t.Label, t.InkMuted,
				d.Truncate(t.Eyebrow(c.Label), 7.5, t.Label, cw-4))
			d.TextAt(x, top+32, t.FigureSize, t.Display, col,
				d.Truncate(c.Value, t.FigureSize, t.Display, cw-4))
		}
		d.SetY(top + h)
		d.HRuleDotted(ml, ml+w, d.Y(), t.Hairline, 0.5, 2.2)
		d.Space(14)
		return
	}

	gap := 6.0
	cw := (w - gap*float64(len(chips)-1)) / float64(len(chips))
	const h = 34.0
	d.Need(h + 10)
	top := d.Y()
	// Each chip owns a Box; its inner gutter comes from the box, so the card
	// border and the text inside it can never disagree about where the edge is.
	const gutter = 8.0
	for i, c := range chips {
		x := ml + float64(i)*(cw+gap)
		d.Rect(x, top, cw, h, &t.Card, &t.Hairline, 0.5)
		inner := pdf.NewBox(x, x+cw).Inset(gutter)
		d.PlaceFitted(inner, top+13, 7.5, t.Body, t.InkMuted, strings.ToUpper(c.Label))
		col := t.Ink
		if c.Color != nil {
			col = *c.Color
		}
		d.PlaceFitted(inner, top+27, 12, t.LabelB, col, c.Value)
	}
	d.SetY(top + h + 12)
}

// sectionTitle is a small caps heading above a table.
func sectionTitle(d *pdf.Doc, th Theme, label string) {
	d.Need(24)
	d.Space(2)
	d.Line(10.5, th.LabelB, th.Accent, label)
	d.Space(2)
}

// ---------------------------------------------------------------------------
// Profit & Loss — monthly columns
// ---------------------------------------------------------------------------

func buildProfitLoss(l *Ledger, t Theme, opts Options) *pdf.Doc {
	p := opts.Period
	if p.From == "" && p.To == "" {
		p = YearPeriod(yearOf(l.Now))
	}
	doc := newDoc(l, t, "Profit & Loss", p.Describe())
	masthead(doc, l, t, "Profit & Loss", p.Describe()+"  ·  "+basisLabel(l.Basis))

	// Only months with actual activity get a column: a full-year P&L that
	// printed twelve empty columns would bury the numbers that matter. If
	// more than six months are active, the six most recent are shown and the
	// rest roll into the Total column.
	all := l.Series(p)
	var series []MonthSeries
	for _, m := range all {
		if m.RevenueCents != 0 || m.ExpenseCents != 0 {
			series = append(series, m)
		}
	}
	if len(series) > 6 {
		series = series[len(series)-6:]
	}

	revTotal := l.RevenueIn(p)
	expTotal := l.ExpensesIn(p)
	net := revTotal - expTotal
	monthlyRev := revTotal
	if len(series) > 0 {
		monthlyRev = revTotal / int64(len(series))
	}

	summaryStrip(doc, t, []chip{
		{"Revenue", l.Money(revTotal), &t.Positive},
		{"Expenses", l.Money(expTotal), &t.Negative},
		{"Net profit", l.Money(net), &t.Ink},
		{"Avg / month", l.Money(monthlyRev), nil},
	})

	// One chart, and only when it earns its place: with a single active month a
	// trend line would restate one number, which the table already does better.
	if t.Charts && len(series) >= 3 {
		cats := make([]string, len(series))
		rev := make([]int64, len(series))
		exp := make([]int64, len(series))
		for i, m := range series {
			cats[i] = shortMonth(m.Month)
			rev[i] = m.RevenueCents
			exp[i] = m.ExpenseCents
		}
		drawLineChart(doc, t, ChartSpec{
			Categories: cats,
			Series: []ChartSeries{
				{Name: "Revenue", Values: rev},
				{Name: "Expenses", Values: exp},
			},
			Money:   l.Money,
			Divisor: 100,
		}, newGeometry(chartBase, 250), true)
		chartCaption(doc, t, trendCaption(series, l))
	}

	// Build monthly columns.
	cols := []pdf.Col{{Title: "Line", Width: 3.2, Align: pdf.AlignLeft}}
	for _, m := range series {
		cols = append(cols, pdf.Col{Title: MonthLabel(m.Month), Width: 1.35, Align: pdf.AlignRight})
	}
	cols = append(cols, pdf.Col{Title: "Total", Width: 1.6, Align: pdf.AlignRight})

	blank := func(n int) []pdf.Cell {
		cells := make([]pdf.Cell, n)
		return cells
	}

	sectionRow := func(label string) pdf.Row {
		c := blank(len(cols))
		c[0] = pdf.Cell{Text: label, Bold: true, Color: &t.Accent}
		return pdf.Row{Cells: c, Fill: &t.Sunk}
	}
	lineRow := func(label string, pick func(MonthSeries) int64, total int64) pdf.Row {
		c := blank(len(cols))
		c[0] = pdf.Cell{Text: label, Align: pdf.AlignLeft}
		c[0].Bold = false
		for i, m := range series {
			c[1+i] = pdf.Cell{Text: l.Money(pick(m)), Align: pdf.AlignRight}
		}
		c[len(c)-1] = pdf.Cell{Text: l.Money(total), Align: pdf.AlignRight}
		return pdf.Row{Cells: c}
	}

	var rows []pdf.Row
	rows = append(rows, sectionRow("REVENUE"))
	for _, kind := range []string{store.KindRetainer, store.KindDeposit, store.KindFinal, store.KindOther} {
		var total int64
		for _, inv := range l.Data.Invoices {
			if d, ok := l.RevenueDate(inv); ok && p.Contains(d) && inv.Kind == kind {
				total += inv.AmountCents
			}
		}
		if total == 0 {
			continue
		}
		k := kind
		rows = append(rows, lineRow(KindLabel(k), func(m MonthSeries) int64 {
			var t int64
			for _, inv := range l.Data.Invoices {
				if d, ok := l.RevenueDate(inv); ok && MonthKey(d) == m.Month && inv.Kind == k {
					t += inv.AmountCents
				}
			}
			return t
		}, total))
	}
	rows = append(rows, totalRow(t, len(cols), "Total revenue", series, revTotal, func(m MonthSeries) int64 { return m.RevenueCents }, l.Money))

	rows = append(rows, sectionRow("EXPENSES"))
	cats := l.ExpensesByCategoryIn(p)
	for _, c := range cats {
		cat := c.Category
		rows = append(rows, lineRow(cat, func(m MonthSeries) int64 {
			var t int64
			for _, e := range l.Data.Expenses {
				if MonthKey(e.Date) == m.Month && categoryOf(e) == cat {
					t += e.AmountCents
				}
			}
			return t
		}, c.Cents))
	}
	rows = append(rows, totalRow(t, len(cols), "Total expenses", series, expTotal, func(m MonthSeries) int64 { return m.ExpenseCents }, l.Money))

	rows = append(rows, sectionRow("RESULT"))
	rows = append(rows, totalRow(t, len(cols), "Net profit", series, net, func(m MonthSeries) int64 { return m.NetCents }, l.Money))
	if l.Basis == Accrual {
		tax := l.TaxCollected(p)
		if tax != 0 {
			c := blank(len(cols))
			c[0] = pdf.Cell{Text: "Sales tax collected (balance sheet)", Muted: true}
			c[len(c)-1] = pdf.Cell{Text: l.Money(tax), Align: pdf.AlignRight, Muted: true}
			rows = append(rows, pdf.Row{Cells: c, Muted: true})
		}
	}

	doc.Table(cols, rows, 8)

	doc.Space(14)
	margin := 0.0
	if revTotal > 0 {
		margin = float64(net) / float64(revTotal) * 100
	}
	doc.Paragraph(9, t.Italic, t.InkMuted,
		fmt.Sprintf("Net profit margin for the period is %.1f%%. Revenue is recognised %s.", margin, basisLong(l.Basis)))
	return doc
}

// totalRow builds a bold total row across the month columns.
func totalRow(th Theme, ncols int, label string, series []MonthSeries, total int64, pick func(MonthSeries) int64, money func(int64) string) pdf.Row {
	c := make([]pdf.Cell, ncols)
	c[0] = pdf.Cell{Text: label, Bold: true}
	for i, m := range series {
		c[1+i] = pdf.Cell{Text: money(pick(m)), Align: pdf.AlignRight, Bold: true}
	}
	c[ncols-1] = pdf.Cell{Text: money(total), Align: pdf.AlignRight, Bold: true}
	return pdf.Row{Cells: c, Bold: true, Fill: &th.Sunk}
}

// shortMonth turns 2025-03 into "Mar" for a dense axis.
// absCents returns the magnitude of an amount.
func absCents(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// sumCents totals a slice of amounts.
func sumCents(vals []int64) int64 {
	var t int64
	for _, v := range vals {
		t += v
	}
	return t
}

func shortMonth(key string) string {
	lbl := MonthLabel(key)
	if i := strings.IndexByte(lbl, ' '); i > 0 {
		return lbl[:i]
	}
	return lbl
}

// trendCaption states what the shape shows, in words the table cannot. It is
// derived from the data, never asserted, so it cannot be wrong.
func trendCaption(series []MonthSeries, l *Ledger) string {
	if len(series) < 3 {
		return ""
	}
	var peak int64
	var peakAt int
	var total int64
	for i, m := range series {
		total += m.RevenueCents
		if m.RevenueCents > peak {
			peak = m.RevenueCents
			peakAt = i
		}
	}
	if peak == 0 {
		return ""
	}
	parts := []string{fmt.Sprintf("Peak month was %s at %s.",
		MonthLabel(series[peakAt].Month), l.Money(peak))}

	// Compare the first and last months that actually earned something. The
	// final month of a period is often still in progress — or, as here, carries
	// an expense and no invoice yet — and calling that a decline would be a
	// claim the data does not support.
	var withRevenue []MonthSeries
	for _, m := range series {
		if m.RevenueCents > 0 {
			withRevenue = append(withRevenue, m)
		}
	}
	if len(withRevenue) >= 2 {
		firstRev := withRevenue[0]
		lastRev := withRevenue[len(withRevenue)-1]
		if lastRev.RevenueCents != firstRev.RevenueCents {
			dir := "up"
			if lastRev.RevenueCents < firstRev.RevenueCents {
				dir = "down"
			}
			parts = append(parts, fmt.Sprintf("Revenue is %s from %s in %s to %s in %s.",
				dir,
				l.Money(firstRev.RevenueCents), MonthLabel(firstRev.Month),
				l.Money(lastRev.RevenueCents), MonthLabel(lastRev.Month)))
		}
	}
	return strings.Join(parts, " ")
}

func categoryOf(e store.Expense) string {
	if e.Category == "" {
		return "Uncategorised"
	}
	return e.Category
}

// ---------------------------------------------------------------------------
// Income Statement — single period
// ---------------------------------------------------------------------------

func buildIncomeStatement(l *Ledger, t Theme, opts Options) *pdf.Doc {
	p := opts.Period
	if p.From == "" && p.To == "" {
		p = YearPeriod(yearOf(l.Now))
	}
	doc := newDoc(l, t, "Income Statement", p.Describe())
	masthead(doc, l, t, "Income Statement", p.Describe()+"  ·  "+basisLabel(l.Basis))

	rev := l.RevenueIn(p)
	exp := l.ExpensesIn(p)
	net := rev - exp
	summaryStrip(doc, t, []chip{
		{"Gross revenue", l.Money(rev), &t.Positive},
		{"Total expenses", l.Money(exp), &t.Negative},
		{"Net income", l.Money(net), &t.Ink},
	})

	cols := []pdf.Col{
		{Title: "Account", Width: 5, Align: pdf.AlignLeft},
		{Title: "Amount", Width: 2, Align: pdf.AlignRight},
		{Title: "% of revenue", Width: 1.5, Align: pdf.AlignRight},
	}
	pct := func(v int64) string {
		if rev == 0 {
			return "—"
		}
		return fmt.Sprintf("%.1f%%", float64(v)/float64(rev)*100)
	}

	var rows []pdf.Row
	rows = append(rows, pdf.Row{Cells: []pdf.Cell{
		{Text: "REVENUE", Bold: true, Color: &t.Accent}, {}, {},
	}})
	for _, kind := range []string{store.KindRetainer, store.KindDeposit, store.KindFinal, store.KindOther} {
		var t int64
		n := 0
		for _, inv := range l.Data.Invoices {
			if d, ok := l.RevenueDate(inv); ok && p.Contains(d) && inv.Kind == kind {
				t += inv.AmountCents
				n++
			}
		}
		if n == 0 {
			continue
		}
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{
			{Text: KindLabel(kind)},
			{Text: l.Money(t), Align: pdf.AlignRight},
			{Text: pct(t), Align: pdf.AlignRight, Muted: true},
		}})
	}
	rows = append(rows, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
		{Text: "Total revenue", Bold: true},
		{Text: l.Money(rev), Align: pdf.AlignRight, Bold: true},
		{Text: "100.0%", Align: pdf.AlignRight, Bold: true},
	}})

	rows = append(rows, pdf.Row{Cells: []pdf.Cell{{Text: "EXPENSES", Bold: true, Color: &t.Accent}, {}, {}}})
	for _, c := range l.ExpensesByCategoryIn(p) {
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{
			{Text: c.Category},
			{Text: l.Money(c.Cents), Align: pdf.AlignRight},
			{Text: pct(c.Cents), Align: pdf.AlignRight, Muted: true},
		}})
	}
	if len(l.ExpensesByCategoryIn(p)) == 0 {
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{{Text: "No expenses recorded", Muted: true}, {}, {}}})
	}
	rows = append(rows, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
		{Text: "Total expenses", Bold: true},
		{Text: l.Money(exp), Align: pdf.AlignRight, Bold: true},
		{Text: pct(exp), Align: pdf.AlignRight, Bold: true},
	}})

	rows = append(rows, pdf.Row{Cells: []pdf.Cell{{Text: ""}, {}, {}}})
	netColor := t.Positive
	if net < 0 {
		netColor = t.Negative
	}
	rows = append(rows, pdf.Row{Bold: true, Cells: []pdf.Cell{
		{Text: "NET INCOME", Bold: true, Color: &netColor},
		{Text: l.Money(net), Align: pdf.AlignRight, Bold: true, Color: &netColor},
		{Text: pct(net), Align: pdf.AlignRight, Bold: true, Color: &netColor},
	}})

	doc.Table(cols, rows, 9)

	doc.Space(16)
	doc.Line(9, t.LabelB, t.InkLight, "Notes")
	tax := l.TaxCollected(p)
	expTax := l.ExpenseTaxIn(p)
	doc.Paragraph(9, t.Body, t.InkMuted, fmt.Sprintf(
		"Sales tax collected on invoices during the period: %s. Tax paid on expenses: %s. "+
			"Both are balance-sheet items and are excluded from the revenue and expense figures above.",
		l.Money(tax), l.Money(expTax)))
	return doc
}

// ---------------------------------------------------------------------------
// Expense report
// ---------------------------------------------------------------------------

func buildExpenses(l *Ledger, t Theme, opts Options) *pdf.Doc {
	p := opts.Period
	if p.From == "" && p.To == "" {
		p = YearPeriod(yearOf(l.Now))
	}
	doc := newDoc(l, t, "Expense Report", p.Describe())
	masthead(doc, l, t, "Expense Report", p.Describe())

	var list []store.Expense
	for _, e := range l.Data.Expenses {
		if p.Contains(e.Date) {
			list = append(list, e)
		}
	}
	store.SortExpensesNewestFirst(list)

	var total, dedTotal, taxTotal int64
	for _, e := range list {
		total += e.AmountCents
		if e.Deductible {
			dedTotal += e.AmountCents
		}
		taxTotal += e.TaxCents
	}

	summaryStrip(doc, t, []chip{
		{"Total spent", l.Money(total), &t.Negative},
		{"Deductible", l.Money(dedTotal), &t.Positive},
		{"Tax paid", l.Money(taxTotal), nil},
		{"Entries", fmt.Sprintf("%d", len(list)), nil},
	})

	// Spend composition as proportions. A share split is easier to read as
	// lengths than as a column of percentages, so the chart leads the table.
	cats := l.ExpensesByCategoryIn(p)
	if t.Charts && len(cats) >= 3 && total > 0 {
		sectionTitle(doc, t, "WHERE THE MONEY WENT")
		names := make([]string, 0, len(cats))
		vals := make([]int64, 0, len(cats))
		for i, c := range cats {
			// Cap at six parts: beyond that the tail becomes noise, and the
			// table below carries the full breakdown anyway.
			if i >= 6 {
				break
			}
			names = append(names, c.Category)
			vals = append(vals, c.Cents)
		}
		DrawComposition(doc, t, ChartSpec{
			Categories: names,
			Series:     []ChartSeries{{Name: "Spend", Values: vals}},
			Money:      l.Money,
		})
		if len(cats) > 6 {
			chartCaption(doc, t, fmt.Sprintf("The six largest categories account for %s of %d total.",
				l.Money(sumCents(vals)), len(cats)))
		}
		doc.Space(10)
	}

	// Category summary — the accountant reads this, not the detail.
	sectionTitle(doc, t, "SUMMARY BY CATEGORY")
	catCols := []pdf.Col{
		{Title: "Category", Width: 4, Align: pdf.AlignLeft},
		{Title: "Entries", Width: 1, Align: pdf.AlignRight},
		{Title: "Share", Width: 1.1, Align: pdf.AlignRight},
		{Title: "Amount", Width: 1.7, Align: pdf.AlignRight},
	}
	var catRows []pdf.Row
	for _, c := range l.ExpensesByCategoryIn(p) {
		share := "—"
		if total > 0 {
			share = fmt.Sprintf("%.1f%%", float64(c.Cents)/float64(total)*100)
		}
		catRows = append(catRows, pdf.Row{Cells: []pdf.Cell{
			{Text: c.Category},
			{Text: fmt.Sprintf("%d", c.Count), Align: pdf.AlignRight, Muted: true},
			{Text: share, Align: pdf.AlignRight, Muted: true},
			{Text: l.Money(c.Cents), Align: pdf.AlignRight},
		}})
	}
	catRows = append(catRows, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
		{Text: "Total", Bold: true}, {}, {},
		{Text: l.Money(total), Align: pdf.AlignRight, Bold: true},
	}})
	doc.Table(catCols, catRows, 9)

	doc.Space(16)
	sectionTitle(doc, t, "ITEMISED EXPENSES")
	cols := []pdf.Col{
		{Title: "Date", Width: 1.15, Align: pdf.AlignLeft},
		{Title: "Vendor", Width: 2, Align: pdf.AlignLeft},
		{Title: "Description", Width: 3.1, Align: pdf.AlignLeft},
		{Title: "Category", Width: 1.9, Align: pdf.AlignLeft},
		{Title: "Amount", Width: 1.4, Align: pdf.AlignRight},
	}
	var rows []pdf.Row
	for _, e := range list {
		desc := e.Description
		if e.ClientID != "" {
			desc = strings.TrimSpace(desc + " · " + l.Data.ClientName(e.ClientID))
		}
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{
			{Text: Day(e.Date)},
			{Text: e.Vendor},
			{Text: desc},
			{Text: categoryOf(e), Muted: true},
			{Text: l.Money(e.AmountCents), Align: pdf.AlignRight},
		}})
	}
	if len(rows) == 0 {
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{{Text: "No expenses in this period", Muted: true}}})
	}
	rows = append(rows, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
		{Text: "Total", Bold: true}, {}, {}, {},
		{Text: l.Money(total), Align: pdf.AlignRight, Bold: true},
	}})
	doc.Table(cols, rows, 8)
	return doc
}

// ---------------------------------------------------------------------------
// Revenue by client
// ---------------------------------------------------------------------------

func buildRevenueByClient(l *Ledger, t Theme, opts Options) *pdf.Doc {
	p := opts.Period
	if p.From == "" && p.To == "" {
		p = YearPeriod(yearOf(l.Now))
	}
	doc := newDoc(l, t, "Revenue by Client", p.Describe())
	masthead(doc, l, t, "Revenue by Client", p.Describe())

	list := l.RevenueByClient(p)
	var invoiced, paid, outstanding int64
	for _, c := range list {
		invoiced += c.InvoicedCents
		paid += c.PaidCents
		outstanding += c.OutstandingCents
	}
	summaryStrip(doc, t, []chip{
		{"Invoiced", l.Money(invoiced), nil},
		{"Collected", l.Money(paid), &t.Positive},
		{"Outstanding", l.Money(outstanding), &t.Negative},
		{"Clients", fmt.Sprintf("%d", len(list)), nil},
	})

	cols := []pdf.Col{
		{Title: "Client", Width: 3.4, Align: pdf.AlignLeft},
		{Title: "Invoices", Width: 0.9, Align: pdf.AlignRight},
		{Title: "Invoiced", Width: 1.6, Align: pdf.AlignRight},
		{Title: "Collected", Width: 1.6, Align: pdf.AlignRight},
		{Title: "Outstanding", Width: 1.6, Align: pdf.AlignRight},
		{Title: "Share", Width: 1.0, Align: pdf.AlignRight},
	}
	var rows []pdf.Row
	for _, c := range list {
		share := "—"
		if invoiced > 0 {
			share = fmt.Sprintf("%.1f%%", float64(c.InvoicedCents)/float64(invoiced)*100)
		}
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{
			{Text: c.Name},
			{Text: fmt.Sprintf("%d", c.InvoiceCount), Align: pdf.AlignRight, Muted: true},
			{Text: l.Money(c.InvoicedCents), Align: pdf.AlignRight},
			{Text: l.Money(c.PaidCents), Align: pdf.AlignRight},
			{Text: l.Money(c.OutstandingCents), Align: pdf.AlignRight},
			{Text: share, Align: pdf.AlignRight, Muted: true},
		}})
	}
	if len(rows) == 0 {
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{{Text: "No invoices in this period", Muted: true}}})
	}
	rows = append(rows, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
		{Text: "Total", Bold: true}, {},
		{Text: l.Money(invoiced), Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(paid), Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(outstanding), Align: pdf.AlignRight, Bold: true},
		{Text: "100.0%", Align: pdf.AlignRight, Bold: true},
	}})
	doc.Table(cols, rows, 9)

	// Concentration note: one client over half the book is worth knowing.
	if len(list) > 0 && invoiced > 0 {
		top := list[0]
		pct := float64(top.InvoicedCents) / float64(invoiced) * 100
		if pct >= 50 && len(list) > 1 {
			doc.Space(14)
			doc.Paragraph(9, t.Italic, t.Negative, fmt.Sprintf(
				"Concentration risk: %s accounts for %.0f%% of invoiced revenue in this period.", top.Name, pct))
		}
	}
	return doc
}

// ---------------------------------------------------------------------------
// AR aging
// ---------------------------------------------------------------------------

func buildAging(l *Ledger, t Theme, opts Options) *pdf.Doc {
	asOf := opts.AsOf
	if asOf == "" {
		asOf = l.Now
	}
	doc := newDoc(l, t, "Accounts Receivable Aging", "as at "+Day(asOf))
	masthead(doc, l, t, "Accounts Receivable Aging", "as at "+Day(asOf))

	buckets := l.AgingBuckets(asOf)
	var total int64
	var cnt int
	for _, b := range buckets {
		total += b.Cents
		cnt += b.Count
	}
	overdue := l.Overdue()
	summaryStrip(doc, t, []chip{
		{"Total outstanding", l.Money(total), nil},
		{"Overdue", l.Money(overdue), &t.Negative},
		{"Open invoices", fmt.Sprintf("%d", cnt), nil},
	})

	cols := []pdf.Col{
		{Title: "Age", Width: 2, Align: pdf.AlignLeft},
		{Title: "Invoices", Width: 1, Align: pdf.AlignRight},
		{Title: "Share", Width: 1.1, Align: pdf.AlignRight},
		{Title: "Amount", Width: 1.8, Align: pdf.AlignRight},
	}
	var rows []pdf.Row
	for _, b := range buckets {
		share := "—"
		if total > 0 {
			share = fmt.Sprintf("%.1f%%", float64(b.Cents)/float64(total)*100)
		}
		color := t.InkLight
		if b.Label == "90+ days" && b.Cents > 0 {
			color = t.Negative
		}
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{
			{Text: b.Label, Color: &color},
			{Text: fmt.Sprintf("%d", b.Count), Align: pdf.AlignRight, Muted: true},
			{Text: share, Align: pdf.AlignRight, Muted: true},
			{Text: l.Money(b.Cents), Align: pdf.AlignRight},
		}})
	}
	rows = append(rows, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
		{Text: "Total outstanding", Bold: true}, {},
		{Text: "100.0%", Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(total), Align: pdf.AlignRight, Bold: true},
	}})
	doc.Table(cols, rows, 9)

	doc.Space(16)
	sectionTitle(doc, t, "OPEN INVOICE DETAIL")

	var open []store.Invoice
	for _, inv := range l.Data.Invoices {
		if inv.Status == store.InvSent {
			open = append(open, inv)
		}
	}
	sort.Slice(open, func(i, j int) bool { return open[i].DueOn < open[j].DueOn })

	dc := []pdf.Col{
		{Title: "Invoice", Width: 1.1, Align: pdf.AlignLeft},
		{Title: "Client", Width: 2.6, Align: pdf.AlignLeft},
		{Title: "Issued", Width: 1.15, Align: pdf.AlignLeft},
		{Title: "Due", Width: 1.15, Align: pdf.AlignLeft},
		{Title: "Days late", Width: 0.95, Align: pdf.AlignRight},
		{Title: "Amount", Width: 1.4, Align: pdf.AlignRight},
	}
	var dr []pdf.Row
	for _, inv := range open {
		due := inv.DueOn
		if due == "" {
			due = inv.IssuedOn
		}
		days := DaysBetween(due, asOf)
		daysTxt := "—"
		color := t.InkLight
		if days > 0 {
			daysTxt = fmt.Sprintf("%d", days)
			if days > 30 {
				color = t.Negative
			}
		}
		dr = append(dr, pdf.Row{Cells: []pdf.Cell{
			{Text: inv.Number},
			{Text: l.Data.ClientName(inv.ClientID)},
			{Text: Day(inv.IssuedOn), Muted: true},
			{Text: Day(due), Muted: true},
			{Text: daysTxt, Align: pdf.AlignRight, Color: &color},
			{Text: l.Money(inv.Total()), Align: pdf.AlignRight},
		}})
	}
	if len(dr) == 0 {
		dr = append(dr, pdf.Row{Cells: []pdf.Cell{{Text: "Nothing outstanding. Every issued invoice is paid", Muted: true}}})
	}
	doc.Table(dc, dr, 8.5)
	return doc
}

// ---------------------------------------------------------------------------
// Tax summary
// ---------------------------------------------------------------------------

func buildTax(l *Ledger, t Theme, opts Options) *pdf.Doc {
	p := opts.Period
	if p.From == "" && p.To == "" {
		p = YearPeriod(yearOf(l.Now))
	}
	doc := newDoc(l, t, "Tax Summary", p.Describe())
	masthead(doc, l, t, "Tax Summary", p.Describe())

	rev := l.RevenueIn(p)
	collected := l.TaxCollected(p)
	expTax := l.ExpenseTaxIn(p)
	netTax := collected - expTax
	deductible := l.DeductibleIn(p)
	expenses := l.ExpensesIn(p)
	netProfit := rev - expenses
	incomeRate := l.Data.Settings.IncomeTaxRatePct
	projected := int64(0)
	if incomeRate > 0 {
		projected = int64(float64(netProfit) * incomeRate / 100)
	}

	summaryStrip(doc, t, []chip{
		{"Sales tax collected", l.Money(collected), &t.Negative},
		{"Tax on expenses", l.Money(expTax), &t.Positive},
		{"Net tax due", l.Money(netTax), nil},
	})

	cols := []pdf.Col{
		{Title: "Item", Width: 4, Align: pdf.AlignLeft},
		{Title: "Amount", Width: 1.8, Align: pdf.AlignRight},
	}
	rows := []pdf.Row{
		{Cells: []pdf.Cell{{Text: "SALES TAX", Bold: true, Color: &t.Accent}, {}}},
		pdf.R("Net revenue subject to tax", l.Money(rev)),
		pdf.R("Sales tax collected on invoices", l.Money(collected)),
		{Cells: []pdf.Cell{{Text: "INPUT TAX", Bold: true, Color: &t.Accent}, {}}},
		pdf.R("Tax paid on expenses (reclaimable)", l.Money(expTax)),
		{Cells: []pdf.Cell{{Text: ""}, {}}},
		{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
			{Text: "Net sales tax position", Bold: true},
			{Text: l.Money(netTax), Align: pdf.AlignRight, Bold: true},
		}},
	}
	doc.Table(cols, rows, 9)

	doc.Space(16)
	sectionTitle(doc, t, "INCOME TAX ESTIMATE")
	rows2 := []pdf.Row{
		pdf.R("Gross revenue", l.Money(rev)),
		pdf.R("Deductible expenses", l.Money(deductible)),
		pdf.R("Total expenses", l.Money(expenses)),
		{Cells: []pdf.Cell{{Text: "Taxable profit", Bold: true}, {Text: l.Money(netProfit), Align: pdf.AlignRight, Bold: true}}, Bold: true},
	}
	if incomeRate > 0 {
		rows2 = append(rows2, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
			{Text: fmt.Sprintf("Estimated income tax at %s", FmtPct(incomeRate)), Bold: true},
			{Text: l.Money(projected), Align: pdf.AlignRight, Bold: true},
		}})
	}
	doc.Table(cols, rows2, 9)

	doc.Space(14)
	doc.Paragraph(8.5, t.Italic, t.InkMuted,
		"This statement is a bookkeeping aid, not a filed return. Rates come from Settings and are applied to "+
			"the figures recorded in this ledger; your accountant's treatment of allowances, depreciation and "+
			"jurisdiction-specific rules will differ.")
	return doc
}

// ---------------------------------------------------------------------------
// Cash flow
// ---------------------------------------------------------------------------

func buildCashFlow(l *Ledger, t Theme, opts Options) *pdf.Doc {
	p := opts.Period
	if p.From == "" && p.To == "" {
		p = YearPeriod(yearOf(l.Now))
	}
	doc := newDoc(l, t, "Cash Flow Statement", p.Describe())
	masthead(doc, l, t, "Cash Flow Statement", p.Describe())

	// Cash basis: only money actually received.
	series := l.Series(p)
	var in, out, net int64
	for _, m := range series {
		for _, inv := range l.Data.Invoices {
			if inv.Status == store.InvPaid && MonthKey(inv.PaidOn) == m.Month {
				in += inv.Total()
			}
		}
		out += m.ExpenseCents
	}
	net = in - out

	summaryStrip(doc, t, []chip{
		{"Cash in", l.Money(in), &t.Positive},
		{"Cash out", l.Money(out), &t.Negative},
		{"Net cash", l.Money(net), &t.Ink},
	})

	// The running balance is the one figure in this statement that a table
	// shows badly and a line shows instantly — so it earns a chart.
	if t.Charts && len(series) >= 3 {
		cats := make([]string, len(series))
		run := make([]int64, len(series))
		var acc int64
		for i, m := range series {
			cats[i] = shortMonth(m.Month)
			var mi int64
			for _, inv := range l.Data.Invoices {
				if inv.Status == store.InvPaid && MonthKey(inv.PaidOn) == m.Month {
					mi += inv.Total()
				}
			}
			acc += mi - m.ExpenseCents
			run[i] = acc
		}
		DrawTrendLine(doc, t, ChartSpec{
			Categories: cats,
			Series:     []ChartSeries{{Name: "Running cash", Values: run}},
			Money:      l.Money,
			Unit:       l.Symbol,
			Divisor:    100,
		})
		lastIn := run[len(run)-1]
		verb := "ends"
		if lastIn >= 0 {
			verb = "ends ahead by"
		} else {
			verb = "ends behind by"
		}
		chartCaption(doc, t, fmt.Sprintf("Cumulative cash movement %s %s over the period.",
			verb, l.Money(absCents(lastIn))))
		doc.Space(10)
	}

	cols := []pdf.Col{
		{Title: "Month", Width: 1.6, Align: pdf.AlignLeft},
		{Title: "Cash in", Width: 1.5, Align: pdf.AlignRight},
		{Title: "Cash out", Width: 1.5, Align: pdf.AlignRight},
		{Title: "Net", Width: 1.5, Align: pdf.AlignRight},
		{Title: "Running", Width: 1.6, Align: pdf.AlignRight},
	}
	var rows []pdf.Row
	var running int64
	for _, m := range series {
		var mi int64
		for _, inv := range l.Data.Invoices {
			if inv.Status == store.InvPaid && MonthKey(inv.PaidOn) == m.Month {
				mi += inv.Total()
			}
		}
		mo := m.ExpenseCents
		running += mi - mo
		color := t.InkLight
		if running < 0 {
			color = t.Negative
		}
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{
			{Text: m.Label},
			{Text: l.Money(mi), Align: pdf.AlignRight},
			{Text: l.Money(mo), Align: pdf.AlignRight},
			{Text: l.Money(mi - mo), Align: pdf.AlignRight},
			{Text: l.Money(running), Align: pdf.AlignRight, Color: &color},
		}})
	}
	rows = append(rows, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
		{Text: "Total", Bold: true},
		{Text: l.Money(in), Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(out), Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(net), Align: pdf.AlignRight, Bold: true},
		{Text: "", Align: pdf.AlignRight},
	}})
	doc.Table(cols, rows, 9)

	doc.Space(14)
	doc.Paragraph(9, t.Body, t.InkMuted,
		"Cash in counts only invoices marked paid, on the date payment was recorded. Expenses count on the date "+
			"they were incurred. Opening balance is not tracked, so the running column shows movement within the period.")
	return doc
}

// ---------------------------------------------------------------------------
// Retainer schedule
// ---------------------------------------------------------------------------

func buildRetainers(l *Ledger, t Theme, _ Options) *pdf.Doc {
	doc := newDoc(l, t, "Retainer Schedule", "as at "+Day(l.Now))
	masthead(doc, l, t, "Retainer Schedule", "as at "+Day(l.Now))

	active := 0
	idle := 0
	for _, r := range l.Data.Retainers {
		if r.Active {
			active++
		} else {
			idle++
		}
	}
	summaryStrip(doc, t, []chip{
		{"Monthly recurring", l.Money(l.MRR()), &t.Positive},
		{"Annualised", l.Money(l.ARR()), &t.Positive},
		{"Active", fmt.Sprintf("%d", active), nil},
		{"Ended", fmt.Sprintf("%d", idle), nil},
	})

	cols := []pdf.Col{
		{Title: "Client", Width: 2.4, Align: pdf.AlignLeft},
		{Title: "Retainer", Width: 2.4, Align: pdf.AlignLeft},
		{Title: "Monthly", Width: 1.3, Align: pdf.AlignRight},
		{Title: "Started", Width: 1.15, Align: pdf.AlignLeft},
		{Title: "Ended", Width: 1.15, Align: pdf.AlignLeft},
		{Title: "Status", Width: 1.0, Align: pdf.AlignLeft},
	}
	var rows []pdf.Row
	retainers := append([]store.Retainer(nil), l.Data.Retainers...)
	sort.Slice(retainers, func(i, j int) bool {
		if retainers[i].Active != retainers[j].Active {
			return retainers[i].Active
		}
		return retainers[i].Name < retainers[j].Name
	})
	for _, r := range retainers {
		status := "Active"
		color := t.Positive
		ended := "—"
		if !r.Active {
			status = "Ended"
			color = t.InkMuted
			if r.EndedOn != "" {
				ended = Day(r.EndedOn)
			}
		}
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{
			{Text: l.Data.ClientName(r.ClientID)},
			{Text: r.Name},
			{Text: l.Money(r.AmountCents), Align: pdf.AlignRight},
			{Text: Day(r.StartDate), Muted: true},
			{Text: ended, Muted: true},
			{Text: status, Color: &color},
		}})
	}
	if len(rows) == 0 {
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{{Text: "No retainers yet", Muted: true}}})
	} else {
		rows = append(rows, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
			{Text: "Active monthly total", Bold: true}, {},
			{Text: l.Money(l.MRR()), Align: pdf.AlignRight, Bold: true}, {}, {}, {},
		}})
	}
	doc.Table(cols, rows, 9)
	return doc
}

// ---------------------------------------------------------------------------
// Project profitability
// ---------------------------------------------------------------------------

// buildProjectProfitability shows each job's revenue against its *direct* cost.
//
// The framing matters: this is contribution margin, not fully-loaded profit.
// Overhead is reported underneath, attributed to nobody. Spreading rent and
// subscriptions across projects on some basis would look more precise and be
// less true, and an agency owner needs the number they can act on.
func buildProjectProfitability(l *Ledger, t Theme, opts Options) *pdf.Doc {
	p := opts.Period
	label := "all time"
	if p.From != "" || p.To != "" {
		label = p.Describe()
	}
	doc := newDoc(l, t, "Project Profitability", label)
	masthead(doc, l, t, "Project Profitability", label)

	rows := l.ProjectProfits(p)

	var fee, rev, cost, profit int64
	_ = fee
	var best, worst *ProjectProfit
	for i := range rows {
		r := &rows[i]
		fee += r.FeeCents
		rev += r.RevenueCents
		cost += r.CostCents
		profit += r.ProfitCents
		if r.RevenueCents > 0 {
			if best == nil || r.MarginPct > best.MarginPct {
				best = r
			}
			if worst == nil || r.MarginPct < worst.MarginPct {
				worst = r
			}
		}
	}
	overhead := l.UnattributedCostIn(p)
	margin := 0.0
	if rev > 0 {
		margin = float64(profit) / float64(rev) * 100
	}

	summaryStrip(doc, t, []chip{
		{"Invoiced", l.Money(rev), &t.Positive},
		{"Direct cost", l.Money(cost), &t.Negative},
		{"Contribution", l.Money(profit), &t.Ink},
		{"Margin", fmt.Sprintf("%.1f%%", margin), nil},
	})

	// Show the rate columns only when somebody has actually logged time —
	// an empty rate column is noise, and a rate derived from no hours is a
	// fiction.
	anyTime := false
	for _, r := range rows {
		if r.Minutes > 0 {
			anyTime = true
			break
		}
	}

	cols := []pdf.Col{
		{Title: "Project", Width: 2.2, Align: pdf.AlignLeft},
		{Title: "Client", Width: 1.5, Align: pdf.AlignLeft},
		{Title: "Invoiced", Width: 1.1, Align: pdf.AlignRight},
		{Title: "Cost", Width: 0.9, Align: pdf.AlignRight},
		{Title: "Profit", Width: 1.1, Align: pdf.AlignRight},
		{Title: "Margin", Width: 0.85, Align: pdf.AlignRight},
	}
	if anyTime {
		cols = append(cols,
			pdf.Col{Title: "Hours", Width: 0.75, Align: pdf.AlignRight},
			pdf.Col{Title: "Rate / h", Width: 0.95, Align: pdf.AlignRight},
		)
	}

	var trs []pdf.Row
	for _, r := range rows {
		marginText := "—"
		color := t.InkLight
		if r.RevenueCents > 0 {
			marginText = fmt.Sprintf("%.1f%%", r.MarginPct)
			if r.MarginPct < 0 {
				color = t.Negative
			} else if r.MarginPct >= 40 {
				color = t.Positive
			}
		}
		profitColor := t.InkLight
		if r.ProfitCents < 0 {
			profitColor = t.Negative
		}
		cells := []pdf.Cell{
			{Text: r.Name},
			{Text: r.ClientName, Muted: true},
			{Text: l.Money(r.RevenueCents), Align: pdf.AlignRight},
			{Text: l.Money(r.CostCents), Align: pdf.AlignRight},
			{Text: l.Money(r.ProfitCents), Align: pdf.AlignRight, Color: &profitColor},
			{Text: marginText, Align: pdf.AlignRight, Color: &color},
		}
		if anyTime {
			rateText := "—"
			rateColor := t.InkLight
			if r.Minutes > 0 && r.EffectiveRate > 0 {
				rateText = l.Money(r.EffectiveRate)
				// Red when the job paid under the studio's target rate.
				if r.TargetRate > 0 && r.EffectiveRate < r.TargetRate {
					rateColor = t.Negative
				} else if r.TargetRate > 0 {
					rateColor = t.Positive
				}
			}
			cells = append(cells,
				pdf.Cell{Text: FormatMinutes(r.Minutes), Align: pdf.AlignRight, Muted: true},
				pdf.Cell{Text: rateText, Align: pdf.AlignRight, Color: &rateColor},
			)
		}
		trs = append(trs, pdf.Row{Cells: cells})
	}
	if len(trs) == 0 {
		trs = append(trs, pdf.Row{Cells: []pdf.Cell{{Text: "No projects recorded", Muted: true}}})
	}
	totalCells := []pdf.Cell{
		{Text: "Total", Bold: true}, {},
		{Text: l.Money(rev), Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(cost), Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(profit), Align: pdf.AlignRight, Bold: true},
		{Text: fmt.Sprintf("%.1f%%", margin), Align: pdf.AlignRight, Bold: true},
	}
	if anyTime {
		totalMinutes := 0
		for _, r := range rows {
			totalMinutes += r.Minutes
		}
		blended := "—"
		if totalMinutes > 0 && rev > 0 {
			blended = l.Money(rev * 60 / int64(totalMinutes))
		}
		totalCells = append(totalCells,
			pdf.Cell{Text: FormatMinutes(totalMinutes), Align: pdf.AlignRight, Bold: true},
			pdf.Cell{Text: blended, Align: pdf.AlignRight, Bold: true},
		)
	}
	trs = append(trs, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: totalCells})
	doc.Table(cols, trs, t.TableSize)

	// Overhead sits underneath, attributed to nobody on purpose.
	if overhead != 0 {
		doc.Space(12)
		sectionTitle(doc, t, "OVERHEAD NOT ATTRIBUTED TO A PROJECT")
		oc := []pdf.Col{
			{Title: "Item", Width: 4, Align: pdf.AlignLeft},
			{Title: "Amount", Width: 1.6, Align: pdf.AlignRight},
		}
		doc.Table(oc, []pdf.Row{
			pdf.R("Unattributed expenses in period", l.Money(overhead)),
			{Cells: []pdf.Cell{
				{Text: "Contribution after overhead", Bold: true},
				{Text: l.Money(profit - overhead), Align: pdf.AlignRight, Bold: true},
			}, Bold: true, Fill: &t.Sunk},
		}, t.TableSize)
	}

	// The rate finding is the whole point of logging time: a job can show a
	// healthy margin and still have paid badly per hour.
	if anyTime {
		var worstRate *ProjectProfit
		for i := range rows {
			r := &rows[i]
			if r.Minutes > 0 && r.EffectiveRate > 0 && r.TargetRate > 0 && r.EffectiveRate < r.TargetRate {
				if worstRate == nil || r.EffectiveRate < worstRate.EffectiveRate {
					worstRate = r
				}
			}
		}
		if worstRate != nil {
			doc.Space(10)
			shortfall := worstRate.TargetRate - worstRate.EffectiveRate
			doc.Paragraph(t.BodySize, t.Body, t.Negative, fmt.Sprintf(
				"%s paid %s per hour across %s of logged time, %s under the %s target. "+
					"%s more at the target rate would have covered the gap.",
				worstRate.Name,
				l.Money(worstRate.EffectiveRate),
				FormatMinutes(worstRate.Minutes),
				l.Money(shortfall),
				l.Money(worstRate.TargetRate),
				l.Money(shortfall*int64(worstRate.Minutes)/60)))
		}
	}

	// Findings, stated only when the data supports them.
	doc.Space(12)
	if best != nil && worst != nil && best.ProjectID != worst.ProjectID {
		if worst.MarginPct < 0 {
			doc.Paragraph(t.BodySize, t.Body, t.Negative, fmt.Sprintf(
				"%s lost %s on %s invoiced. It is being subsidised by the rest of the book.",
				worst.Name, l.Money(absCents(worst.ProfitCents)), l.Money(worst.RevenueCents)))
		} else {
			doc.Paragraph(t.BodySize, t.Body, t.InkMuted, fmt.Sprintf(
				"%s returned a %.1f%% margin against %s for %s.",
				best.Name, best.MarginPct, fmt.Sprintf("%.1f%%", worst.MarginPct), worst.Name))
		}
		doc.Space(6)
	}
	note := "Margin is contribution: invoiced revenue less costs recorded directly against the project. " +
		"Overhead is excluded rather than allocated, so these figures compare jobs to each other " +
		"honestly. They are not a substitute for the profit and loss statement."
	if anyTime {
		note += " Rate per hour is invoiced revenue divided by logged time, so it falls as more " +
			"hours are entered against a fixed fee."
	}
	doc.Paragraph(t.BodySize, t.Italic, t.InkMuted, note)
	return doc
}

// ---------------------------------------------------------------------------
// Cash forecast
// ---------------------------------------------------------------------------

// buildForecast projects the next six months from committed income only.
//
// The design constraint is honesty: a forecast is easy to make optimistic and
// hard to make trustworthy. So it counts two inflows (retainers that will
// actually bill, and invoices already issued and owed), one outflow measured
// from the studio's own recurring spend, and it says all of that in print.
// Pipeline is named as upside and explicitly excluded from the totals.
func buildForecast(l *Ledger, t Theme, opts Options) *pdf.Doc {
	const horizon = 6
	f := l.ForecastMonths(l.Now, horizon)

	doc := newDoc(l, t, "Cash Forecast", fmt.Sprintf("Next %d months from %s", horizon, Day(l.Now)))
	masthead(doc, l, t, "Cash Forecast", fmt.Sprintf("Next %d months from %s", horizon, Day(l.Now)))

	summaryStrip(doc, t, []chip{
		{"Retainers / mo", l.Money(f.MRRCents), &t.Positive},
		{"Costs / mo", l.Money(f.RecurringCostCents), &t.Negative},
		{"Owed", l.Money(f.ReceivableCents), nil},
		{"Net, 6 months", l.Money(f.TotalNet), &t.Ink},
	})

	// The one chart this statement earns: the cumulative position. A forecast is
	// a shape over time, and whether it dips below zero is the question.
	if t.Charts && len(f.Months) >= 3 {
		cats := make([]string, len(f.Months))
		run := make([]int64, len(f.Months))
		for i, m := range f.Months {
			cats[i] = shortMonth(m.Month)
			run[i] = m.CumulativeCents
		}
		DrawTrendLine(doc, t, ChartSpec{
			Categories: cats,
			Series:     []ChartSeries{{Name: "Cumulative position", Values: run}},
			Money:      l.Money,
			Unit:       l.Symbol,
			Divisor:    100,
		})
		if f.FirstNegativeMonth != "" {
			chartCaption(doc, t, fmt.Sprintf(
				"On current commitments the position turns negative in %s. That is the month to act in, not the month to notice.",
				MonthLabel(f.FirstNegativeMonth)))
		} else {
			chartCaption(doc, t, fmt.Sprintf(
				"Committed income covers committed cost in every month of the horizon, ending %s ahead.",
				l.Money(f.TotalNet)))
		}
		doc.Space(10)
	}

	cols := []pdf.Col{
		{Title: "Month", Width: 1.5, Align: pdf.AlignLeft},
		{Title: "Retainers", Width: 1.3, Align: pdf.AlignRight},
		{Title: "Owed", Width: 1.2, Align: pdf.AlignRight},
		{Title: "Costs", Width: 1.15, Align: pdf.AlignRight},
		{Title: "Net", Width: 1.2, Align: pdf.AlignRight},
		{Title: "Cumulative", Width: 1.4, Align: pdf.AlignRight},
	}

	var rows []pdf.Row
	for _, m := range f.Months {
		netColor := t.InkLight
		if m.NetCents < 0 {
			netColor = t.Negative
		}
		cumColor := t.InkLight
		if m.CumulativeCents < 0 {
			cumColor = t.Negative
		}
		label := m.Label
		if m.Index == 0 {
			label += " (now)"
		}
		rows = append(rows, pdf.Row{Cells: []pdf.Cell{
			{Text: label},
			{Text: l.Money(m.RetainerCents), Align: pdf.AlignRight},
			{Text: l.Money(m.ReceivableCents), Align: pdf.AlignRight, Muted: true},
			{Text: l.Money(m.CostCents), Align: pdf.AlignRight, Muted: true},
			{Text: l.Money(m.NetCents), Align: pdf.AlignRight, Color: &netColor},
			{Text: l.Money(m.CumulativeCents), Align: pdf.AlignRight, Color: &cumColor, Bold: true},
		}})
	}
	rows = append(rows, pdf.Row{Bold: true, Fill: &t.Sunk, Cells: []pdf.Cell{
		{Text: "Total", Bold: true},
		{Text: l.Money(f.TotalRetainer), Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(f.ReceivableCents), Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(f.TotalCost), Align: pdf.AlignRight, Bold: true},
		{Text: l.Money(f.TotalNet), Align: pdf.AlignRight, Bold: true},
		{Text: "", Align: pdf.AlignRight},
	}})
	doc.Table(cols, rows, t.TableSize)

	// What the model counts, and what it refuses to count.
	doc.Space(14)
	sectionTitle(doc, t, "WHAT THIS FORECAST ASSUMES")
	assumptionRows := []pdf.Row{
		pdf.R("Retainers counted", fmt.Sprintf("%s / month from %d active retainers", l.Money(f.MRRCents), l.activeRetainerCount())),
		pdf.R("Invoices owed counted", l.Money(f.ReceivableCents)),
		pdf.R("Costs counted", fmt.Sprintf("%s / month from %d months of recurring spend", l.Money(f.RecurringCostCents), f.CostBasisMonths)),
		{Cells: []pdf.Cell{
			{Text: "Project pipeline (named, not counted)", Color: &t.InkMuted},
			{Text: l.Money(f.PipelineCents), Align: pdf.AlignRight, Color: &t.InkMuted},
		}},
	}
	assumeCols := []pdf.Col{
		{Title: "Assumption", Width: 4, Align: pdf.AlignLeft},
		{Title: "Amount", Width: 1.8, Align: pdf.AlignRight},
	}
	doc.Table(assumeCols, assumptionRows, t.BodySize)

	// The judgement, in words.
	doc.Space(12)
	if f.FirstNegativeMonth != "" {
		doc.Paragraph(t.BodySize, t.Body, t.Negative, fmt.Sprintf(
			"On committed work alone this forecast turns negative in %s. %s of pipeline would cover it, "+
				"but pipeline is not contractual, so it is not counted here.",
			MonthLabel(f.FirstNegativeMonth), l.Money(f.PipelineCents)))
	} else if f.TotalNet > 0 {
		doc.Paragraph(t.BodySize, t.Body, t.InkMuted, fmt.Sprintf(
			"Committed retainers cover committed costs for the whole horizon, ending %s ahead over %d months. "+
				"New project work would add to this; it is not needed to stay positive.",
			l.Money(f.TotalNet), horizon))
	}
	doc.Space(6)
	doc.Paragraph(t.BodySize, t.Italic, t.InkMuted,
		"This is a projection of commitments, not a prediction of sales. It counts only retainers that will "+
			"actually bill and invoices already issued, against costs measured from recent recurring spend. "+
			"One-off costs, tax and drawings are not included.")
	return doc
}

// activeRetainerCount is a small helper for the assumptions table.
func (l *Ledger) activeRetainerCount() int {
	n := 0
	for _, r := range l.Data.Retainers {
		if r.Active {
			n++
		}
	}
	return n
}

// ---------------------------------------------------------------------------
// Business insights
// ---------------------------------------------------------------------------

// buildInsights prints the observations as questions. This is deliberately not
// advice: the app has the books, not the context, and it says so.
func buildInsights(l *Ledger, t Theme, opts Options) *pdf.Doc {
	p := opts.Period
	if p.From == "" && p.To == "" {
		p = YearPeriod(yearOf(l.Now))
	}
	ins := l.Insights(p)

	doc := newDoc(l, t, "Business Insights", p.Describe())
	masthead(doc, l, t, "Business Insights", p.Describe())

	n := 0
	if ins.Concentration != nil {
		n++
	}
	n += len(ins.StaleRetainers) + len(ins.MarginDrain)

	summaryStrip(doc, t, []chip{
		{"Largest client", concentrationText(ins, l.Money), nil},
		{"Eroding retainers", fmt.Sprintf("%d", len(ins.StaleRetainers)), nil},
		{"Under-target jobs", fmt.Sprintf("%d", len(ins.MarginDrain)), nil},
		{"Questions", fmt.Sprintf("%d", n), &t.Ink},
	})

	doc.Space(8)

	sections := []struct {
		title string
		rows  []string
	}{
		{"CLIENT CONCENTRATION", concentrationLines(ins, l.Money)},
		{"RETAINERS LOSING GROUND", retainerLines(ins, l.Money)},
		{"JOBS BELOW TARGET RATE", marginLines(ins, l.Money)},
	}

	any := false
	for _, sec := range sections {
		if len(sec.rows) == 0 {
			continue
		}
		any = true
		sectionTitle(doc, t, sec.title)
		for _, line := range sec.rows {
			for _, wrapped := range dWrap(doc, t, line) {
				doc.Line(t.BodySize, t.Body, t.InkLight, wrapped)
			}
			doc.Space(5)
		}
		doc.Space(6)
	}

	if !any {
		doc.Line(t.BodySize, t.Body, t.InkMuted,
			"Nothing to flag from the books in this period. No single client dominates, "+
				"no retainer has run unchanged long enough to question, and no job with logged hours "+
				"fell under its target rate.")
		doc.Space(10)
	}

	sectionTitle(doc, t, "HOW TO READ THIS")
	doc.Paragraph(t.BodySize, t.Italic, t.InkMuted,
		fmt.Sprintf("These are prompts, not conclusions. Concentration uses a %.0f%% threshold on invoiced "+
			"revenue, stated so you can judge it against your own business. A retainer is flagged only when "+
			"its price has been frozen for at least %d months *and* the studio's recurring costs have moved "+
			"at least %.0f%% since that price was set. Age alone is not evidence of loss. Erosion is an "+
			"estimate from those two recorded figures, not an assertion about what you should charge. "+
			"A below-target rate is invoiced revenue divided by logged hours; it moves as hours are entered.",
			concentrationThresholdPct, staleMinMonths, staleMinCostMovePct))
	return doc
}

func concentrationText(ins Insights, money func(int64) string) string {
	if ins.Concentration == nil {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", ins.Concentration.SharePct)
}

func concentrationLines(ins Insights, money func(int64) string) []string {
	c := ins.Concentration
	if c == nil {
		return nil
	}
	return []string{fmt.Sprintf(
		"%s accounts for %.0f%% of invoiced revenue in this period: %s of %s across %d clients. "+
			"The threshold used here is %.0f%%. Is that a dependence you are comfortable with?",
		c.Name, c.SharePct, money(c.Cents), money(c.TotalCents), c.ClientCount, c.ThresholdPct)}
}

func retainerLines(ins Insights, money func(int64) string) []string {
	out := make([]string, 0, len(ins.StaleRetainers))
	for _, r := range ins.StaleRetainers {
		gap := r.SuggestedCents - r.AmountCents
		source := "the price in force at the start"
		if r.Proven {
			source = "the last recorded price change"
		}
		out = append(out, fmt.Sprintf(
			"%s. %s at %s since %s (%s), while recurring costs moved %+.0f%%. "+
				"That has cost roughly %s a month in real terms; restoring it means %s, to %s. Worth a conversation?",
			r.ClientName, r.Name, money(r.AmountCents), Day(r.Since), source,
			r.CostChangePct, money(r.ErosionCents), money(gap), money(r.SuggestedCents)))
	}
	return out
}

func marginLines(ins Insights, money func(int64) string) []string {
	out := make([]string, 0, len(ins.MarginDrain))
	for _, m := range ins.MarginDrain {
		out = append(out, fmt.Sprintf(
			"%s paid %s/hour against a %s target across %s, about %s below what the target would have earned. "+
				"Price the next one like this, or scope it differently?",
			m.Name, money(m.EffectiveRate), money(m.TargetRate), FormatMinutes(m.Minutes), money(m.Shortfall)))
	}
	return out
}

// dWrap is a thin adapter so the insights page can wrap a line into the
// document's own face without reaching into the PDF package.
func dWrap(d *pdf.Doc, t Theme, s string) []string {
	return d.Wrap(s, t.BodySize, t.Body, d.Width())
}

// ---------------------------------------------------------------------------
// Invoice document
// ---------------------------------------------------------------------------

func buildInvoice(l *Ledger, t Theme, opts Options) ([]byte, error) {
	inv, ok := l.Data.Invoice(opts.InvoiceID)
	if !ok {
		return nil, fmt.Errorf("invoice %q not found", opts.InvoiceID)
	}
	s := l.Data.Settings
	return InvoicePDF(l, t, inv, s), nil
}

// InvoicePDF renders a single invoice as a sendable document.
func InvoicePDF(l *Ledger, t Theme, inv store.Invoice, s store.Settings) []byte {
	doc := pdf.New(pdf.Options{
		Title:       "Invoice " + inv.Number,
		Author:      s.BusinessName,
		Subject:     "Invoice " + inv.Number,
		FooterLeft:  s.BusinessName + " · Invoice " + inv.Number,
		FooterColor: t.InkMuted,
		RuleColor:   t.Hairline,
	})
	// The invoice is its own document, so it must opt into the theme too —
	// otherwise a Kami invoice would print on white with classic tables.
	doc.SetPageFill(t.Paper)
	doc.SetTableStyle(t.Table)
	ml, _, _, _ := doc.Margins()
	w := doc.Width()

	name := s.BusinessName
	if name == "" {
		name = "My Agency"
	}

	top := doc.Y()
	var y float64

	if t.Editorial {
		// Editorial invoice: a tracked "INVOICE" eyebrow over the number, and
		// the issuer set in the display serif.
		y = top + 8
		doc.TextAt(ml, y, 8, t.Label, t.Accent, t.Eyebrow("Invoice"))
		doc.TextAt(ml, y+24, 22, t.Display, t.Ink, doc.Truncate(name, 22, t.Display, w*0.52))
		y += 38
		ident := nonEmpty([]string{s.Address, s.Email, s.Phone, s.Website, s.TaxID})
		for _, line := range ident {
			doc.TextAt(ml, y, 8.5, t.Body, t.InkMuted, doc.Truncate(line, 8.5, t.Body, w*0.5))
			y += 11
		}
		doc.TextRight(ml+w, top+12, 15, t.DisplayB, t.Ink, inv.Number)
	} else {
		// Classic: issuer block left, title block right.
		doc.TextAt(ml, top+16, 20, t.LabelB, t.Ink, name)
		ident := nonEmpty([]string{s.Address, s.Email, s.Phone, s.Website, s.TaxID})
		y = top + 30
		for _, line := range ident {
			doc.TextAt(ml, y, 8.5, t.Body, t.InkMuted, doc.Truncate(line, 8.5, t.Body, w*0.45))
			y += 11
		}
		doc.TextRight(ml+w, top+16, 24, t.LabelB, t.Accent, "INVOICE")
		doc.TextRight(ml+w, top+30, 10, t.LabelB, t.Ink, inv.Number)
		y = maxF(y, top+30)
	}
	statusColor := t.InkMuted
	if inv.Status == store.InvPaid {
		statusColor = t.Positive
	} else if inv.Status == store.InvSent {
		statusColor = t.Negative
	}
	statusY := top + 43
	if t.Editorial {
		statusY = top + 30
	}
	doc.TextRight(ml+w, statusY, 9, t.Body, statusColor, strings.ToUpper(StatusLabel(inv.Status)))

	doc.SetY(maxF(y, statusY+9) + 6)
	doc.HRule(ml, ml+w, doc.Y(), t.Hairline, 0.8)
	doc.Space(14)

	// Bill-to and dates, two columns.
	y0 := doc.Y()
	doc.TextAt(ml, y0+8, 7.5, t.Label, t.InkMuted, t.Eyebrow("Bill to"))
	client, _ := l.Data.Client(inv.ClientID)
	cy := y0 + 21
	billLines := nonEmpty([]string{
		firstNonEmpty(client.Company, client.Name),
		client.Address,
		client.Email,
		client.TaxID,
	})
	if len(billLines) == 0 {
		billLines = []string{"—"}
	}
	for _, line := range billLines {
		doc.TextAt(ml, cy, 9, t.Body, t.InkLight, doc.Truncate(line, 9, t.Body, w*0.45))
		cy += 12
	}

	rx := ml + w - 150
	doc.TextAt(rx, y0+8, 7.5, t.Label, t.InkMuted, t.Eyebrow("Details"))
	meta := [][2]string{
		{"Issued", Day(inv.IssuedOn)},
		{"Due", Day(inv.DueOn)},
	}
	if inv.Period != "" {
		meta = append(meta, [2]string{"Period", MonthLabel(inv.Period)})
	}
	if inv.PaidOn != "" {
		meta = append(meta, [2]string{"Paid", Day(inv.PaidOn)})
	}
	my := y0 + 21
	for _, kv := range meta {
		doc.TextAt(rx, my, 9, t.Body, t.InkMuted, kv[0])
		doc.TextRight(ml+w, my, 9, t.Body, t.InkLight, kv[1])
		my += 12
	}

	doc.SetY(maxF(cy, my) + 12)

	// Line items.
	cols := []pdf.Col{
		{Title: "Description", Width: 5, Align: pdf.AlignLeft},
		{Title: "Amount", Width: 1.8, Align: pdf.AlignRight},
	}
	desc := inv.Description
	if desc == "" {
		desc = KindLabel(inv.Kind)
	}
	rows := []pdf.Row{
		{Cells: []pdf.Cell{{Text: desc}, {Text: l.Money(inv.AmountCents), Align: pdf.AlignRight}}},
	}
	doc.Table(cols, rows, 9.5)

	// Totals block, right aligned.
	doc.Space(10)
	boxW := 210.0
	bx := ml + w - boxW
	by := doc.Y()
	boxH := 40.0
	if inv.TaxCents != 0 {
		boxH = 54
	}
	if !t.Editorial {
		doc.Rect(bx, by, boxW, boxH, &t.Card, &t.Hairline, 0.6)
	}
	// The label column and the figure column are two boxes, so their inner
	// edges come from one place instead of being re-derived per call.
	inner := pdf.NewBox(bx, bx+boxW).Inset(10)
	doc.PlaceLeft(inner, by+15, 9, t.Body, t.InkMuted, "Subtotal")
	doc.PlaceRight(inner, by+15, 9, t.Body, t.InkLight, l.Money(inv.AmountCents))
	off := 26.0
	if inv.TaxCents != 0 {
		doc.PlaceLeft(inner, by+off, 9, t.Body, t.InkMuted, "Tax")
		doc.PlaceRight(inner, by+off, 9, t.Body, t.InkLight, l.Money(inv.TaxCents))
		off += 14
	}
	doc.Rule(inner, by+off-6, t.Hairline, 0.5)
	doc.PlaceLeft(inner, by+off+7, 10, t.LabelB, t.Ink, "Total due")
	doc.PlaceRight(inner, by+off+7, 11, t.LabelB, t.Ink, l.Money(inv.Total()))

	doc.SetY(by + boxH + 18)

	// Payment terms and notes.
	if inv.Notes != "" {
		doc.TextAt(ml, doc.Y()+8, 7.5, t.Label, t.InkMuted, t.Eyebrow("Notes"))
		doc.SetY(doc.Y() + 14)
		doc.Paragraph(8.5, t.Body, t.InkLight, inv.Notes)
		doc.Space(6)
	}
	if s.PaymentTermsDays > 0 && inv.Status != store.InvPaid {
		doc.Paragraph(8.5, t.Italic, t.InkMuted, fmt.Sprintf(
			"Payment is due within %d days of the issue date. Thank you for your business.",
			s.PaymentTermsDays))
	}
	if inv.Status == store.InvPaid {
		doc.Space(8)
		paid := "PAID"
		if inv.Method != "" {
			paid += " · " + inv.Method
		}
		if inv.PaidOn != "" {
			paid += " on " + Day(inv.PaidOn)
		}
		doc.TextAt(ml, doc.Y()+10, 11, t.LabelB, t.Positive, paid)
	}

	b, err := doc.Bytes()
	if err != nil {
		return nil
	}
	return b
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func basisLabel(b Basis) string {
	if b == Cash {
		return "Cash basis"
	}
	return "Accrual basis"
}

func basisLong(b Basis) string {
	if b == Cash {
		return "on a cash basis (when payment was received)"
	}
	return "on an accrual basis (when an invoice was issued)"
}

func yearOf(date string) int {
	if t, ok := ParseDate(date); ok {
		return t.Year()
	}
	return 2025
}
