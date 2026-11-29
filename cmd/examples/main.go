// Command examples regenerates the sample PDFs in the repository's examples/
// directory.
//
// The examples are checked in so the exported documents can be read on GitHub
// without building anything. They are also generated, not hand-made: this
// command renders every statement under both themes from one fixed fixture, so
// the checked-in files cannot drift from what the code actually produces.
//
//	go run ./cmd/examples          # write examples/
//	go run ./cmd/examples -out DIR # write somewhere else
//
// Run it after changing a statement or a theme, then commit the result. The
// fixture is deterministic (fixed dates, fixed amounts) so a diff in the
// regenerated PDFs means the layout genuinely changed.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"countnumbas/internal/reports"
	"countnumbas/internal/store"
)

func main() {
	out := flag.String("out", "examples", "directory to write the sample PDFs into")
	flag.Parse()

	// Pin the document timestamp so regenerating the examples produces
	// byte-identical files: a diff then means the layout changed, not the
	// clock. SOURCE_DATE_EPOCH is the reproducible-builds convention, and the
	// PDF writer already honours it.
	if os.Getenv("SOURCE_DATE_EPOCH") == "" {
		if err := os.Setenv("SOURCE_DATE_EPOCH", "1767225600"); err != nil { // 2026-01-01T00:00:00Z
			log.Fatalf("pin SOURCE_DATE_EPOCH: %v", err)
		}
	}

	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatalf("create %s: %v", *out, err)
	}

	// The fixture: a small studio mid-year, with enough history for every
	// statement to have something true to say. Deliberately invented data —
	// nothing here is anyone's real books.
	s := store.NewSettings()
	s.BusinessName = "Kiln & Co Web Studio"
	s.OwnerName = "Sam Okafor"
	s.Email = "hello@kiln.co"
	s.Phone = "+44 20 7946 0812"
	s.Address = "12 Rye Lane, London SE15 4RZ"
	s.Website = "kilnandco.studio"
	s.TaxID = "VAT GB 284 9917 43"
	s.Currency = "£"
	s.CurrencyCode = "GBP"
	s.TaxRatePct = 20
	s.IncomeTaxRatePct = 26
	s.PaymentTermsDays = 14
	s.HourlyRateCents = 8_500
	s.InvoicePrefix = "INV"

	d := store.Data{Version: store.DataVersion, Settings: s}
	d.Clients = []store.Client{
		{ID: "cli_osei", Name: "Amara Osei", Company: "Osei Ceramics",
			Email: "amara@oseiceramics.co.uk", Address: "88 Bluxome St, London SE1"},
		{ID: "cli_north", Name: "Tom Ridley", Company: "Northgate Coffee",
			Email: "tom@northgate.coffee", Address: "1200 Irving St, London N1"},
		{ID: "cli_merid", Name: "Priya Nair", Company: "Meridian Legal",
			Email: "priya@meridianlegal.com", Address: "1 Market Plaza, London EC2"},
	}
	d.Projects = []store.Project{
		{ID: "prj_shop", ClientID: "cli_north", Name: "Shopify storefront rebuild",
			Description: "Theme rebuild, subscription checkout and wholesale portal.",
			PriceCents:  1_450_000, Status: store.StatusCompleted, StartDate: "2025-02-03", EndDate: "2025-04-18"},
		{ID: "prj_gal", ClientID: "cli_osei", Name: "Gallery microsite",
			Description: "Exhibition archive with an image-heavy layout and CMS.",
			PriceCents:  620_000, Status: store.StatusCompleted, StartDate: "2025-04-14", EndDate: "2025-06-20"},
		{ID: "prj_brand", ClientID: "cli_merid", Name: "Brand refresh + site",
			Description: "Identity refresh, marketing site and partner directory.",
			PriceCents:  2_380_000, Status: store.StatusActive, StartDate: "2025-07-01"},
	}
	d.Retainers = []store.Retainer{
		{ID: "ret_merid", ClientID: "cli_merid", Name: "Site care, SEO & analytics",
			AmountCents: 185_000, Active: true, StartDate: "2025-01-01", BillDay: 1},
		{ID: "ret_north", ClientID: "cli_north", Name: "Hosting & store maintenance",
			AmountCents: 65_000, Active: true, StartDate: "2025-03-01", BillDay: 5},
		{ID: "ret_osei", ClientID: "cli_osei", Name: "Content updates",
			AmountCents: 45_000, Active: false, StartDate: "2025-01-15", EndedOn: "2025-06-30", BillDay: 15},
	}

	// Invoices: project halves, monthly retainers, and two left open so the
	// aging report has something real in it.
	seq := 0
	inv := func(client, project, retainer, kind, period, desc string, amount int64, status, issued, due, paid string) {
		seq++
		d.Invoices = append(d.Invoices, store.Invoice{
			ID:          fmt.Sprintf("inv_%02d", seq),
			Number:      fmt.Sprintf("INV-%04d", seq),
			ClientID:    client,
			ProjectID:   project,
			RetainerID:  retainer,
			Kind:        kind,
			Period:      period,
			Description: desc,
			AmountCents: amount,
			TaxCents:    amount * 20 / 100,
			Status:      status,
			IssuedOn:    issued,
			DueOn:       due,
			PaidOn:      paid,
		})
	}

	// Shopify rebuild, billed in halves.
	inv("cli_north", "prj_shop", "", store.KindDeposit, "",
		"Deposit: 50% of Shopify storefront rebuild", 725_000, store.InvPaid, "2025-02-10", "2025-02-24", "2025-02-18")
	inv("cli_north", "prj_shop", "", store.KindFinal, "",
		"Balance: final 50% of Shopify storefront rebuild", 725_000, store.InvPaid, "2025-04-18", "2025-05-02", "2025-04-26")
	// Gallery microsite.
	inv("cli_osei", "prj_gal", "", store.KindDeposit, "",
		"Deposit: 50% of gallery microsite", 310_000, store.InvPaid, "2025-04-14", "2025-04-28", "2025-04-21")
	inv("cli_osei", "prj_gal", "", store.KindFinal, "",
		"Balance: final 50% of gallery microsite", 310_000, store.InvPaid, "2025-06-20", "2025-07-04", "2025-07-01")
	// Meridian: deposit paid, balance still open and overdue.
	inv("cli_merid", "prj_brand", "", store.KindDeposit, "",
		"Deposit: 50% of brand refresh + site", 1_190_000, store.InvPaid, "2025-07-01", "2025-07-15", "2025-07-11")
	inv("cli_merid", "prj_brand", "", store.KindFinal, "",
		"Balance: final 50% of brand refresh + site", 1_190_000, store.InvSent, "2025-08-20", "2025-09-03", "")

	// Retainers, month by month.
	for m := 1; m <= 8; m++ {
		status, paid := store.InvPaid, fmt.Sprintf("2025-%02d-%02d", m, 3+m%4)
		if m >= 7 {
			status, paid = store.InvSent, ""
		}
		inv("cli_merid", "", "ret_merid", store.KindRetainer, fmt.Sprintf("2025-%02d", m),
			"Site care, SEO & analytics, "+reports.MonthLabel(fmt.Sprintf("2025-%02d", m)),
			185_000, status, fmt.Sprintf("2025-%02d-01", m), fmt.Sprintf("2025-%02d-15", m), paid)
	}
	for m := 3; m <= 7; m++ {
		status, paid := store.InvPaid, fmt.Sprintf("2025-%02d-%02d", m, 10+m%3)
		if m == 7 {
			status, paid = store.InvSent, ""
		}
		inv("cli_north", "", "ret_north", store.KindRetainer, fmt.Sprintf("2025-%02d", m),
			"Hosting & store maintenance, "+reports.MonthLabel(fmt.Sprintf("2025-%02d", m)),
			65_000, status, fmt.Sprintf("2025-%02d-05", m), fmt.Sprintf("2025-%02d-19", m), paid)
	}
	for m := 1; m <= 6; m++ {
		inv("cli_osei", "", "ret_osei", store.KindRetainer, fmt.Sprintf("2025-%02d", m),
			"Content updates, "+reports.MonthLabel(fmt.Sprintf("2025-%02d", m)),
			45_000, store.InvPaid, fmt.Sprintf("2025-%02d-15", m), fmt.Sprintf("2025-%02d-29", m),
			fmt.Sprintf("2025-%02d-22", m))
	}
	d.Counters.Invoice = seq

	d.Expenses = []store.Expense{
		{ID: "exp_01", Date: "2025-01-06", Category: "Software & Subscriptions", Vendor: "Adobe",
			Description: "Creative Cloud", AmountCents: 5_999, TaxCents: 1_200, Deductible: true, Recurring: true},
		{ID: "exp_02", Date: "2025-02-01", Category: "Hosting & Domains", Vendor: "Hetzner",
			Description: "Server and backups", AmountCents: 42_000, TaxCents: 8_400, Deductible: true, Recurring: true},
		{ID: "exp_03", Date: "2025-02-18", Category: "Hardware", Vendor: "Apple",
			Description: "Studio display", AmountCents: 149_900, TaxCents: 29_980, Deductible: true},
		{ID: "exp_04", Date: "2025-03-11", Category: "Contractors", Vendor: "R. Blake",
			Description: "Illustration pack for the gallery site", AmountCents: 85_000, Deductible: true, Billable: true, ClientID: "cli_osei", ProjectID: "prj_gal"},
		{ID: "exp_05", Date: "2025-04-02", Category: "Meals", Vendor: "Tartine",
			Description: "Client lunch with Northgate", AmountCents: 6_450, TaxCents: 1_290, ClientID: "cli_north"},
		{ID: "exp_06", Date: "2025-05-20", Category: "Marketing", Vendor: "Google Ads",
			Description: "Agency search ads trial", AmountCents: 32_000, TaxCents: 6_400, Deductible: true},
		{ID: "exp_07", Date: "2025-06-12", Category: "Insurance", Vendor: "Hiscox",
			Description: "Professional liability, annual", AmountCents: 68_000, Deductible: true, Recurring: true},
		{ID: "exp_08", Date: "2025-07-01", Category: "Software & Subscriptions", Vendor: "Figma",
			Description: "Organization plan", AmountCents: 12_000, TaxCents: 2_400, Deductible: true, Recurring: true},
		{ID: "exp_09", Date: "2025-08-09", Category: "Professional Fees", Vendor: "Harding Accountants",
			Description: "Year-end filing preparation", AmountCents: 55_000, TaxCents: 11_000, Deductible: true},
		{ID: "exp_11", Date: "2025-03-28", Category: "Contractors", Vendor: "S. Ito",
			Description: "Checkout integration subcontract", AmountCents: 240_000, Deductible: true, ProjectID: "prj_shop"},
		{ID: "exp_10", Date: "2025-09-03", Category: "Travel", Vendor: "Trainline",
			Description: "Client visit, Meridian", AmountCents: 8_750, Deductible: true, ClientID: "cli_merid", ProjectID: "prj_brand"},
	}

	// Logged time, so the profitability statement shows what each job paid per
	// hour. Shopify ran long and lands under the studio target.
	d.Time = []store.TimeEntry{
		{ID: "tim_01", ProjectID: "prj_shop", Date: "2025-02-12", Minutes: 62 * 60,
			Note: "Theme scaffold and checkout flow", Billable: true},
		{ID: "tim_02", ProjectID: "prj_shop", Date: "2025-03-04", Minutes: 98 * 60,
			Note: "Wholesale portal: scope grew twice", Billable: true},
		{ID: "tim_03", ProjectID: "prj_shop", Date: "2025-04-09", Minutes: 50 * 60,
			Note: "QA and launch", Billable: true},
		{ID: "tim_04", ProjectID: "prj_gal", Date: "2025-04-20", Minutes: 38 * 60,
			Note: "Layout and CMS setup", Billable: true},
		{ID: "tim_05", ProjectID: "prj_gal", Date: "2025-06-10", Minutes: 34 * 60,
			Note: "Image pipeline and launch", Billable: true},
		{ID: "tim_06", ProjectID: "prj_brand", Date: "2025-07-15", Minutes: 96 * 60,
			Note: "Identity exploration and site build", Billable: true},
		{ID: "tim_07", ProjectID: "prj_brand", Date: "2025-08-22", Minutes: 74 * 60,
			Note: "Partner directory and review cycles", Billable: true},
		{ID: "tim_08", ProjectID: "prj_brand", Date: "2025-09-02", Minutes: 18 * 60,
			Note: "Internal review, not billable", Billable: false},
	}

	ledger := reports.NewLedger(d, reports.Accrual, "2025-09-15")
	opts := reports.Options{
		Period:    reports.YearPeriod(2025),
		AsOf:      "2025-09-15",
		InvoiceID: "inv_06",
	}

	// One file per report per theme, plus the two invoices' worth of extra
	// detail the reports page mentions.
	type job struct {
		id    reports.ReportID
		label string
	}
	jobs := []job{
		{reports.ReportProfitLoss, "profit-and-loss"},
		{reports.ReportIncomeStatement, "income-statement"},
		{reports.ReportExpenses, "expense-report"},
		{reports.ReportRevenueByClient, "revenue-by-client"},
		{reports.ReportProjectProfit, "project-profitability"},
		{reports.ReportAging, "aging"},
		{reports.ReportTax, "tax-summary"},
		{reports.ReportCashFlow, "cash-flow"},
		{reports.ReportForecast, "cash-forecast"},
		{reports.ReportInsights, "insights"},
		{reports.ReportRetainers, "retainer-schedule"},
		{reports.ReportInvoice, "invoice"},
	}

	written := 0
	for _, style := range []struct{ key, label string }{
		{"classic", "classic"},
		{"kami", "kami"},
	} {
		opts.Style = style.key
		for _, j := range jobs {
			body, err := reports.Build(ledger, j.id, opts)
			if err != nil {
				log.Fatalf("%s/%s: %v", style.key, j.id, err)
			}
			name := fmt.Sprintf("%s-%s.pdf", style.label, j.label)
			if err := os.WriteFile(filepath.Join(*out, name), body, 0o644); err != nil {
				log.Fatalf("write %s: %v", name, err)
			}
			written++
		}
	}

	log.Printf("wrote %d sample PDFs to %s/", written, *out)
}
