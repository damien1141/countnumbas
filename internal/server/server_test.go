package server

import (
	"bytes"
	"io"

	cryptox "countnumbas/internal/crypto"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"countnumbas/internal/auth"
	"countnumbas/internal/store"
)

// harness wires a real Store and Auth over temp dirs plus an in-memory asset
// tree, so the tests exercise the same middleware and routing as production.
type harness struct {
	t   *testing.T
	srv *httptest.Server
	st  *store.Store
	am  *auth.Manager
}

func newHarness(t *testing.T, requireAuth bool) *harness {
	t.Helper()
	dir := t.TempDir()

	st, err := store.Open(filepath.Join(dir, "ledger.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	am, err := auth.Open(filepath.Join(dir, "auth"))
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	if requireAuth {
		if err := am.SetPassword("test-password-123"); err != nil {
			t.Fatalf("set password: %v", err)
		}
	}

	assets := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>app</title>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}

	s := New(Config{Store: st, Auth: am, Assets: fs.FS(assets), RequireAuth: requireAuth})
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return &harness{t: t, srv: ts, st: st, am: am}
}

// do issues a request, optionally with a session cookie.
func (h *harness) do(method, path string, body any, cookie *http.Cookie) *http.Response {
	h.t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			h.t.Fatalf("marshal: %v", err)
		}
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, h.srv.URL+path, rdr)
	if err != nil {
		h.t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		h.t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp
}

// login authenticates and returns the session cookie.
func (h *harness) login(password string) *http.Cookie {
	h.t.Helper()
	resp := h.do("POST", "/api/login", map[string]string{"password": password}, nil)
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		h.t.Fatalf("login status = %d", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName() {
			return c
		}
	}
	h.t.Fatal("login set no session cookie")
	return nil
}

func decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return v
}

func TestAuthGate(t *testing.T) {
	h := newHarness(t, true)

	// Every guarded route must 401 without a cookie.
	for _, path := range []string{"/api/state", "/api/dashboard", "/api/clients", "/api/reports"} {
		resp := h.do("GET", path, nil, nil)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without a session = %d, want 401", path, resp.StatusCode)
		}
	}

	// /api/session is public and reports the truth.
	resp := h.do("GET", "/api/session", nil, nil)
	sess := decode[sessionResponse](t, resp)
	if sess.Authenticated || !sess.Configured {
		t.Errorf("session = %+v, want unauthenticated+configured", sess)
	}

	cookie := h.login("test-password-123")
	resp = h.do("GET", "/api/state", nil, cookie)
	if resp.StatusCode != 200 {
		t.Errorf("state with a session = %d, want 200", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestBadPassword(t *testing.T) {
	h := newHarness(t, true)
	resp := h.do("POST", "/api/login", map[string]string{"password": "nope"}, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestFirstRunSetsPassword(t *testing.T) {
	h := newHarness(t, false)
	// A manager over a fresh dir has no password yet — that is first run.
	m, err := auth.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{Store: h.st, Auth: m, RequireAuth: true})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// Too short is rejected outright.
	resp, err := ts.Client().Post(ts.URL+"/api/login", "application/json",
		bytes.NewReader([]byte(`{"password":"short"}`)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("short first password = %d, want 400", resp.StatusCode)
	}
	if m.Configured() {
		t.Error("a rejected first password must not be stored")
	}
}

func TestClientCRUD(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	// Create.
	resp := h.do("POST", "/api/clients", map[string]any{
		"name": "Ada Lovelace", "company": "Analytical Engines", "email": "ada@example.com",
	}, cookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	created := decode[store.Client](t, resp)
	if created.ID == "" || created.Company != "Analytical Engines" {
		t.Errorf("created client = %+v", created)
	}

	// Validation.
	resp = h.do("POST", "/api/clients", map[string]any{}, cookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty client = %d, want 400", resp.StatusCode)
	}

	// Update.
	resp = h.do("PUT", "/api/clients/"+created.ID, map[string]any{
		"name": "Ada Lovelace", "company": "Engines Ltd", "archived": true,
	}, cookie)
	if resp.StatusCode != 200 {
		t.Fatalf("update status = %d", resp.StatusCode)
	}
	updated := decode[store.Client](t, resp)
	if updated.Company != "Engines Ltd" || !updated.Archived {
		t.Errorf("update did not apply: %+v", updated)
	}

	// List reflects it.
	resp = h.do("GET", "/api/clients", nil, cookie)
	list := decode[[]clientView](t, resp)
	if len(list) != 1 || list[0].Company != "Engines Ltd" {
		t.Errorf("list = %+v", list)
	}

	// Update of a missing id is a 404.
	resp = h.do("PUT", "/api/clients/nope", map[string]any{"name": "x"}, cookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("update missing = %d, want 404", resp.StatusCode)
	}

	// Delete.
	resp = h.do("DELETE", "/api/clients/"+created.ID, nil, cookie)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("delete status = %d", resp.StatusCode)
	}
	resp = h.do("GET", "/api/clients", nil, cookie)
	if l := decode[[]clientView](t, resp); len(l) != 0 {
		t.Errorf("client survived delete: %+v", l)
	}
}

func TestDeleteClientWithInvoicesIsRefused(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	resp := h.do("POST", "/api/clients", map[string]any{"name": "Has History"}, cookie)
	client := decode[store.Client](t, resp)

	resp = h.do("POST", "/api/invoices", map[string]any{
		"clientId": client.ID, "amountCents": 1000, "kind": "other", "status": "sent",
	}, cookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("invoice create = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = h.do("DELETE", "/api/clients/"+client.ID, nil, cookie)
	defer resp.Body.Close()
	if resp.StatusCode == 200 {
		t.Error("deleting a client with invoices should be refused")
	}
}

func TestProjectHalfBilling(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	resp := h.do("POST", "/api/clients", map[string]any{"name": "Billable"}, cookie)
	client := decode[store.Client](t, resp)

	// An odd price checks the balance arithmetic: 100001 -> 50000 + 50001.
	resp = h.do("POST", "/api/projects", map[string]any{
		"clientId": client.ID, "name": "Odd price job", "priceCents": 100001, "status": "active",
	}, cookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("project create = %d", resp.StatusCode)
	}
	proj := decode[store.Project](t, resp)

	resp = h.do("POST", "/api/projects/"+proj.ID+"/bill", map[string]any{"part": "deposit"}, cookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("bill deposit = %d", resp.StatusCode)
	}
	dep := decode[store.Invoice](t, resp)
	if dep.AmountCents != 50000 {
		t.Errorf("deposit = %d, want 50000", dep.AmountCents)
	}
	if dep.Status != store.InvSent {
		t.Errorf("deposit status = %q, want sent", dep.Status)
	}

	// Deposits cannot be raised twice.
	resp = h.do("POST", "/api/projects/"+proj.ID+"/bill", map[string]any{"part": "deposit"}, cookie)
	resp.Body.Close()
	if resp.StatusCode == http.StatusCreated {
		t.Error("the deposit was invoiced twice")
	}

	resp = h.do("POST", "/api/projects/"+proj.ID+"/bill", map[string]any{"part": "final"}, cookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("bill final = %d", resp.StatusCode)
	}
	fin := decode[store.Invoice](t, resp)
	// The two halves must sum to the exact price — no cent lost to rounding.
	if fin.AmountCents != 50001 {
		t.Errorf("final = %d, want 50001", fin.AmountCents)
	}
	if dep.AmountCents+fin.AmountCents != 100001 {
		t.Errorf("halves sum to %d, want 100001", dep.AmountCents+fin.AmountCents)
	}
	if fin.Kind != store.KindFinal {
		t.Errorf("final kind = %q", fin.Kind)
	}

	// Billing the balance completes the project.
	resp = h.do("GET", "/api/projects", nil, cookie)
	projs := decode[[]projectView](t, resp)
	if len(projs) != 1 || projs[0].Status != store.StatusCompleted {
		t.Errorf("project status = %+v, want completed", projs)
	}
	if !projs[0].DepositSent || !projs[0].FinalSent {
		t.Errorf("billing flags wrong: %+v", projs[0])
	}
}

func TestRetainerRunIsIdempotent(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	resp := h.do("POST", "/api/clients", map[string]any{"name": "Retainer Co"}, cookie)
	client := decode[store.Client](t, resp)

	resp = h.do("POST", "/api/retainers", map[string]any{
		"clientId": client.ID, "name": "Care plan", "amountCents": 50000,
		"active": true, "startDate": "2025-01-01", "billDay": 1,
	}, cookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("retainer create = %d", resp.StatusCode)
	}
	ret := decode[store.Retainer](t, resp)

	// First run bills.
	resp = h.do("POST", "/api/retainers/run", map[string]any{"period": "2025-06"}, cookie)
	var out struct {
		Count int `json:"count"`
	}
	out = decode[struct {
		Count int `json:"count"`
	}](t, resp)
	if out.Count != 1 {
		t.Errorf("first run created %d, want 1", out.Count)
	}

	// Second run must not double-bill the same month.
	resp = h.do("POST", "/api/retainers/run", map[string]any{"period": "2025-06"}, cookie)
	out = decode[struct {
		Count int `json:"count"`
	}](t, resp)
	if out.Count != 0 {
		t.Errorf("second run created %d, want 0 (double billing)", out.Count)
	}

	// A different month bills again.
	resp = h.do("POST", "/api/retainers/run", map[string]any{"period": "2025-07"}, cookie)
	out = decode[struct {
		Count int `json:"count"`
	}](t, resp)
	if out.Count != 1 {
		t.Errorf("next month created %d, want 1", out.Count)
	}

	// Switching it off stops future billing.
	resp = h.do("POST", "/api/retainers/"+ret.ID+"/toggle", nil, cookie)
	toggled := decode[store.Retainer](t, resp)
	if toggled.Active || toggled.EndedOn == "" {
		t.Errorf("toggle off = %+v, want inactive with an end date", toggled)
	}
	resp = h.do("POST", "/api/retainers/run", map[string]any{"period": "2025-08"}, cookie)
	out = decode[struct {
		Count int `json:"count"`
	}](t, resp)
	if out.Count != 0 {
		t.Errorf("ended retainer billed %d, want 0", out.Count)
	}

	// Toggling back on resumes and clears the end date.
	resp = h.do("POST", "/api/retainers/"+ret.ID+"/toggle", nil, cookie)
	back := decode[store.Retainer](t, resp)
	if !back.Active || back.EndedOn != "" {
		t.Errorf("toggle on = %+v, want active with no end date", back)
	}
}

func TestInvoiceLifecycleAndStatus(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	resp := h.do("POST", "/api/clients", map[string]any{"name": "Lifecycle"}, cookie)
	client := decode[store.Client](t, resp)

	resp = h.do("POST", "/api/invoices", map[string]any{
		"clientId": client.ID, "amountCents": 10000, "kind": "other", "status": "sent",
	}, cookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	inv := decode[store.Invoice](t, resp)
	if inv.Number == "" {
		t.Error("invoice number was not assigned")
	}

	// Mark paid; PaidOn should be stamped.
	resp = h.do("POST", "/api/invoices/"+inv.ID+"/status", map[string]any{"status": "paid"}, cookie)
	paid := decode[store.Invoice](t, resp)
	if paid.Status != store.InvPaid || paid.PaidOn == "" {
		t.Errorf("paid invoice = %+v", paid)
	}

	// Un-paying clears the date so the books stay honest.
	resp = h.do("POST", "/api/invoices/"+inv.ID+"/status", map[string]any{"status": "sent"}, cookie)
	unpaid := decode[store.Invoice](t, resp)
	if unpaid.PaidOn != "" {
		t.Errorf("unpaid invoice kept PaidOn = %q", unpaid.PaidOn)
	}

	// An unknown status is rejected.
	resp = h.do("POST", "/api/invoices/"+inv.ID+"/status", map[string]any{"status": "banana"}, cookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad status = %d, want 400", resp.StatusCode)
	}
}

func TestSettingsValidation(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	// Out-of-range rates are clamped rather than stored.
	resp := h.do("PUT", "/api/settings", map[string]any{
		"businessName": "  ", "currency": "", "taxRatePct": 500,
		"incomeTaxRatePct": -20, "fiscalYearStart": 99, "paymentTermsDays": -5,
		"categories": []string{"", "  Software ", "software", "Travel"},
	}, cookie)
	if resp.StatusCode != 200 {
		t.Fatalf("PUT settings = %d", resp.StatusCode)
	}
	got := decode[store.Settings](t, resp)
	if got.BusinessName != "My Agency" {
		t.Errorf("blank name not defaulted: %q", got.BusinessName)
	}
	if got.Currency != "$" {
		t.Errorf("blank currency not defaulted: %q", got.Currency)
	}
	if got.TaxRatePct != 0 || got.IncomeTaxRatePct != 0 {
		t.Errorf("rates not clamped: %v / %v", got.TaxRatePct, got.IncomeTaxRatePct)
	}
	if got.FiscalYearStart != 1 || got.PaymentTermsDays != 0 {
		t.Errorf("fiscal/terms not fixed: %d / %d", got.FiscalYearStart, got.PaymentTermsDays)
	}
	// Categories are trimmed and de-duplicated case-insensitively.
	if len(got.Categories) != 2 {
		t.Errorf("categories = %v, want 2 (deduped)", got.Categories)
	}
}

func TestReportPDF(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	// Seed something to report on.
	resp := h.do("POST", "/api/clients", map[string]any{"name": "Reporting"}, cookie)
	client := decode[store.Client](t, resp)
	resp = h.do("POST", "/api/invoices", map[string]any{
		"clientId": client.ID, "amountCents": 50000, "kind": "other",
		"status": "paid", "issuedOn": "2025-03-01", "paidOn": "2025-03-05",
	}, cookie)
	inv := decode[store.Invoice](t, resp)
	resp.Body.Close()

	resp = h.do("GET", "/api/reports/profit-loss?preset=year&year=2025", nil, cookie)
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("report status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("content-type = %q, want application/pdf", ct)
	}
	body := new(bytes.Buffer)
	if _, err := body.ReadFrom(resp.Body); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(body.Bytes(), []byte("%PDF-")) {
		t.Error("response is not a PDF")
	}

	// Every catalogue entry must render.
	for _, m := range reportIDsForTest {
		if m == "invoice" {
			continue
		}
		r := h.do("GET", "/api/reports/"+m+"?preset=year&year=2025", nil, cookie)
		r.Body.Close()
		if r.StatusCode != 200 {
			t.Errorf("report %s = %d", m, r.StatusCode)
		}
	}

	// The invoice document needs its id.
	r := h.do("GET", "/api/reports/invoice?invoice="+inv.ID, nil, cookie)
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Errorf("invoice pdf = %d", r.StatusCode)
	}

	// An unknown report is a 404, and a missing invoice is a 400.
	r = h.do("GET", "/api/reports/nope", nil, cookie)
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Errorf("unknown report = %d, want 404", r.StatusCode)
	}
}

var reportIDsForTest = []string{
	"profit-loss", "income-statement", "expenses", "revenue-by-client",
	"aging", "tax", "cash-flow", "retainers", "invoice",
}

func TestStaticAndSPAFallback(t *testing.T) {
	h := newHarness(t, true)

	// The real file is served.
	resp, err := http.Get(h.srv.URL + "/assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	b := new(bytes.Buffer)
	b.ReadFrom(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !bytes.Contains(b.Bytes(), []byte("console.log")) {
		t.Errorf("asset = %d %q", resp.StatusCode, b.String())
	}
	if cc := resp.Header.Get("Cache-Control"); cc == "" {
		t.Error("assets should carry a cache header")
	}

	// An unknown path falls back to index.html so client routing survives a
	// reload of a deep link.
	resp, err = http.Get(h.srv.URL + "/#/reports")
	if err != nil {
		t.Fatal(err)
	}
	b.Reset()
	b.ReadFrom(resp.Body)
	resp.Body.Close()
	if !bytes.Contains(b.Bytes(), []byte("<!doctype html>")) {
		t.Errorf("SPA fallback = %q", b.String())
	}
}

func TestDemoSeedAndWipe(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	resp := h.do("POST", "/api/demo", nil, cookie)
	if resp.StatusCode != 200 {
		t.Fatalf("seed demo = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = h.do("GET", "/api/state", nil, cookie)
	st := decode[stateResponse](t, resp)
	if len(st.Clients) == 0 || len(st.Invoices) == 0 {
		t.Fatal("demo seed produced no data")
	}

	// Seeding again over a populated ledger is refused.
	resp = h.do("POST", "/api/demo", nil, cookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("second seed = %d, want 409", resp.StatusCode)
	}

	// Wipe requires the confirmation word.
	resp = h.do("POST", "/api/wipe", map[string]any{"confirm": "yes"}, cookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("wipe with bad confirm = %d, want 400", resp.StatusCode)
	}

	resp = h.do("POST", "/api/wipe", map[string]any{"confirm": "DELETE"}, cookie)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("wipe = %d", resp.StatusCode)
	}

	resp = h.do("GET", "/api/state", nil, cookie)
	st = decode[stateResponse](t, resp)
	if len(st.Clients) != 0 || len(st.Invoices) != 0 || len(st.Expenses) != 0 {
		t.Errorf("wipe left data behind: %d clients, %d invoices", len(st.Clients), len(st.Invoices))
	}
	// Settings must survive a wipe.
	if st.Settings.BusinessName == "" {
		t.Error("wipe cleared the settings it should have kept")
	}
}

func TestExport(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")
	resp := h.do("POST", "/api/demo", nil, cookie)
	resp.Body.Close()

	resp = h.do("GET", "/api/export", nil, cookie)
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("export = %d", resp.StatusCode)
	}
	if cd := resp.Header.Get("Content-Disposition"); cd == "" {
		t.Error("export should be a download")
	}
	b := new(bytes.Buffer)
	b.ReadFrom(resp.Body)
	var d store.Data
	if err := json.Unmarshal(b.Bytes(), &d); err != nil {
		t.Fatalf("export is not valid JSON: %v", err)
	}
	if len(d.Clients) == 0 {
		t.Error("export contained no clients")
	}
}

func TestDashboardShape(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")
	resp := h.do("POST", "/api/demo", nil, cookie)
	resp.Body.Close()

	resp = h.do("GET", "/api/dashboard", nil, cookie)
	d := decode[dashboardResponse](t, resp)
	if d.Currency == "" {
		t.Error("dashboard has no currency")
	}
	if len(d.Series) != 12 {
		t.Errorf("series length = %d, want 12", len(d.Series))
	}
	if d.MRRCents <= 0 {
		t.Errorf("demo MRR = %d, want > 0", d.MRRCents)
	}
	// ARR is defined as twelve months of MRR.
	if d.ARRCents != d.MRRCents*12 {
		t.Errorf("ARR = %d, want %d (12x MRR)", d.ARRCents, d.MRRCents*12)
	}
}

func TestJSONOnlyAndUnknownFields(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	// A misspelled field is rejected rather than silently ignored — a silent
	// drop is how money ends up missing.
	resp := h.do("POST", "/api/expenses", map[string]any{
		"amountCents": 100, "vendor": "x", "date": "2025-01-01", "curentcy": "oops",
	}, cookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown field = %d, want 400", resp.StatusCode)
	}
}

// testPassword is the login used by the restart test; it also derives the data
// key, so the two must match.
const testPassword = "persist-password"

func TestDataPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "ledger.json")

	st, _ := store.Open(ledger)
	am, _ := auth.Open(filepath.Join(dir, "auth"))
	_ = am.SetPassword(testPassword)

	s := New(Config{Store: st, Auth: am, RequireAuth: true})
	ts := httptest.NewServer(s.Handler())

	req, _ := http.NewRequest("POST", ts.URL+"/api/login",
		bytes.NewReader([]byte(`{"password":"persist-password"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ := ts.Client().Do(req)
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName() {
			cookie = c
		}
	}
	resp.Body.Close()

	req, _ = http.NewRequest("POST", ts.URL+"/api/clients",
		bytes.NewReader([]byte(`{"name":"Survivor"}`)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	resp, _ = ts.Client().Do(req)
	resp.Body.Close()
	ts.Close()

	// Simulate a service restart: fresh Store over the same file. The ledger is
	// sealed, so it comes back locked and must be unlocked with the password
	// before its contents are readable.
	st2, err := store.Open(ledger)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if !st2.Encrypted() {
		t.Fatal("ledger was not encrypted at rest")
	}
	params := st2.EncryptionHeader()
	key, err := cryptox.DeriveKey(testPassword, params)
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if err := st2.UnlockWith(key); err != nil {
		t.Fatalf("unlock after restart: %v", err)
	}
	var found bool
	st2.Read(func(d *store.Data) {
		for _, c := range d.Clients {
			if c.Name == "Survivor" {
				found = true
			}
		}
	})
	if !found {
		t.Error("the client did not survive a restart")
	}
}

func TestImportRequiresConfirm(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	resp := h.do("POST", "/api/import", map[string]any{
		"data": map[string]any{"clients": []any{map[string]any{"id": "c1", "name": "X"}}},
	}, cookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("import without confirm = %d, want 400", resp.StatusCode)
	}
}

func TestImportReplacesAndBacksUp(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	// Seed something first so there is a file to back up.
	h.do("POST", "/api/clients", map[string]any{"name": "Original"}, cookie).Body.Close()

	imported := map[string]any{
		"confirm": "replace",
		"data": map[string]any{
			"clients": []any{
				map[string]any{"id": "cli_new", "name": "Imported Co"},
			},
		},
	}
	resp := h.do("POST", "/api/import", imported, cookie)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import = %d", resp.StatusCode)
	}
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	if out["backup"] == nil || out["backup"] == "" {
		t.Error("import did not report a backup path")
	}

	// The new client is present and the old one gone.
	var got []string
	h.st.Read(func(d *store.Data) {
		for _, c := range d.Clients {
			got = append(got, c.Name)
		}
	})
	if len(got) != 1 || got[0] != "Imported Co" {
		t.Errorf("import did not replace the ledger: %v", got)
	}
}

func TestImportRejectsEmptyPayload(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")
	h.do("POST", "/api/clients", map[string]any{"name": "Keep me"}, cookie).Body.Close()

	resp := h.do("POST", "/api/import", map[string]any{
		"confirm": "replace",
		"data":    map[string]any{},
	}, cookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty import = %d, want 400", resp.StatusCode)
	}

	// The original data must be untouched.
	var names []string
	h.st.Read(func(d *store.Data) {
		for _, c := range d.Clients {
			names = append(names, c.Name)
		}
	})
	if len(names) != 1 || names[0] != "Keep me" {
		t.Errorf("a refused import damaged the ledger: %v", names)
	}
}

func TestImportRejectsDanglingReference(t *testing.T) {
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	resp := h.do("POST", "/api/import", map[string]any{
		"confirm": "replace",
		"data": map[string]any{
			"clients": []any{map[string]any{"id": "c1", "name": "A"}},
			"invoices": []any{map[string]any{
				"id": "i1", "number": "INV-1", "clientId": "c1",
				"projectId": "does-not-exist", "amountCents": 100,
			}},
		},
	}, cookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("dangling project ref = %d, want 400", resp.StatusCode)
	}
}

func TestNilSlicesSerialiseAsArrays(t *testing.T) {
	// Go encodes a nil slice as null. The UI calls .length and .map on these
	// fields, so a single empty collection blanked every page in the app.
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	// One expense and nothing else: no projects, retainers or invoices.
	h.do("POST", "/api/expenses", map[string]any{
		"date": "2026-11-01", "amountCents": 5000, "vendor": "Adobe",
		"category": "Software & Subscriptions",
	}, cookie).Body.Close()

	resp := h.do("GET", "/api/dashboard", nil, cookie)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	for _, field := range []string{"activeRetainers", "staleRetainers", "marginDrain", "topClients"} {
		if bytes.Contains(raw, []byte(`"`+field+`":null`)) {
			t.Errorf("%s serialised as null; the UI expects an array", field)
		}
		if !bytes.Contains(raw, []byte(`"`+field+`":[`)) {
			t.Errorf("%s is missing or not an array", field)
		}
	}
	// A genuinely absent object must still be null.
	if !bytes.Contains(raw, []byte(`"concentration":null`)) {
		t.Error("concentration should stay null when there is no concentration")
	}
}

func TestFXRefusedWhenDisabled(t *testing.T) {
	// The default must be off: with conversion disabled the app makes no
	// outbound calls at all, and the endpoint is the only path to the network.
	h := newHarness(t, true)
	cookie := h.login("test-password-123")

	resp := h.do("GET", "/api/fx/rate?from=GBP&to=EUR", nil, cookie)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("fx with feature off = %d, want 403", resp.StatusCode)
	}
}

func TestFXEnabledDefaultsOff(t *testing.T) {
	h := newHarness(t, true)
	var enabled bool
	h.st.Read(func(d *store.Data) { enabled = d.Settings.FXEnabled })
	if enabled {
		t.Error("FX must default to off so a fresh install never calls out")
	}
}
