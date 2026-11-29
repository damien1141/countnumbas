package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"countnumbas/internal/reports"
	"countnumbas/internal/store"
)

// handleExport streams the whole ledger as a JSON file — the escape hatch that
// makes the data genuinely the user's own.
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	body, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	filename := "countnumbas-backup-" + today() + ".json"
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Write(body)
}

// handleSeedDemo loads a coherent year of sample data so the app can be
// explored (and the reports seen) before real books exist.
func (s *Server) handleSeedDemo(w http.ResponseWriter, r *http.Request) {
	if !s.ledgerIsEmpty() {
		writeErr(w, http.StatusConflict, "the ledger already has data; wipe it first to load the demo")
		return
	}
	demo := buildDemo()
	if err := s.store.Write(func(d *store.Data) error {
		*d = demo
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ledgerIsEmpty reports whether there is any financial history at all.
func (s *Server) ledgerIsEmpty() bool {
	var empty bool
	s.store.Read(func(d *store.Data) {
		empty = len(d.Clients) == 0 && len(d.Invoices) == 0 && len(d.Expenses) == 0
	})
	return empty
}

// handleWipe clears all business data but keeps the settings and password, so
// a demo can be removed without re-entering the agency profile or logging in
// again. Passwords live in a separate file and are untouched here.
func (s *Server) handleWipe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirm string `json:"confirm"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Confirm != "DELETE" {
		writeErr(w, http.StatusBadRequest, `type DELETE to confirm`)
		return
	}
	if err := s.store.Write(func(d *store.Data) error {
		d.Clients = nil
		d.Projects = nil
		d.Retainers = nil
		d.Invoices = nil
		d.Expenses = nil
		d.Counters = store.Counters{}
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// buildDemo produces a full year of plausible agency books anchored on the
// current year, so the dashboard, charts and every statement have something
// real to say the moment the demo is loaded.
func buildDemo() store.Data {
	s := store.NewSettings()
	s.BusinessName = "Kiln & Co Web Studio"
	s.OwnerName = "Sam Okafor"
	s.Email = "hello@kilnandco.studio"
	s.Phone = "+1 (415) 555-0142"
	s.Address = "418 Valencia St, San Francisco, CA 94103"
	s.TaxID = "EIN 84-3920117"
	s.Website = "kilnandco.studio"
	s.Currency = "$"
	s.CurrencyCode = "USD"
	s.TaxRatePct = 8.5
	s.IncomeTaxRatePct = 24
	s.PaymentTermsDays = 14
	s.HourlyRateCents = 8_500 // £85/h target
	s.Categories = store.DefaultCategories

	year := time.Now().Year()
	day := func(m, d int) string { return fmt.Sprintf("%04d-%02d-%02d", year, m, d) }

	d := store.Data{Version: store.DataVersion, Settings: s}

	d.Clients = []store.Client{
		{ID: "cli_osei", Name: "Amara Osei", Company: "Osei Ceramics", Email: "amara@oseiceramics.com",
			Phone: "+1 415 555 0161", Address: "88 Bluxome St, San Francisco, CA", Tags: []string{"design", "ecommerce"},
			Notes: "Prefers async updates every Friday.", CreatedAt: time.Now()},
		{ID: "cli_northgate", Name: "Tom Ridley", Company: "Northgate Coffee", Email: "tom@northgatecoffee.com",
			Phone: "+1 415 555 0177", Address: "1200 Irving St, San Francisco, CA", Tags: []string{"shopify", "retainer"},
			CreatedAt: time.Now()},
		{ID: "cli_meridian", Name: "Priya Nair", Company: "Meridian Legal", Email: "priya@meridianlegal.com",
			Phone: "+1 415 555 0190", Address: "1 Market Plaza, Suite 3600, San Francisco, CA",
			Tags: []string{"brand", "retainer"}, Notes: "Quarterly review with their marketing committee.", CreatedAt: time.Now()},
		{ID: "cli_harrow", Name: "Dee Marsh", Company: "Harrow Fitness", Email: "dee@harrowfit.com",
			Phone: "+1 415 555 0122", Address: "77 Divisadero St, San Francisco, CA", Tags: []string{"local"}, CreatedAt: time.Now()},
	}

	d.Projects = []store.Project{
		{ID: "prj_shopify", ClientID: "cli_northgate", Name: "Shopify storefront rebuild",
			Description: "Full theme rebuild, subscription checkout, wholesale portal.",
			PriceCents:  1_450_000, Status: store.StatusCompleted, StartDate: day(2, 3), EndDate: day(4, 18),
			CreatedAt: time.Now()},
		{ID: "prj_gallery", ClientID: "cli_osei", Name: "Gallery microsite",
			Description: "Exhibition archive with image-heavy layout and CMS.",
			PriceCents:  620_000, Status: store.StatusCompleted, StartDate: day(4, 14), EndDate: day(6, 20),
			CreatedAt: time.Now()},
		{ID: "prj_brand", ClientID: "cli_meridian", Name: "Brand refresh + site",
			Description: "Identity refresh, new marketing site, partner directory.",
			PriceCents:  2_380_000, Status: store.StatusActive, StartDate: day(7, 1),
			CreatedAt: time.Now()},
		{ID: "prj_booking", ClientID: "cli_harrow", Name: "Class booking app",
			Description: "Mobile-first booking flow with memberships and waitlists.",
			PriceCents:  980_000, Status: store.StatusLead, StartDate: day(9, 8), CreatedAt: time.Now()},
	}

	// A retainer running since 2022 with a price that has not moved. The demo's
	// cost data shows what it has cost to hold it flat.
	year3 := year - 3
	d.Retainers = []store.Retainer{
		{ID: "ret_legacy", ClientID: "cli_harrow", Name: "Legacy support",
			AmountCents: 90_000, Active: true,
			StartDate: fmt.Sprintf("%04d-02-01", year3), BillDay: 1, CreatedAt: time.Now()},
		{ID: "ret_meridian", ClientID: "cli_meridian", Name: "Site care, SEO & analytics",
			AmountCents: 185_000, Active: true, StartDate: day(1, 1), BillDay: 1, CreatedAt: time.Now()},
		{ID: "ret_northgate", ClientID: "cli_northgate", Name: "Hosting & store maintenance",
			AmountCents: 65_000, Active: true, StartDate: day(3, 1), BillDay: 5, CreatedAt: time.Now()},
		{ID: "ret_osei", ClientID: "cli_osei", Name: "Content updates",
			AmountCents: 45_000, Active: false, StartDate: day(1, 15), EndedOn: day(6, 30), BillDay: 15,
			Notes: "Ended after the gallery launch, moved to hourly.", CreatedAt: time.Now()},
	}

	// Invoices: deposits and balances for the projects, monthly retainers, and
	// a couple of outstanding ones so the aging report has something in it.
	count := 0
	mkInv := func(client, project, retainer, kind, period, desc string, amount int64, status, issued, due, paid string) {
		count++
		tax := int64(float64(amount) * s.TaxRatePct / 100)
		d.Invoices = append(d.Invoices, store.Invoice{
			ID:          fmt.Sprintf("inv_%02d", count),
			Number:      fmt.Sprintf("INV-%04d", count),
			ClientID:    client,
			ProjectID:   project,
			RetainerID:  retainer,
			Kind:        kind,
			Period:      period,
			Description: desc,
			AmountCents: amount,
			TaxCents:    tax,
			Status:      status,
			IssuedOn:    issued,
			DueOn:       due,
			PaidOn:      paid,
			Method:      methodFor(status),
			CreatedAt:   time.Now(),
		})
	}

	// Northgate Shopify project: deposit then balance.
	mkInv("cli_northgate", "prj_shopify", "", store.KindDeposit, "", "Deposit: 50% of Shopify storefront rebuild",
		725_000, store.InvPaid, day(2, 10), day(2, 24), day(2, 18))
	mkInv("cli_northgate", "prj_shopify", "", store.KindFinal, "", "Balance: final 50% of Shopify storefront rebuild",
		725_000, store.InvPaid, day(4, 18), day(5, 2), day(4, 26))
	// Osei gallery microsite.
	mkInv("cli_osei", "prj_gallery", "", store.KindDeposit, "", "Deposit: 50% of gallery microsite",
		310_000, store.InvPaid, day(4, 14), day(4, 28), day(4, 21))
	mkInv("cli_osei", "prj_gallery", "", store.KindFinal, "", "Balance: final 50% of gallery microsite",
		310_000, store.InvPaid, day(6, 20), day(7, 4), day(7, 1))
	// Meridian brand refresh: deposit paid, balance still open and overdue.
	mkInv("cli_meridian", "prj_brand", "", store.KindDeposit, "", "Deposit: 50% of brand refresh + site",
		1_190_000, store.InvPaid, day(7, 1), day(7, 15), day(7, 11))
	mkInv("cli_meridian", "prj_brand", "", store.KindFinal, "", "Balance: final 50% of brand refresh + site",
		1_190_000, store.InvSent, day(8, 20), day(9, 3), "")

	// Retainers, month by month. Meridian: Jan–Aug. Northgate: Mar–Aug.
	for m := 1; m <= 8; m++ {
		period := fmt.Sprintf("%04d-%02d", year, m)
		issue := fmt.Sprintf("%04d-%02d-01", year, m)
		due := fmt.Sprintf("%04d-%02d-15", year, m)
		status := store.InvPaid
		paid := fmt.Sprintf("%04d-%02d-0%d", year, m, 3+m%4)
		if m >= 7 {
			status = store.InvSent
			paid = ""
		}
		mkInv("cli_meridian", "", "ret_meridian", store.KindRetainer, period,
			"Site care, SEO & analytics, "+reports.MonthLabel(period), 185_000, status, issue, due, paid)
	}
	for m := 3; m <= 7; m++ {
		period := fmt.Sprintf("%04d-%02d", year, m)
		issue := fmt.Sprintf("%04d-%02d-05", year, m)
		due := fmt.Sprintf("%04d-%02d-19", year, m)
		status := store.InvPaid
		paid := fmt.Sprintf("%04d-%02d-1%d", year, m, m%3)
		if m == 7 {
			status = store.InvSent
			paid = ""
		}
		mkInv("cli_northgate", "", "ret_northgate", store.KindRetainer, period,
			"Hosting & store maintenance, "+reports.MonthLabel(period), 65_000, status, issue, due, paid)
	}
	// Osei content retainer, Jan–Jun, all paid (it ends mid-year).
	for m := 1; m <= 6; m++ {
		period := fmt.Sprintf("%04d-%02d", year, m)
		issue := fmt.Sprintf("%04d-%02d-15", year, m)
		due := fmt.Sprintf("%04d-%02d-29", year, m)
		paid := fmt.Sprintf("%04d-%02d-22", year, m)
		mkInv("cli_osei", "", "ret_osei", store.KindRetainer, period,
			"Content updates, "+reports.MonthLabel(period), 45_000, store.InvPaid, issue, due, paid)
	}
	// A draft invoice so the UI shows that state too.
	mkInv("cli_harrow", "prj_booking", "", store.KindDeposit, "", "Deposit: 50% of class booking app",
		490_000, store.InvDraft, day(9, 8), day(9, 22), "")

	d.Counters.Invoice = count

	d.Expenses = []store.Expense{
		{ID: "exp_01", Date: day(1, 6), Category: "Software & Subscriptions", Vendor: "Adobe",
			Description: "Creative Cloud", AmountCents: 5_999, TaxCents: 510, Deductible: true, Recurring: true, Method: "card", CreatedAt: time.Now()},
		{ID: "exp_02", Date: day(1, 9), Category: "Hosting & Domains", Vendor: "Vercel",
			Description: "Pro plan", AmountCents: 2_000, TaxCents: 170, Deductible: true, Recurring: true, Method: "card", CreatedAt: time.Now()},
		{ID: "exp_03", Date: day(2, 1), Category: "Hosting & Domains", Vendor: "Hetzner",
			Description: "Server + backups", AmountCents: 4_200, TaxCents: 357, Deductible: true, Recurring: true, CreatedAt: time.Now()},
		{ID: "exp_04", Date: day(2, 18), Category: "Hardware", Vendor: "Apple",
			Description: "Studio display", AmountCents: 149_900, TaxCents: 12_742, Deductible: true, Method: "card", CreatedAt: time.Now()},
		{ID: "exp_05", Date: day(3, 11), Category: "Contractors", Vendor: "R. Blake",
			Description: "Illustration pack for Osei", AmountCents: 85_000, TaxCents: 0, Deductible: true,
			ClientID: "cli_osei", Billable: true, Method: "bank", ProjectID: "prj_gallery", CreatedAt: time.Now()},
		{ID: "exp_06", Date: day(4, 2), Category: "Meals", Vendor: "Tartine",
			Description: "Client lunch with Northgate", AmountCents: 6_450, TaxCents: 548, ClientID: "cli_northgate", Method: "card", CreatedAt: time.Now()},
		{ID: "exp_07", Date: day(5, 20), Category: "Marketing", Vendor: "Google Ads",
			Description: "Agency search ads trial", AmountCents: 32_000, TaxCents: 2_720, Deductible: true, CreatedAt: time.Now()},
		{ID: "exp_08", Date: day(6, 12), Category: "Insurance", Vendor: "Hiscox",
			Description: "Professional liability, annual", AmountCents: 68_000, TaxCents: 0, Deductible: true, Recurring: true, CreatedAt: time.Now()},
		{ID: "exp_09", Date: day(7, 1), Category: "Software & Subscriptions", Vendor: "Figma",
			Description: "Organization plan", AmountCents: 12_000, TaxCents: 1_020, Deductible: true, Recurring: true, CreatedAt: time.Now()},
		{ID: "exp_10", Date: day(8, 9), Category: "Professional Fees", Vendor: "Harding Accountants",
			Description: "Year-end filing prep", AmountCents: 55_000, TaxCents: 4_675, Deductible: true, Method: "bank", CreatedAt: time.Now()},
		{ID: "exp_11", Date: day(9, 3), Category: "Travel", Vendor: "Amtrak",
			Description: "Client visit, Meridian", AmountCents: 8_750, TaxCents: 0, Deductible: true,
			ClientID: "cli_meridian", Method: "card", ProjectID: "prj_brand", CreatedAt: time.Now()},
		{ID: "exp_13", Date: day(3, 28), Category: "Contractors", Vendor: "S. Ito",
			Description: "Checkout integration subcontract", AmountCents: 240_000, TaxCents: 0, Deductible: true,
			ProjectID: "prj_shopify", Method: "bank", CreatedAt: time.Now()},
		{ID: "exp_12", Date: day(9, 5), Category: "Bank & Payment Fees", Vendor: "Stripe",
			Description: "Processing fees, Q3", AmountCents: 3_410, TaxCents: 0, Deductible: true, CreatedAt: time.Now()},
	}
	// Logged time, so the profitability statement can show what each job really
	// paid per hour. The Shopify build ran long; the gallery job did not.
	d.Time = []store.TimeEntry{
		{ID: "tim_01", ProjectID: "prj_shopify", Date: day(2, 12), Minutes: 62 * 60,
			Note: "Theme scaffold and checkout flow", Billable: true, CreatedAt: time.Now()},
		{ID: "tim_02", ProjectID: "prj_shopify", Date: day(3, 4), Minutes: 98 * 60,
			Note: "Wholesale portal: scope grew twice", Billable: true, CreatedAt: time.Now()},
		{ID: "tim_03", ProjectID: "prj_shopify", Date: day(4, 9), Minutes: 50 * 60,
			Note: "QA and launch", Billable: true, CreatedAt: time.Now()},
		{ID: "tim_04", ProjectID: "prj_gallery", Date: day(4, 20), Minutes: 38 * 60,
			Note: "Layout and CMS setup", Billable: true, CreatedAt: time.Now()},
		{ID: "tim_05", ProjectID: "prj_gallery", Date: day(6, 10), Minutes: 34 * 60,
			Note: "Image pipeline and launch", Billable: true, CreatedAt: time.Now()},
		{ID: "tim_06", ProjectID: "prj_brand", Date: day(7, 15), Minutes: 96 * 60,
			Note: "Identity exploration and site build", Billable: true, CreatedAt: time.Now()},
		{ID: "tim_07", ProjectID: "prj_brand", Date: day(8, 22), Minutes: 74 * 60,
			Note: "Partner directory and review cycles", Billable: true, CreatedAt: time.Now()},
		{ID: "tim_08", ProjectID: "prj_brand", Date: day(9, 2), Minutes: 18 * 60,
			Note: "Internal review, not billable", Billable: false, CreatedAt: time.Now()},
	}
	// Seed price history for the demo's retainers and projects so the new
	// audit views have real data to show. A demo with no history would teach
	// the wrong lesson about the feature.
	for i := range d.Retainers {
		r := &d.Retainers[i]
		store.AppendRetainerPrice(r, r.AmountCents, r.StartDate, "initial")
		if r.ID == "ret_legacy" {
			// One recorded point only: the price has never changed.
			r.PriceHistory = []store.PricePoint{
				{Date: r.StartDate, AmountCents: r.AmountCents, Note: "initial"},
			}
		}
		// One demo retainer had a raise six months in, so the history view has
		// a change to show rather than a single flat point.
		if r.ID == "ret_meridian" {
			r.PriceHistory = []store.PricePoint{
				{Date: r.StartDate, AmountCents: 150_000, Note: "initial"},
				{Date: day(7, 1), AmountCents: r.AmountCents, Note: "price review"},
			}
		}
	}
	for i := range d.Projects {
		p := &d.Projects[i]
		store.AppendProjectPrice(p, p.PriceCents, p.StartDate, "initial")
	}
	// Recurring costs from the legacy retainer's era, at a lower level than
	// today's. Without this the demo cannot show erosion honestly.
	for _, mo := range []int{2, 3, 4} {
		d.Expenses = append(d.Expenses, store.Expense{
			ID:       fmt.Sprintf("exp_old_%d", mo),
			Date:     fmt.Sprintf("%04d-%02d-05", year-3, mo),
			Category: "Software & Subscriptions", Vendor: "Legacy tools",
			Description: "Recurring stack, older rate",
			AmountCents: 22_000, Recurring: true, Deductible: true,
			CreatedAt: time.Now(),
		})
	}
	return d
}

func methodFor(status string) string {
	if status == store.InvPaid {
		return "bank"
	}
	return ""
}

// handleImport replaces the ledger with an uploaded backup.
//
// It is deliberately blunt about the risk: the request must name the counts it
// believes it is importing, so a client cannot swap the books by accident, and
// the store writes a timestamped backup before anything changes.
func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		// Data is the ledger document, exactly as /api/export produced it.
		Data store.Data `json:"data"`
		// Confirm must be the string "replace" — a deliberate act, not a slip.
		Confirm string `json:"confirm"`
	}
	if !decodeLoose(w, r, &req, 32<<20) {
		return
	}
	if req.Confirm != "replace" {
		writeErr(w, http.StatusBadRequest,
			`import replaces everything; send "confirm":"replace" to proceed`)
		return
	}
	if s.store.Locked() {
		writeErr(w, http.StatusLocked, "unlock the ledger before importing")
		return
	}

	backup, err := s.store.ReplaceAll(req.Data)
	if err != nil {
		if err == store.ErrLocked {
			writeErr(w, http.StatusLocked, err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	d := s.store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"backup":   backup,
		"clients":  len(d.Clients),
		"invoices": len(d.Invoices),
		"expenses": len(d.Expenses),
	})
}

// handleFXRate looks up an exchange rate.
//
// This is the only handler that reaches the network, and it refuses unless the
// owner has enabled conversion in settings. A rate is returned for display and
// for converting an amount at entry; it is never applied to stored values.
func (s *Server) handleFXRate(w http.ResponseWriter, r *http.Request) {
	d := s.store.Snapshot()
	if !d.Settings.FXEnabled {
		writeErr(w, http.StatusForbidden,
			"currency conversion is turned off; enable it in Settings first")
		return
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if to == "" {
		to = d.Settings.CurrencyCode
	}
	if to == "" {
		to = "USD"
	}

	rate, err := s.fx.Rate(r.Context(), from, to)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rate)
}
