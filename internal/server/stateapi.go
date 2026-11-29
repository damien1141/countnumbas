package server

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"countnumbas/internal/reports"
	"countnumbas/internal/store"
)

// today returns the local date as YYYY-MM-DD, the format every date field on
// the wire uses.
func today() string { return time.Now().Format("2006-01-02") }

// ---------------------------------------------------------------------------
// State
// ---------------------------------------------------------------------------

// stateResponse is the whole ledger plus derived views, in the shape the UI
// wants: everything on one screen refresh, sorted for display.
type stateResponse struct {
	Settings  store.Settings    `json:"settings"`
	Clients   []clientView      `json:"clients"`
	Projects  []projectView     `json:"projects"`
	Retainers []retainerView    `json:"retainers"`
	Invoices  []invoiceView     `json:"invoices"`
	Expenses  []store.Expense   `json:"expenses"`
	Time      []store.TimeEntry `json:"time"`
	Today     string            `json:"today"`
}

// clientView adds the roll-up numbers a client row shows.
type clientView struct {
	store.Client
	ProjectCount     int   `json:"projectCount"`
	ActiveRetainers  int   `json:"activeRetainers"`
	MRRCents         int64 `json:"mrrCents"`
	InvoicedCents    int64 `json:"invoicedCents"`
	PaidCents        int64 `json:"paidCents"`
	OutstandingCents int64 `json:"outstandingCents"`
}

// projectView adds billing progress to a project.
type projectView struct {
	store.Project
	BilledCents int64 `json:"billedCents"`
	PaidCents   int64 `json:"paidCents"`
	DepositSent bool  `json:"depositSent"`
	FinalSent   bool  `json:"finalSent"`
	// CostCents is the direct cost attributed to this project; ProfitCents is
	// billed minus cost. Both are contribution figures — overhead is excluded.
	CostCents   int64   `json:"costCents"`
	ProfitCents int64   `json:"profitCents"`
	MarginPct   float64 `json:"marginPct"`
	// Logged time and what the job actually paid per hour.
	Minutes       int   `json:"minutes"`
	EffectiveRate int64 `json:"effectiveRateCents"`
	TargetRate    int64 `json:"targetRateCents"`
}

// retainerView adds the client name for display.
type retainerView struct {
	store.Retainer
	ClientName      string `json:"clientName"`
	MonthlyLabel    string `json:"monthlyLabel"`
	BilledThisMonth bool   `json:"billedThisMonth"`
}

// invoiceView adds client and project names plus the gross total.
type invoiceView struct {
	store.Invoice
	ClientName  string `json:"clientName"`
	ProjectName string `json:"projectName"`
	TotalCents  int64  `json:"totalCents"`
	Overdue     bool   `json:"overdue"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	writeJSON(w, http.StatusOK, buildState(d, today()))
}

func buildState(d store.Data, now string) stateResponse {
	l := reports.NewLedger(d, reports.Accrual, now)

	// Per-client roll-ups.
	invoiced := map[string]int64{}
	paid := map[string]int64{}
	outstanding := map[string]int64{}
	for _, inv := range d.Invoices {
		if inv.Status == store.InvVoid || inv.Status == store.InvDraft {
			continue
		}
		invoiced[inv.ClientID] += inv.AmountCents
		if inv.Status == store.InvPaid {
			paid[inv.ClientID] += inv.AmountCents
		} else {
			outstanding[inv.ClientID] += inv.Total()
		}
	}
	projCount := map[string]int{}
	for _, p := range d.Projects {
		projCount[p.ClientID]++
	}
	mrrByClient := map[string]int64{}
	activeByClient := map[string]int{}
	for _, rt := range d.Retainers {
		if rt.Active {
			mrrByClient[rt.ClientID] += rt.AmountCents
			activeByClient[rt.ClientID]++
		}
	}

	clients := make([]clientView, 0, len(d.Clients))
	for _, c := range d.Clients {
		clients = append(clients, clientView{
			Client:           c,
			ProjectCount:     projCount[c.ID],
			ActiveRetainers:  activeByClient[c.ID],
			MRRCents:         mrrByClient[c.ID],
			InvoicedCents:    invoiced[c.ID],
			PaidCents:        paid[c.ID],
			OutstandingCents: outstanding[c.ID],
		})
	}
	sort.SliceStable(clients, func(i, j int) bool {
		if clients[i].Archived != clients[j].Archived {
			return !clients[i].Archived
		}
		return strings.ToLower(displayName(clients[i].Client)) < strings.ToLower(displayName(clients[j].Client))
	})

	projByName := map[string]bool{}
	for _, inv := range d.Invoices {
		if inv.ProjectID == "" || inv.Status == store.InvVoid {
			continue
		}
		if inv.Kind == store.KindDeposit {
			projByName[inv.ProjectID+"|dep"] = true
		}
		if inv.Kind == store.KindFinal {
			projByName[inv.ProjectID+"|fin"] = true
		}
	}
	projects := make([]projectView, 0, len(d.Projects))
	for _, p := range d.Projects {
		billed := l.ProjectBilled(p.ID)
		cost := l.ProjectCost(p.ID)
		pv := projectView{
			Project:       p,
			BilledCents:   billed,
			PaidCents:     l.ProjectPaid(p.ID),
			DepositSent:   projByName[p.ID+"|dep"],
			FinalSent:     projByName[p.ID+"|fin"],
			CostCents:     cost,
			ProfitCents:   billed - cost,
			Minutes:       l.ProjectMinutes(p.ID),
			EffectiveRate: l.EffectiveRateCents(p.ID),
			TargetRate:    l.RateFor(p.ID),
		}
		if billed > 0 {
			pv.MarginPct = float64(billed-cost) / float64(billed) * 100
		}
		projects = append(projects, pv)
	}
	sort.SliceStable(projects, func(i, j int) bool {
		if projects[i].Status != projects[j].Status {
			return statusRank(projects[i].Status) < statusRank(projects[j].Status)
		}
		return projects[i].StartDate > projects[j].StartDate
	})

	thisMonth := now[:7]
	billedThisMonth := map[string]bool{}
	for _, inv := range d.Invoices {
		if inv.Kind == store.KindRetainer && inv.Period == thisMonth && inv.Status != store.InvVoid {
			billedThisMonth[inv.RetainerID] = true
		}
	}
	retainers := make([]retainerView, 0, len(d.Retainers))
	for _, rt := range d.Retainers {
		retainers = append(retainers, retainerView{
			Retainer:        rt,
			ClientName:      d.ClientName(rt.ClientID),
			MonthlyLabel:    reports.Fmt(rt.AmountCents, d.Settings.Currency),
			BilledThisMonth: billedThisMonth[rt.ID],
		})
	}
	sort.SliceStable(retainers, func(i, j int) bool {
		if retainers[i].Active != retainers[j].Active {
			return retainers[i].Active
		}
		return retainers[i].AmountCents > retainers[j].AmountCents
	})

	invoices := make([]invoiceView, 0, len(d.Invoices))
	for _, inv := range d.Invoices {
		pname := ""
		if p, ok := d.Project(inv.ProjectID); ok {
			pname = p.Name
		}
		due := inv.DueOn
		if due == "" {
			due = inv.IssuedOn
		}
		invoices = append(invoices, invoiceView{
			Invoice:     inv,
			ClientName:  d.ClientName(inv.ClientID),
			ProjectName: pname,
			TotalCents:  inv.Total(),
			Overdue:     inv.Status == store.InvSent && due < now,
		})
	}
	sort.SliceStable(invoices, func(i, j int) bool {
		if invoices[i].IssuedOn != invoices[j].IssuedOn {
			return invoices[i].IssuedOn > invoices[j].IssuedOn
		}
		return invoices[i].Number > invoices[j].Number
	})

	timeEntries := append([]store.TimeEntry(nil), d.Time...)
	sort.SliceStable(timeEntries, func(i, j int) bool {
		if timeEntries[i].Date != timeEntries[j].Date {
			return timeEntries[i].Date > timeEntries[j].Date
		}
		return timeEntries[i].ID > timeEntries[j].ID
	})
	if timeEntries == nil {
		timeEntries = []store.TimeEntry{}
	}

	expenses := append([]store.Expense(nil), d.Expenses...)
	store.SortExpensesNewestFirst(expenses)
	if expenses == nil {
		expenses = []store.Expense{}
	}
	if clients == nil {
		clients = []clientView{}
	}
	if projects == nil {
		projects = []projectView{}
	}
	if retainers == nil {
		retainers = []retainerView{}
	}
	if invoices == nil {
		invoices = []invoiceView{}
	}

	return stateResponse{
		Settings:  d.Settings,
		Clients:   clients,
		Projects:  projects,
		Retainers: retainers,
		Invoices:  invoices,
		Expenses:  expenses,
		Time:      timeEntries,
		Today:     now,
	}
}

func statusRank(s string) int {
	switch s {
	case store.StatusActive:
		return 0
	case store.StatusLead:
		return 1
	case store.StatusCompleted:
		return 2
	default:
		return 3
	}
}

func displayName(c store.Client) string {
	if c.Company != "" {
		return c.Company
	}
	return c.Name
}

// ---------------------------------------------------------------------------
// Dashboard
// ---------------------------------------------------------------------------

// dashboardResponse is what the home screen renders: headline figures, the
// monthly series, and the short lists that need attention.
type dashboardResponse struct {
	Currency       string                  `json:"currency"`
	MRRCents       int64                   `json:"mrrCents"`
	ARRCents       int64                   `json:"arrCents"`
	MonthRevenue   int64                   `json:"monthRevenueCents"`
	YearRevenue    int64                   `json:"yearRevenueCents"`
	MonthExpenses  int64                   `json:"monthExpenseCents"`
	YearExpenses   int64                   `json:"yearExpenseCents"`
	MonthNet       int64                   `json:"monthNetCents"`
	YearNet        int64                   `json:"yearNetCents"`
	Outstanding    int64                   `json:"outstandingCents"`
	Overdue        int64                   `json:"overdueCents"`
	Pipeline       int64                   `json:"pipelineCents"`
	ActiveClients  int                     `json:"activeClients"`
	OpenInvoices   int                     `json:"openInvoices"`
	Series         []reports.MonthSeries   `json:"series"`
	RecentInvoices []invoiceView           `json:"recentInvoices"`
	TopClients     []reports.ClientRevenue `json:"topClients"`
	// ClientFocus is a one-line reading of the client book, derived from the
	// same revenue figures shown in the card so the two cannot disagree.
	ClientFocus     reports.ClientFocus `json:"clientFocus"`
	ActiveRetainers []retainerView      `json:"activeRetainers"`
	ProjectedTax    int64               `json:"projectedTaxCents"`
	// Forecast is the six-month committed-cash projection, surfaced on the
	// dashboard because it is worth seeing without opening a report.
	Forecast reports.Forecast `json:"forecast"`
	// Insights are the questions worth asking about the current books.
	Insights reports.Insights `json:"insights"`
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	now := today()
	l := reports.NewLedger(d, reports.Accrual, now)

	month := reports.MonthPeriod(now[:7])
	year := reports.YearPeriod(time.Now().Year())

	// A trailing 12 months of series drives the chart.
	from := time.Now().AddDate(0, -11, 0).Format("2006-01") + "-01"
	seriesPeriod := reports.Period{From: from, To: now}

	state := buildState(d, now)
	recent := state.Invoices
	if len(recent) > 6 {
		recent = recent[:6]
	}

	openCount := 0
	for _, inv := range d.Invoices {
		if inv.Status == store.InvSent {
			openCount++
		}
	}
	activeClients := 0
	for _, c := range d.Clients {
		if !c.Archived {
			activeClients++
		}
	}

	var earlyRetainers []retainerView
	for _, rt := range state.Retainers {
		if rt.Active && len(earlyRetainers) < 4 {
			earlyRetainers = append(earlyRetainers, rt)
		}
	}

	topClients := l.RevenueByClient(year)
	if len(topClients) > 5 {
		topClients = topClients[:5]
	}

	projectedTax := int64(0)
	if rate := d.Settings.IncomeTaxRatePct; rate > 0 {
		projectedTax = int64(float64(l.RevenueIn(year)-l.ExpensesIn(year)) * rate / 100)
	}

	writeJSON(w, http.StatusOK, dashboardResponse{
		Currency:        d.Settings.Currency,
		MRRCents:        l.MRR(),
		ARRCents:        l.ARR(),
		MonthRevenue:    l.RevenueIn(month),
		YearRevenue:     l.RevenueIn(year),
		MonthExpenses:   l.ExpensesIn(month),
		YearExpenses:    l.ExpensesIn(year),
		MonthNet:        l.RevenueIn(month) - l.ExpensesIn(month),
		YearNet:         l.RevenueIn(year) - l.ExpensesIn(year),
		Outstanding:     l.Outstanding(),
		Overdue:         l.Overdue(),
		Pipeline:        l.PipelineValue(),
		ActiveClients:   activeClients,
		OpenInvoices:    openCount,
		Series:          l.Series(seriesPeriod),
		RecentInvoices:  recent,
		TopClients:      topClients,
		ClientFocus:     reports.ClientFocusOf(topClients, d.Settings.Currency),
		ActiveRetainers: earlyRetainers,
		ProjectedTax:    projectedTax,
		Forecast:        l.ForecastMonths(now, 6),
		Insights:        l.Insights(year),
	})
}

// ---------------------------------------------------------------------------
// Settings
// ---------------------------------------------------------------------------

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	var set store.Settings
	s.store.Read(func(d *store.Data) { set = d.Settings })
	writeJSON(w, http.StatusOK, set)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in store.Settings
	if !decodeJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.BusinessName) == "" {
		in.BusinessName = "My Agency"
	}
	if in.Currency == "" {
		in.Currency = "$"
	}
	if in.CurrencyCode == "" {
		in.CurrencyCode = "USD"
	}
	if in.FiscalYearStart < 1 || in.FiscalYearStart > 12 {
		in.FiscalYearStart = 1
	}
	if in.PaymentTermsDays < 0 {
		in.PaymentTermsDays = 0
	}
	if in.TaxRatePct < 0 || in.TaxRatePct > 100 {
		in.TaxRatePct = 0
	}
	if in.IncomeTaxRatePct < 0 || in.IncomeTaxRatePct > 100 {
		in.IncomeTaxRatePct = 0
	}
	in.TaxRatePct = math.Round(in.TaxRatePct*100) / 100
	in.IncomeTaxRatePct = math.Round(in.IncomeTaxRatePct*100) / 100
	if len(in.Categories) == 0 {
		in.Categories = store.DefaultCategories
	}
	// Clean categories: trim, drop blanks, dedupe, keep order.
	seen := map[string]bool{}
	var cats []string
	for _, c := range in.Categories {
		c = strings.TrimSpace(c)
		if c == "" || seen[strings.ToLower(c)] {
			continue
		}
		seen[strings.ToLower(c)] = true
		cats = append(cats, c)
	}
	in.Categories = cats
	if in.Theme != "dark" {
		in.Theme = "light"
	}
	if in.HourlyRateCents < 0 {
		in.HourlyRateCents = 0
	}
	// Only two looks exist; anything else falls back to the plain default so a
	// stray value can never break export.
	if in.PDFStyle != "kami" {
		in.PDFStyle = "classic"
	}

	err := s.store.Write(func(d *store.Data) error {
		d.Settings = in
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, in)
}

// ---------------------------------------------------------------------------
// Clients
// ---------------------------------------------------------------------------

func (s *Server) handleListClients(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	writeJSON(w, http.StatusOK, buildState(d, today()).Clients)
}

type clientInput struct {
	Name     string   `json:"name"`
	Company  string   `json:"company"`
	Email    string   `json:"email"`
	Phone    string   `json:"phone"`
	Address  string   `json:"address"`
	TaxID    string   `json:"taxId"`
	Notes    string   `json:"notes"`
	Tags     []string `json:"tags"`
	Archived bool     `json:"archived"`
}

func (in clientInput) validate() error {
	if strings.TrimSpace(in.Name) == "" && strings.TrimSpace(in.Company) == "" {
		return fmt.Errorf("give the client a name or a company")
	}
	return nil
}

func (s *Server) handleCreateClient(w http.ResponseWriter, r *http.Request) {
	var in clientInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	c := store.Client{
		ID:        store.NewID("cli"),
		Name:      in.Name,
		Company:   in.Company,
		Email:     in.Email,
		Phone:     in.Phone,
		Address:   in.Address,
		TaxID:     in.TaxID,
		Notes:     in.Notes,
		Tags:      cleanTags(in.Tags),
		Archived:  in.Archived,
		CreatedAt: time.Now(),
	}
	c.Normalize()
	if err := s.store.Write(func(d *store.Data) error {
		d.Clients = append(d.Clients, c)
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateClient(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in clientInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var out store.Client
	err := s.store.Write(func(d *store.Data) error {
		for i := range d.Clients {
			if d.Clients[i].ID != id {
				continue
			}
			d.Clients[i].Name = strings.TrimSpace(in.Name)
			d.Clients[i].Company = strings.TrimSpace(in.Company)
			d.Clients[i].Email = strings.TrimSpace(in.Email)
			d.Clients[i].Phone = in.Phone
			d.Clients[i].Address = in.Address
			d.Clients[i].TaxID = in.TaxID
			d.Clients[i].Notes = in.Notes
			d.Clients[i].Tags = cleanTags(in.Tags)
			d.Clients[i].Archived = in.Archived
			out = d.Clients[i]
			return nil
		}
		return store.ErrNotFound
	})
	if err != nil {
		status, msg := errStatus(err)
		writeErr(w, status, msg)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteClient(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Write(func(d *store.Data) error {
		// Refuse to orphan financial records: deleting a client with history
		// would silently empty the reports. Archive instead.
		for _, inv := range d.Invoices {
			if inv.ClientID == id {
				return fmt.Errorf("this client has invoices; archive them instead, or delete the invoices first")
			}
		}
		for _, e := range d.Expenses {
			if e.ClientID == id {
				return fmt.Errorf("this client is referenced by an expense")
			}
		}
		for i := range d.Clients {
			if d.Clients[i].ID == id {
				d.Clients = append(d.Clients[:i], d.Clients[i+1:]...)
				// Drop their projects and retainers too — those have no
				// meaning without the client.
				var projs []store.Project
				for _, p := range d.Projects {
					if p.ClientID != id {
						projs = append(projs, p)
					}
				}
				d.Projects = projs
				var rets []store.Retainer
				for _, rt := range d.Retainers {
					if rt.ClientID != id {
						rets = append(rets, rt)
					}
				}
				d.Retainers = rets
				return nil
			}
		}
		return store.ErrNotFound
	})
	if err != nil {
		status, msg := errStatus(err)
		writeErr(w, status, msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func cleanTags(tags []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		out = append(out, t)
	}
	return out
}
