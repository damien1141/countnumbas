package server

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"countnumbas/internal/reports"
	"countnumbas/internal/store"
)

// ---------------------------------------------------------------------------
// Projects
// ---------------------------------------------------------------------------

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	writeJSON(w, http.StatusOK, buildState(d, today()).Projects)
}

type projectInput struct {
	ClientID    string `json:"clientId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"priceCents"`
	RateCents   int64  `json:"rateCents"`
	Status      string `json:"status"`
	StartDate   string `json:"startDate"`
	EndDate     string `json:"endDate"`
	Notes       string `json:"notes"`
}

func (in *projectInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.ClientID == "" {
		return fmt.Errorf("choose a client for this project")
	}
	if in.Name == "" {
		return fmt.Errorf("give the project a name")
	}
	if in.PriceCents < 0 {
		return fmt.Errorf("price cannot be negative")
	}
	if in.RateCents < 0 {
		return fmt.Errorf("rate cannot be negative")
	}
	switch in.Status {
	case store.StatusLead, store.StatusActive, store.StatusCompleted, store.StatusCancelled:
	case "":
		in.Status = store.StatusActive
	default:
		return fmt.Errorf("unknown project status %q", in.Status)
	}
	if in.StartDate == "" {
		in.StartDate = today()
	}
	return nil
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var in projectInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	p := store.Project{
		ID:          store.NewID("prj"),
		ClientID:    in.ClientID,
		Name:        in.Name,
		Description: in.Description,
		PriceCents:  in.PriceCents,
		RateCents:   in.RateCents,
		Status:      in.Status,
		StartDate:   in.StartDate,
		EndDate:     in.EndDate,
		Notes:       in.Notes,
		CreatedAt:   time.Now(),
	}
	err := s.store.Write(func(d *store.Data) error {
		if _, ok := d.Client(in.ClientID); !ok {
			return fmt.Errorf("that client no longer exists")
		}
		store.AppendProjectPrice(&p, p.PriceCents, p.StartDate, "initial")
		d.Projects = append(d.Projects, p)
		return nil
	})
	if err != nil {
		status, msg := errStatus(err)
		writeErr(w, status, msg)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in projectInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var out store.Project
	err := s.store.Write(func(d *store.Data) error {
		if _, ok := d.Client(in.ClientID); !ok {
			return fmt.Errorf("that client no longer exists")
		}
		for i := range d.Projects {
			if d.Projects[i].ID != id {
				continue
			}
			d.Projects[i].ClientID = in.ClientID
			d.Projects[i].Name = in.Name
			d.Projects[i].Description = in.Description
			store.AppendProjectPrice(&d.Projects[i], in.PriceCents, today(), "fee changed")
			d.Projects[i].RateCents = in.RateCents
			d.Projects[i].Status = in.Status
			d.Projects[i].StartDate = in.StartDate
			d.Projects[i].EndDate = in.EndDate
			d.Projects[i].Notes = in.Notes
			out = d.Projects[i]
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

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Write(func(d *store.Data) error {
		for _, inv := range d.Invoices {
			if inv.ProjectID == id && inv.Status != store.InvVoid {
				return fmt.Errorf("this project has live invoices; void or delete them first")
			}
		}
		for i := range d.Projects {
			if d.Projects[i].ID == id {
				d.Projects = append(d.Projects[:i], d.Projects[i+1:]...)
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

// billRequest asks the server to raise the deposit or the final invoice for a
// project — the half-on-start / half-on-completion flow, one click each.
type billRequest struct {
	Part string `json:"part"` // "deposit" | "final"
}

func (s *Server) handleBillProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req billRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	kind := store.KindDeposit
	if req.Part == "final" {
		kind = store.KindFinal
	} else if req.Part != "deposit" {
		writeErr(w, http.StatusBadRequest, `part must be "deposit" or "final"`)
		return
	}

	var created store.Invoice
	err := s.store.Write(func(d *store.Data) error {
		p, ok := d.Project(id)
		if !ok {
			return store.ErrNotFound
		}
		// Refuse a duplicate: the deposit is billed once, the balance once.
		for _, inv := range d.Invoices {
			if inv.ProjectID == id && inv.Kind == kind && inv.Status != store.InvVoid {
				return fmt.Errorf("the %s for this project is already invoiced (%s)", kind, inv.Number)
			}
		}
		half := p.PriceCents / 2
		amount := half
		label := "Deposit: 50% of project fee"
		if kind == store.KindFinal {
			// The balance is the remainder, so a price with an odd number of
			// cents never loses a penny to rounding twice.
			amount = p.PriceCents - half
			label = "Balance: final 50% of project fee"
		}
		termsDays := d.Settings.PaymentTermsDays
		issue := time.Now()
		tax := int64(float64(amount) * d.Settings.TaxRatePct / 100)
		d.Counters.Invoice++
		inv := store.Invoice{
			ID:          store.NewID("inv"),
			Number:      fmt.Sprintf("%s-%04d", prefixOf(d.Settings.InvoicePrefix), d.Counters.Invoice),
			ClientID:    p.ClientID,
			ProjectID:   p.ID,
			Kind:        kind,
			Description: label + ", " + p.Name,
			AmountCents: amount,
			TaxCents:    tax,
			Status:      store.InvSent,
			IssuedOn:    issue.Format("2006-01-02"),
			DueOn:       issue.AddDate(0, 0, termsDays).Format("2006-01-02"),
			CreatedAt:   time.Now(),
		}
		d.Invoices = append(d.Invoices, inv)
		// Completing the balance marks the project done — that is what the
		// button means in the workflow.
		if kind == store.KindFinal {
			for i := range d.Projects {
				if d.Projects[i].ID == p.ID && d.Projects[i].Status != store.StatusCancelled {
					d.Projects[i].Status = store.StatusCompleted
					if d.Projects[i].EndDate == "" {
						d.Projects[i].EndDate = issue.Format("2006-01-02")
					}
				}
			}
		}
		created = inv
		return nil
	})
	if err != nil {
		status, msg := errStatus(err)
		writeErr(w, status, msg)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func prefixOf(p string) string {
	if strings.TrimSpace(p) == "" {
		return "INV"
	}
	return p
}

// ---------------------------------------------------------------------------
// Retainers
// ---------------------------------------------------------------------------

func (s *Server) handleListRetainers(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	writeJSON(w, http.StatusOK, buildState(d, today()).Retainers)
}

type retainerInput struct {
	ClientID    string `json:"clientId"`
	Name        string `json:"name"`
	AmountCents int64  `json:"amountCents"`
	Active      bool   `json:"active"`
	StartDate   string `json:"startDate"`
	EndedOn     string `json:"endedOn"`
	BillDay     int    `json:"billDay"`
	Notes       string `json:"notes"`
}

func (in *retainerInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.ClientID == "" {
		return fmt.Errorf("choose a client for this retainer")
	}
	if in.Name == "" {
		return fmt.Errorf("give the retainer a name")
	}
	if in.AmountCents <= 0 {
		return fmt.Errorf("the monthly amount must be greater than zero")
	}
	if in.StartDate == "" {
		in.StartDate = today()
	}
	if in.BillDay < 1 || in.BillDay > 28 {
		in.BillDay = 1
	}
	// Switching a retainer off without a date would leave the schedule
	// ambiguous; stamp today so the history reads correctly.
	if !in.Active && in.EndedOn == "" {
		in.EndedOn = today()
	}
	if in.Active {
		in.EndedOn = ""
	}
	return nil
}

func (s *Server) handleCreateRetainer(w http.ResponseWriter, r *http.Request) {
	var in retainerInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	rt := store.Retainer{
		ID:          store.NewID("ret"),
		ClientID:    in.ClientID,
		Name:        in.Name,
		AmountCents: in.AmountCents,
		Active:      in.Active,
		StartDate:   in.StartDate,
		EndedOn:     in.EndedOn,
		BillDay:     in.BillDay,
		Notes:       in.Notes,
		CreatedAt:   time.Now(),
	}
	err := s.store.Write(func(d *store.Data) error {
		if _, ok := d.Client(in.ClientID); !ok {
			return fmt.Errorf("that client no longer exists")
		}
		store.AppendRetainerPrice(&rt, rt.AmountCents, rt.StartDate, "initial")
		d.Retainers = append(d.Retainers, rt)
		return nil
	})
	if err != nil {
		status, msg := errStatus(err)
		writeErr(w, status, msg)
		return
	}
	writeJSON(w, http.StatusCreated, rt)
}

func (s *Server) handleUpdateRetainer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in retainerInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var out store.Retainer
	err := s.store.Write(func(d *store.Data) error {
		for i := range d.Retainers {
			if d.Retainers[i].ID != id {
				continue
			}
			d.Retainers[i].ClientID = in.ClientID
			d.Retainers[i].Name = in.Name
			store.AppendRetainerPrice(&d.Retainers[i], in.AmountCents, today(), "price changed")
			d.Retainers[i].Active = in.Active
			d.Retainers[i].StartDate = in.StartDate
			d.Retainers[i].EndedOn = in.EndedOn
			d.Retainers[i].BillDay = in.BillDay
			d.Retainers[i].Notes = in.Notes
			out = d.Retainers[i]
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

func (s *Server) handleDeleteRetainer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Write(func(d *store.Data) error {
		for _, inv := range d.Invoices {
			if inv.RetainerID == id && inv.Status != store.InvVoid {
				return fmt.Errorf("this retainer has invoices; end it instead of deleting it")
			}
		}
		for i := range d.Retainers {
			if d.Retainers[i].ID == id {
				d.Retainers = append(d.Retainers[:i], d.Retainers[i+1:]...)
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

// handleToggleRetainer is the per-client on/off switch: it flips Active and
// stamps (or clears) the end date so the retainer schedule stays truthful.
func (s *Server) handleToggleRetainer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var out store.Retainer
	err := s.store.Write(func(d *store.Data) error {
		for i := range d.Retainers {
			if d.Retainers[i].ID != id {
				continue
			}
			rt := &d.Retainers[i]
			rt.Active = !rt.Active
			if rt.Active {
				rt.EndedOn = ""
			} else {
				rt.EndedOn = today()
			}
			out = *rt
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

// runRequest bills retainers for a month.
type runRequest struct {
	Period string `json:"period"` // YYYY-MM; defaults to the current month
}

// handleRunRetainers raises one invoice per active retainer for the period and
// skips any retainer already billed for it, so the button is idempotent.
func (s *Server) handleRunRetainers(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	period := req.Period
	if period == "" {
		period = today()[:7]
	}
	month, ok := reports.MonthStart(period)
	if !ok {
		writeErr(w, http.StatusBadRequest, "period must be YYYY-MM")
		return
	}

	var created []store.Invoice
	err := s.store.Write(func(d *store.Data) error {
		already := map[string]bool{}
		for _, inv := range d.Invoices {
			if inv.Kind == store.KindRetainer && inv.Period == period && inv.Status != store.InvVoid {
				already[inv.RetainerID] = true
			}
		}
		terms := d.Settings.PaymentTermsDays
		for _, rt := range d.Retainers {
			if !rt.Active || already[rt.ID] {
				continue
			}
			// Skip retainers that had not started, or had already ended, in
			// the period being billed.
			if rt.StartDate != "" && rt.StartDate > period+"-31" {
				continue
			}
			if rt.EndedOn != "" && rt.EndedOn < month.Format("2006-01-02") {
				continue
			}
			daysInMonth := month.AddDate(0, 1, -1).Day()
			day := rt.BillDay
			if day < 1 {
				day = 1
			}
			if day > daysInMonth {
				day = daysInMonth
			}
			issue := time.Date(month.Year(), month.Month(), day, 0, 0, 0, 0, time.UTC)
			tax := int64(float64(rt.AmountCents) * d.Settings.TaxRatePct / 100)
			d.Counters.Invoice++
			inv := store.Invoice{
				ID:          store.NewID("inv"),
				Number:      fmt.Sprintf("%s-%04d", prefixOf(d.Settings.InvoicePrefix), d.Counters.Invoice),
				ClientID:    rt.ClientID,
				RetainerID:  rt.ID,
				Kind:        store.KindRetainer,
				Period:      period,
				Description: rt.Name + ", " + reports.MonthLabel(period),
				AmountCents: rt.AmountCents,
				TaxCents:    tax,
				Status:      store.InvSent,
				IssuedOn:    issue.Format("2006-01-02"),
				DueOn:       issue.AddDate(0, 0, terms).Format("2006-01-02"),
				CreatedAt:   time.Now(),
			}
			d.Invoices = append(d.Invoices, inv)
			created = append(created, inv)
		}
		return nil
	})
	if err != nil {
		status, msg := errStatus(err)
		writeErr(w, status, msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": created, "period": period, "count": len(created)})
}

// ---------------------------------------------------------------------------
// Invoices
// ---------------------------------------------------------------------------

func (s *Server) handleListInvoices(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	writeJSON(w, http.StatusOK, buildState(d, today()).Invoices)
}

type invoiceInput struct {
	ClientID    string `json:"clientId"`
	ProjectID   string `json:"projectId"`
	RetainerID  string `json:"retainerId"`
	Kind        string `json:"kind"`
	Period      string `json:"period"`
	Description string `json:"description"`
	AmountCents int64  `json:"amountCents"`
	TaxCents    *int64 `json:"taxCents"` // nil → auto-compute from the tax rate
	Status      string `json:"status"`
	IssuedOn    string `json:"issuedOn"`
	DueOn       string `json:"dueOn"`
	PaidOn      string `json:"paidOn"`
	Method      string `json:"method"`
	Notes       string `json:"notes"`
}

func (in *invoiceInput) normalize(d *store.Data) error {
	in.Description = strings.TrimSpace(in.Description)
	if in.ClientID == "" {
		return fmt.Errorf("choose a client for this invoice")
	}
	if in.AmountCents <= 0 {
		return fmt.Errorf("the amount must be greater than zero")
	}
	switch in.Kind {
	case store.KindDeposit, store.KindFinal, store.KindRetainer, store.KindOther:
	case "":
		in.Kind = store.KindOther
	default:
		return fmt.Errorf("unknown invoice kind %q", in.Kind)
	}
	switch in.Status {
	case store.InvDraft, store.InvSent, store.InvPaid, store.InvVoid:
	case "":
		in.Status = store.InvSent
	default:
		return fmt.Errorf("unknown invoice status %q", in.Status)
	}
	if in.IssuedOn == "" {
		in.IssuedOn = today()
	}
	if in.DueOn == "" {
		if t, ok := reports.ParseDate(in.IssuedOn); ok {
			in.DueOn = t.AddDate(0, 0, d.Settings.PaymentTermsDays).Format("2006-01-02")
		} else {
			in.DueOn = in.IssuedOn
		}
	}
	if in.Status == store.InvPaid && in.PaidOn == "" {
		in.PaidOn = today()
	}
	if in.Status != store.InvPaid {
		in.PaidOn = ""
	}
	if in.Description == "" {
		in.Description = reports.KindLabel(in.Kind)
	}
	return nil
}

func (s *Server) handleCreateInvoice(w http.ResponseWriter, r *http.Request) {
	var in invoiceInput
	if !decodeJSON(w, r, &in) {
		return
	}
	var created store.Invoice
	err := s.store.Write(func(d *store.Data) error {
		if err := in.normalize(d); err != nil {
			return err
		}
		if _, ok := d.Client(in.ClientID); !ok {
			return fmt.Errorf("that client no longer exists")
		}
		tax := int64(0)
		if in.TaxCents != nil {
			tax = *in.TaxCents
		} else {
			tax = int64(float64(in.AmountCents) * d.Settings.TaxRatePct / 100)
		}
		d.Counters.Invoice++
		inv := store.Invoice{
			ID:          store.NewID("inv"),
			Number:      fmt.Sprintf("%s-%04d", prefixOf(d.Settings.InvoicePrefix), d.Counters.Invoice),
			ClientID:    in.ClientID,
			ProjectID:   in.ProjectID,
			RetainerID:  in.RetainerID,
			Kind:        in.Kind,
			Period:      in.Period,
			Description: in.Description,
			AmountCents: in.AmountCents,
			TaxCents:    tax,
			Status:      in.Status,
			IssuedOn:    in.IssuedOn,
			DueOn:       in.DueOn,
			PaidOn:      in.PaidOn,
			Method:      in.Method,
			Notes:       in.Notes,
			CreatedAt:   time.Now(),
		}
		d.Invoices = append(d.Invoices, inv)
		created = inv
		return nil
	})
	if err != nil {
		status, msg := errStatus(err)
		writeErr(w, status, msg)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateInvoice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in invoiceInput
	if !decodeJSON(w, r, &in) {
		return
	}
	var out store.Invoice
	err := s.store.Write(func(d *store.Data) error {
		if err := in.normalize(d); err != nil {
			return err
		}
		for i := range d.Invoices {
			if d.Invoices[i].ID != id {
				continue
			}
			tax := d.Invoices[i].TaxCents
			if in.TaxCents != nil {
				tax = *in.TaxCents
			}
			d.Invoices[i].ClientID = in.ClientID
			d.Invoices[i].ProjectID = in.ProjectID
			d.Invoices[i].RetainerID = in.RetainerID
			d.Invoices[i].Kind = in.Kind
			d.Invoices[i].Period = in.Period
			d.Invoices[i].Description = in.Description
			d.Invoices[i].AmountCents = in.AmountCents
			d.Invoices[i].TaxCents = tax
			d.Invoices[i].Status = in.Status
			d.Invoices[i].IssuedOn = in.IssuedOn
			d.Invoices[i].DueOn = in.DueOn
			d.Invoices[i].PaidOn = in.PaidOn
			d.Invoices[i].Method = in.Method
			d.Invoices[i].Notes = in.Notes
			out = d.Invoices[i]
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

func (s *Server) handleDeleteInvoice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Write(func(d *store.Data) error {
		for i := range d.Invoices {
			if d.Invoices[i].ID == id {
				// Renumbering would invalidate already-sent paperwork, so the
				// counter is deliberately not decremented.
				d.Invoices = append(d.Invoices[:i], d.Invoices[i+1:]...)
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

// statusRequest is the one-click "mark paid" / "mark sent" action.
type statusRequest struct {
	Status string `json:"status"`
	PaidOn string `json:"paidOn"`
	Method string `json:"method"`
}

func (s *Server) handleInvoiceStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req statusRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	switch req.Status {
	case store.InvDraft, store.InvSent, store.InvPaid, store.InvVoid:
	default:
		writeErr(w, http.StatusBadRequest, "unknown status")
		return
	}
	var out store.Invoice
	err := s.store.Write(func(d *store.Data) error {
		for i := range d.Invoices {
			if d.Invoices[i].ID != id {
				continue
			}
			d.Invoices[i].Status = req.Status
			if req.Status == store.InvPaid {
				if req.PaidOn != "" {
					d.Invoices[i].PaidOn = req.PaidOn
				} else if d.Invoices[i].PaidOn == "" {
					d.Invoices[i].PaidOn = today()
				}
				if req.Method != "" {
					d.Invoices[i].Method = req.Method
				}
			} else {
				d.Invoices[i].PaidOn = ""
			}
			out = d.Invoices[i]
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

// normaliseRecur keeps the interval consistent with the flag: a non-recurring
// expense carries no interval, and a recurring one defaults to monthly so older
// records behave as they always did.
func normaliseRecur(recurring bool, every string) string {
	if !recurring {
		return ""
	}
	switch every {
	case store.RecurQuarterly, store.RecurYearly:
		return every
	default:
		return store.RecurMonthly
	}
}

// ---------------------------------------------------------------------------
// Time
// ---------------------------------------------------------------------------

func (s *Server) handleListTime(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	list := append([]store.TimeEntry(nil), d.Time...)
	// Newest first; the ID breaks ties so the order is stable.
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Date != list[j].Date {
			return list[i].Date > list[j].Date
		}
		return list[i].ID > list[j].ID
	})
	if list == nil {
		list = []store.TimeEntry{}
	}
	writeJSON(w, http.StatusOK, list)
}

type timeInput struct {
	ProjectID string `json:"projectId"`
	Date      string `json:"date"`
	Minutes   int    `json:"minutes"`
	Note      string `json:"note"`
	Billable  bool   `json:"billable"`
}

func (in *timeInput) normalize() error {
	in.Note = strings.TrimSpace(in.Note)
	if in.ProjectID == "" {
		return fmt.Errorf("choose a project for this time")
	}
	if in.Date == "" {
		in.Date = today()
	}
	if _, ok := reports.ParseDate(in.Date); !ok {
		return fmt.Errorf("date must be YYYY-MM-DD")
	}
	// Zero minutes is allowed on edit (it means "not logged"), but a negative
	// value is always a mistake, and a full day is almost certainly one.
	if in.Minutes < 0 {
		return fmt.Errorf("minutes cannot be negative")
	}
	if in.Minutes > 24*60 {
		return fmt.Errorf("that is more than 24 hours in a day")
	}
	return nil
}

func (s *Server) handleCreateTime(w http.ResponseWriter, r *http.Request) {
	var in timeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	t := store.TimeEntry{
		ID:        store.NewID("tim"),
		ProjectID: in.ProjectID,
		Date:      in.Date,
		Minutes:   in.Minutes,
		Note:      in.Note,
		Billable:  in.Billable,
		CreatedAt: time.Now(),
	}
	err := s.store.Write(func(d *store.Data) error {
		if _, ok := d.Project(in.ProjectID); !ok {
			return fmt.Errorf("that project no longer exists")
		}
		d.Time = append(d.Time, t)
		return nil
	})
	if err != nil {
		status, msg := errStatus(err)
		writeErr(w, status, msg)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) handleUpdateTime(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in timeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var out store.TimeEntry
	err := s.store.Write(func(d *store.Data) error {
		for i := range d.Time {
			if d.Time[i].ID != id {
				continue
			}
			d.Time[i].ProjectID = in.ProjectID
			d.Time[i].Date = in.Date
			d.Time[i].Minutes = in.Minutes
			d.Time[i].Note = in.Note
			d.Time[i].Billable = in.Billable
			out = d.Time[i]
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

func (s *Server) handleDeleteTime(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Write(func(d *store.Data) error {
		for i := range d.Time {
			if d.Time[i].ID == id {
				d.Time = append(d.Time[:i], d.Time[i+1:]...)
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

// ---------------------------------------------------------------------------
// Expenses
// ---------------------------------------------------------------------------

func (s *Server) handleListExpenses(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	list := append([]store.Expense(nil), d.Expenses...)
	store.SortExpensesNewestFirst(list)
	writeJSON(w, http.StatusOK, list)
}

type expenseInput struct {
	Date        string `json:"date"`
	Category    string `json:"category"`
	Vendor      string `json:"vendor"`
	Description string `json:"description"`
	AmountCents int64  `json:"amountCents"`
	TaxCents    int64  `json:"taxCents"`
	ClientID    string `json:"clientId"`
	Billable    bool   `json:"billable"`
	Recurring   bool   `json:"recurring"`
	RecurEvery  string `json:"recurEvery"`
	// These record a foreign-currency entry. AmountCents stays the home-currency
	// value; these say what the bill actually said and at what rate.
	OriginalCurrency string  `json:"originalCurrency"`
	OriginalCents    int64   `json:"originalCents"`
	FXRate           float64 `json:"fxRate"`
	Deductible       bool    `json:"deductible"`
	Method           string  `json:"method"`
	Reference        string  `json:"reference"`
	ProjectID        string  `json:"projectId"`
}

func (in *expenseInput) normalize() error {
	in.Vendor = strings.TrimSpace(in.Vendor)
	in.Description = strings.TrimSpace(in.Description)
	in.Category = strings.TrimSpace(in.Category)
	if in.Date == "" {
		in.Date = today()
	}
	if _, ok := reports.ParseDate(in.Date); !ok {
		return fmt.Errorf("date must be YYYY-MM-DD")
	}
	if in.AmountCents <= 0 {
		return fmt.Errorf("the amount must be greater than zero")
	}
	if in.AmountCents < 0 || in.TaxCents < 0 {
		return fmt.Errorf("amounts cannot be negative")
	}
	if in.Category == "" {
		in.Category = "Other"
	}
	if in.Vendor == "" && in.Description == "" {
		return fmt.Errorf("add a vendor or a description")
	}
	return nil
}

func (s *Server) handleCreateExpense(w http.ResponseWriter, r *http.Request) {
	var in expenseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	e := store.Expense{
		ID:               store.NewID("exp"),
		Date:             in.Date,
		Category:         in.Category,
		Vendor:           in.Vendor,
		Description:      in.Description,
		AmountCents:      in.AmountCents,
		TaxCents:         in.TaxCents,
		ClientID:         in.ClientID,
		Billable:         in.Billable,
		Recurring:        in.Recurring,
		RecurEvery:       normaliseRecur(in.Recurring, in.RecurEvery),
		OriginalCurrency: in.OriginalCurrency,
		OriginalCents:    in.OriginalCents,
		FXRate:           in.FXRate,
		Deductible:       in.Deductible,
		Method:           in.Method,
		Reference:        in.Reference,
		ProjectID:        in.ProjectID,
		CreatedAt:        time.Now(),
	}
	if err := s.store.Write(func(d *store.Data) error {
		d.Expenses = append(d.Expenses, e)
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) handleUpdateExpense(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in expenseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var out store.Expense
	err := s.store.Write(func(d *store.Data) error {
		for i := range d.Expenses {
			if d.Expenses[i].ID != id {
				continue
			}
			d.Expenses[i].Date = in.Date
			d.Expenses[i].Category = in.Category
			d.Expenses[i].Vendor = in.Vendor
			d.Expenses[i].Description = in.Description
			d.Expenses[i].AmountCents = in.AmountCents
			d.Expenses[i].TaxCents = in.TaxCents
			d.Expenses[i].ClientID = in.ClientID
			d.Expenses[i].Billable = in.Billable
			d.Expenses[i].Recurring = in.Recurring
			d.Expenses[i].RecurEvery = normaliseRecur(in.Recurring, in.RecurEvery)
			d.Expenses[i].OriginalCurrency = in.OriginalCurrency
			d.Expenses[i].OriginalCents = in.OriginalCents
			d.Expenses[i].FXRate = in.FXRate
			d.Expenses[i].Deductible = in.Deductible
			d.Expenses[i].Method = in.Method
			d.Expenses[i].Reference = in.Reference
			d.Expenses[i].ProjectID = in.ProjectID
			out = d.Expenses[i]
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

func (s *Server) handleDeleteExpense(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Write(func(d *store.Data) error {
		for i := range d.Expenses {
			if d.Expenses[i].ID == id {
				d.Expenses = append(d.Expenses[:i], d.Expenses[i+1:]...)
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

// ---------------------------------------------------------------------------
// Reports
// ---------------------------------------------------------------------------

// reportIndexEntry is the catalogue plus the periods the UI can offer.
type reportIndexEntry struct {
	reports.ReportMeta
}

func (s *Server) handleReportIndex(w http.ResponseWriter, r *http.Request) {
	var currency string
	s.store.Read(func(d *store.Data) { currency = d.Settings.Currency })
	writeJSON(w, http.StatusOK, map[string]any{
		"reports":  reports.Catalogue,
		"currency": currency,
		"today":    today(),
	})
}

// handleReportPDF builds the requested statement and streams it as a download.
// Every report is produced fresh from the live ledger, so a PDF can never be a
// stale copy.
func (s *Server) handleReportPDF(w http.ResponseWriter, r *http.Request) {
	// The route is /api/reports/{id}; the browser may still ask for
	// "<id>.pdf", so the suffix is optional here.
	raw := strings.TrimSuffix(r.PathValue("id"), ".pdf")
	id := reports.ReportID(raw)
	meta, ok := reports.Meta(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "unknown report")
		return
	}
	q := r.URL.Query()

	period := reports.Period{
		From: strings.TrimSpace(q.Get("from")),
		To:   strings.TrimSpace(q.Get("to")),
	}
	// Presets keep the UI simple and the URLs readable.
	switch q.Get("preset") {
	case "month":
		period = reports.MonthPeriod(pick(q.Get("month"), today()[:7]))
	case "quarter":
		period = reports.QuarterPeriod(pick(q.Get("month"), today()[:7]))
	case "year":
		period = reports.YearPeriod(yearOfString(q.Get("year")))
	case "all":
		period = reports.Period{}
	}
	if period.Label == "" {
		period.Label = period.Describe()
	}

	basis := reports.Accrual
	if q.Get("basis") == "cash" {
		basis = reports.Cash
	}

	d := s.store.Snapshot()
	l := reports.NewLedger(d, basis, today())
	// A "style" query parameter overrides the saved preference, so a single
	// link can request the other look without changing the setting.
	style := d.Settings.PDFStyle
	if s := q.Get("style"); s == "kami" || s == "classic" {
		style = s
	}
	opts := reports.Options{
		Period:    period,
		AsOf:      pick(q.Get("asOf"), today()),
		InvoiceID: q.Get("invoice"),
		Style:     style,
	}

	body, err := reports.Build(l, id, opts)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	filename := reportFilename(d, id, meta, period, opts)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
}

// reportFilename makes a filename the user will recognise in Downloads.
func reportFilename(d store.Data, id reports.ReportID, meta reports.ReportMeta, p reports.Period, opts reports.Options) string {
	base := strings.ReplaceAll(meta.Name, " ", "-")
	base = strings.ToLower(base)
	if id == reports.ReportInvoice {
		if inv, ok := d.Invoice(opts.InvoiceID); ok {
			return inv.Number + ".pdf"
		}
		return "invoice.pdf"
	}
	if p.From != "" && p.To != "" {
		return base + "_" + p.From + "_" + p.To + ".pdf"
	}
	return base + "_" + today() + ".pdf"
}

func pick(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func yearOfString(s string) int {
	s = strings.TrimSpace(s)
	if len(s) == 4 {
		if t, ok := reports.ParseDate(s + "-01-01"); ok {
			return t.Year()
		}
	}
	return time.Now().Year()
}
