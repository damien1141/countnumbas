// Package store owns Countnumbas' on-disk state: one JSON document holding
// clients, projects, retainers, invoices and expenses, plus the settings and
// document counters. Every write goes through a temp file + rename so a crash
// mid-save can never leave a half-written ledger on disk.
//
// Money is stored as integer cents everywhere (int64). Floats never touch a
// monetary value — 0.1+0.2 debt is exactly the kind of bug that makes an
// accounting tool untrustworthy.
package store

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"countnumbas/internal/crypto"
)

// ErrNotFound is returned by every lookup-by-id helper.
var ErrNotFound = errors.New("not found")

// DataVersion is bumped when the on-disk shape changes; Load fills defaults
// for older documents rather than refusing to open them.
const DataVersion = 1

// Settings is the business profile stamped onto every document and PDF.
type Settings struct {
	BusinessName string `json:"businessName"`
	OwnerName    string `json:"ownerName"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	Address      string `json:"address"`
	TaxID        string `json:"taxId"`
	Website      string `json:"website"`
	Currency     string `json:"currency"` // ISO-ish symbol, e.g. "€", "$", "£"
	CurrencyCode string `json:"currencyCode"`
	// TaxRatePct is the sales/income tax rate applied to new invoices and
	// used by the tax summary report. 0 disables tax lines.
	TaxRatePct float64 `json:"taxRatePct"`
	// IncomeTaxRatePct is the owner's estimated income-tax rate, used only to
	// project a set-aside figure in the tax report.
	IncomeTaxRatePct float64  `json:"incomeTaxRatePct"`
	FiscalYearStart  int      `json:"fiscalYearStart"` // 1-12, month the books start
	InvoicePrefix    string   `json:"invoicePrefix"`
	PaymentTermsDays int      `json:"paymentTermsDays"`
	Categories       []string `json:"categories"`
	// Theme mirrors the GUI's last choice so the first paint is right.
	Theme string `json:"theme"`
	// PDFStyle selects the look of exported documents: "classic" (plain, the
	// default) or "kami" (editorial). Kept separate from Theme so a dark GUI
	// can still export the plain paper statements an accountant expects.
	PDFStyle string `json:"pdfStyle"`
	// FXEnabled turns on currency conversion for entry forms. Off by default:
	// with it off the app makes no outbound network calls at all.
	FXEnabled bool `json:"fxEnabled"`
	// HourlyRateCents is the rate the studio wants to earn. It is a target, not
	// a billing rule: it is used to compare what a job actually paid per hour
	// against what the work is worth.
	HourlyRateCents int64 `json:"hourlyRateCents"`
}

// Client is a customer of the agency.
type Client struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Company   string    `json:"company"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Address   string    `json:"address"`
	TaxID     string    `json:"taxId"`
	Notes     string    `json:"notes"`
	Tags      []string  `json:"tags"`
	Archived  bool      `json:"archived"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt,omitempty"`
	// LastChanged names the request that last altered this record.
	LastChanged string `json:"lastChanged,omitempty"`
}

// Project statuses.
const (
	StatusLead      = "lead"
	StatusActive    = "active"
	StatusCompleted = "completed"
	StatusCancelled = "cancelled"
)

// Project is a piece of client work with a fixed price, normally billed in
// halves: a deposit on start, the balance on completion.
type Project struct {
	ID          string `json:"id"`
	ClientID    string `json:"clientId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"priceCents"`
	// RateCents overrides Settings.HourlyRateCents for this project only.
	// Zero means "use the studio rate".
	RateCents    int64        `json:"rateCents"`
	Status       string       `json:"status"`
	StartDate    string       `json:"startDate"` // YYYY-MM-DD
	EndDate      string       `json:"endDate"`
	Notes        string       `json:"notes"`
	PriceHistory []PricePoint `json:"priceHistory,omitempty"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt,omitempty"`
	LastChanged  string       `json:"lastChanged,omitempty"`
}

// ProjectHistoryValue returns the quoted fee that applied on a date.
func (p Project) HistoryValue(date string) int64 {
	if len(p.PriceHistory) == 0 {
		return p.PriceCents
	}
	best := p.PriceHistory[0].AmountCents
	for _, point := range p.PriceHistory {
		if point.Date <= date {
			best = point.AmountCents
		}
	}
	return best
}

// Retainer is a recurring monthly fee for a client. Turning it off (Active =
// false, EndedOn set) stops future months without deleting the history.
type Retainer struct {
	ID          string `json:"id"`
	ClientID    string `json:"clientId"`
	Name        string `json:"name"`
	AmountCents int64  `json:"amountCents"`
	Active      bool   `json:"active"`
	StartDate   string `json:"startDate"`
	EndedOn     string `json:"endedOn"`
	BillDay     int    `json:"billDay"` // day of month the invoice is due
	Notes       string `json:"notes"`
	// PriceHistory is the dated sequence of monthly amounts. The current
	// AmountCents is always the last point, so old reports can still say what
	// the client actually paid at the time.
	PriceHistory []PricePoint `json:"priceHistory,omitempty"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt,omitempty"`
	// LastChanged names the request that last altered this record.
	LastChanged string `json:"lastChanged,omitempty"`
}

// RetainerHistoryValue returns the monthly amount that applied on a date.
func (r Retainer) HistoryValue(date string) int64 {
	if len(r.PriceHistory) == 0 {
		return r.AmountCents
	}
	best := r.PriceHistory[0].AmountCents
	for _, p := range r.PriceHistory {
		if p.Date <= date {
			best = p.AmountCents
		}
	}
	return best
}

// RetainerChanges counts recorded price changes (excluding the initial point).
func (r Retainer) RetainerChanges() int {
	if len(r.PriceHistory) <= 1 {
		return 0
	}
	return len(r.PriceHistory) - 1
}

// Invoice kinds — drives which report bucket the revenue lands in.
const (
	KindDeposit  = "deposit"
	KindFinal    = "final"
	KindRetainer = "retainer"
	KindOther    = "other"
)

// Invoice statuses.
const (
	InvDraft = "draft"
	InvSent  = "sent"
	InvPaid  = "paid"
	InvVoid  = "void"
)

// Invoice is a billing document. AmountCents is the pre-tax total; TaxCents is
// computed at issue time and kept so a later rate change never rewrites
// history.
type Invoice struct {
	ID          string    `json:"id"`
	Number      string    `json:"number"`
	ClientID    string    `json:"clientId"`
	ProjectID   string    `json:"projectId"`
	RetainerID  string    `json:"retainerId"`
	Kind        string    `json:"kind"`
	Period      string    `json:"period"` // YYYY-MM for retainer invoices
	Description string    `json:"description"`
	AmountCents int64     `json:"amountCents"`
	TaxCents    int64     `json:"taxCents"`
	Status      string    `json:"status"`
	IssuedOn    string    `json:"issuedOn"`
	DueOn       string    `json:"dueOn"`
	PaidOn      string    `json:"paidOn"`
	Method      string    `json:"method"`
	Notes       string    `json:"notes"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Total returns the invoice gross (net + tax).
func (i Invoice) Total() int64 { return i.AmountCents + i.TaxCents }

// Expense is a cost the business incurred.
type Expense struct {
	ID          string `json:"id"`
	Date        string `json:"date"`
	Category    string `json:"category"`
	Vendor      string `json:"vendor"`
	Description string `json:"description"`
	AmountCents int64  `json:"amountCents"`
	TaxCents    int64  `json:"taxCents"`
	ClientID    string `json:"clientId"`
	Billable    bool   `json:"billable"`
	Recurring   bool   `json:"recurring"`
	// OriginalCurrency and OriginalCents preserve what the invoice actually said
	// when an expense was entered in another currency. AmountCents is always the
	// home-currency value, so every total stays in one currency.
	OriginalCurrency string  `json:"originalCurrency,omitempty"`
	OriginalCents    int64   `json:"originalCents,omitempty"`
	FXRate           float64 `json:"fxRate,omitempty"`
	// RecurEvery is how often the recurring charge lands: month, quarter, year.
	// Empty on a non-recurring expense, and treated as monthly on old records
	// that only carry the boolean.
	RecurEvery string `json:"recurEvery,omitempty"`
	Deductible bool   `json:"deductible"`
	Method     string `json:"method"`
	Reference  string `json:"reference"`
	// ProjectID attributes this cost to a specific job, which is what makes
	// per-project profitability possible. Empty means overhead: the cost is
	// real but belongs to the business, not to any one piece of work.
	ProjectID string    `json:"projectId"`
	CreatedAt time.Time `json:"createdAt"`
}

// PricePoint is one dated value in a price history. Price points are appended
// never edited — the journal records corrections separately.
type PricePoint struct {
	Date        string `json:"date"`
	AmountCents int64  `json:"amountCents"`
	Note        string `json:"note,omitempty"`
}

// TimeEntry is a block of time logged against a project.
//
// Minutes are stored as an integer rather than fractional hours for the same
// reason money is stored in cents: a timesheet that accumulates 0.1-hour
// rounding errors is not a timesheet anyone can bill from.
type TimeEntry struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Date      string    `json:"date"`
	Minutes   int       `json:"minutes"`
	Note      string    `json:"note"`
	Billable  bool      `json:"billable"`
	CreatedAt time.Time `json:"createdAt"`
}

// Counters hands out sequential invoice numbers.
type Counters struct {
	Invoice int `json:"invoice"`
}

// Data is the whole ledger.
type Data struct {
	Version   int         `json:"version"`
	Settings  Settings    `json:"settings"`
	Clients   []Client    `json:"clients"`
	Projects  []Project   `json:"projects"`
	Retainers []Retainer  `json:"retainers"`
	Invoices  []Invoice   `json:"invoices"`
	Expenses  []Expense   `json:"expenses"`
	Time      []TimeEntry `json:"time"`
	Counters  Counters    `json:"counters"`
}

// Store is the concurrency-safe handle on the ledger file.
type Store struct {
	mu      sync.RWMutex
	path    string
	data    Data
	journal *Journal
	// source is set by the server before a mutation so the journal can name
	// the request that made it. Guarded by mu together with the data.
	source string
	// keys holds the in-memory encryption key. Never written to disk.
	keys keyring
}

// SetJournal attaches an append-only change journal. It must be called before
// any writes; attaching it later would create a gap in the trail.
func (s *Store) SetJournal(j *Journal) {
	s.mu.Lock()
	s.journal = j
	s.mu.Unlock()
}

// SetSource records the request path that will be blamed for the next write.
// It is set by the API middleware; a nil journal makes this a no-op.
func (s *Store) SetSource(source string) { s.source = source }

// Journal returns the audit trail, or nil when this Store was opened without
// one (tests that do not care about history).
func (s *Store) Journal() *Journal { return s.journal }

// DefaultCategories seeds a freelancer-shaped chart of accounts.
var DefaultCategories = []string{
	"Software & Subscriptions",
	"Hosting & Domains",
	"Hardware",
	"Office & Supplies",
	"Contractors",
	"Marketing",
	"Travel",
	"Meals",
	"Professional Fees",
	"Insurance",
	"Bank & Payment Fees",
	"Training",
	"Utilities",
	"Other",
}

// NewSettings returns the defaults a fresh install starts with.
func NewSettings() Settings {
	return Settings{
		BusinessName:     "My Agency",
		Currency:         "$",
		CurrencyCode:     "USD",
		FiscalYearStart:  1,
		InvoicePrefix:    "INV",
		PaymentTermsDays: 14,
		Categories:       append([]string{}, DefaultCategories...),
		Theme:            "light",
		PDFStyle:         "classic",
	}
}

// Open loads the ledger at path, creating it (and its directory) if missing.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		// An encrypted ledger cannot be opened without a password, so we start
		// locked with empty data and let UnlockWith fill it in.
		if crypto.IsEncrypted(raw) {
			s.keys.encrypted = true
			break
		}
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	case os.IsNotExist(err):
		s.data = Data{Version: DataVersion, Settings: NewSettings()}
		if err := s.save(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	s.applyDefaults()
	return s, nil
}

// applyDefaults backfills fields missing from an older document, so opening a
// v1 file written by a previous build never yields an empty category list.
// applyDefaultsLocked is applyDefaults for callers already holding the lock.
func (s *Store) applyDefaultsLocked() { s.applyDefaults() }

func (s *Store) applyDefaults() {
	if s.data.Version == 0 {
		s.data.Version = DataVersion
	}
	if len(s.data.Settings.Categories) == 0 {
		s.data.Settings.Categories = append([]string{}, DefaultCategories...)
	}
	if s.data.Settings.Currency == "" {
		s.data.Settings.Currency = "$"
	}
	if s.data.Settings.CurrencyCode == "" {
		s.data.Settings.CurrencyCode = "USD"
	}
	if s.data.Settings.InvoicePrefix == "" {
		s.data.Settings.InvoicePrefix = "INV"
	}
	if s.data.Settings.PaymentTermsDays == 0 {
		s.data.Settings.PaymentTermsDays = 14
	}
	if s.data.Settings.FiscalYearStart < 1 || s.data.Settings.FiscalYearStart > 12 {
		s.data.Settings.FiscalYearStart = 1
	}
	if s.data.Settings.Theme != "dark" {
		s.data.Settings.Theme = "light"
	}
	if s.data.Settings.PDFStyle != "kami" {
		s.data.Settings.PDFStyle = "classic"
	}
	if s.data.Settings.HourlyRateCents < 0 {
		s.data.Settings.HourlyRateCents = 0
	}
}

// Read runs fn with a read lock held. fn must not retain the Data.
func (s *Store) Read(fn func(*Data)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(&s.data)
}

// Write runs fn against a copy of the ledger and only commits it when fn
// succeeds. Running on a copy matters: a handler that appends and then
// rejects (a duplicate invoice, a client with history) must leave the live
// ledger exactly as it was, not partially mutated with a failed save.
func (s *Store) Write(fn func(*Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.data.clone()
	if err := fn(&next); err != nil {
		return err // rejected writes never enter the journal
	}
	prev := s.data
	source := s.source
	s.source = ""

	// Stamp every record that actually changed. Stamping happens on the copy
	// that is about to be committed, so a rejected write leaves no trace.
	if source != "" {
		now := time.Now()
		stamp(&prev, &next, source, now)
	}

	// Capture diffs BEFORE committing. If the save fails, nothing is recorded:
	// the journal must describe what actually reached disk, not what was tried.
	changes := collectChanges(&prev, &next)
	for i := range changes {
		changes[i].Source = source
		changes[i].At = time.Now()
	}

	s.data = next
	if err := s.save(); err != nil {
		s.data = prev // keep memory and disk in agreement
		return err
	}

	if s.journal != nil {
		for _, c := range changes {
			if c.Action == "" {
				continue
			}
			if _, err := s.journal.Append(c); err != nil {
				// The ledger is saved but the journal write failed. There is no
				// safe way to pretend it succeeded, so surface it loudly: the
				// caller sees the error and the server logs it.
				return fmt.Errorf("ledger saved but audit journal failed: %w", err)
			}
		}
	}
	return nil
}

// clone deep-copies the ledger so a copy-on-write mutation cannot alias the
// live slices. The Settings struct is copied by value, but its Categories
// slice is shared until it is re-sliced, so it is copied too.
func (d Data) clone() Data {
	out := d
	out.Settings.Categories = append([]string(nil), d.Settings.Categories...)
	out.Clients = append([]Client(nil), d.Clients...)
	out.Projects = append([]Project(nil), d.Projects...)
	out.Retainers = append([]Retainer(nil), d.Retainers...)
	out.Invoices = append([]Invoice(nil), d.Invoices...)
	out.Expenses = append([]Expense(nil), d.Expenses...)
	out.Time = append([]TimeEntry(nil), d.Time...)
	return out
}

// Snapshot returns a deep-ish copy of the ledger for report building, so
// aggregation never runs while a writer is blocked.
func (s *Store) Snapshot() Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.data
	out.Clients = append([]Client(nil), s.data.Clients...)
	out.Projects = append([]Project(nil), s.data.Projects...)
	out.Retainers = append([]Retainer(nil), s.data.Retainers...)
	out.Invoices = append([]Invoice(nil), s.data.Invoices...)
	out.Expenses = append([]Expense(nil), s.data.Expenses...)
	out.Time = append([]TimeEntry(nil), s.data.Time...)
	return out
}

// save writes atomically: temp file in the same directory, fsync, rename.
func (s *Store) save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	buf, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}

	// Seal before writing when encryption is enabled. Refusing to write a
	// plaintext file over an encrypted one matters: a silent downgrade would
	// quietly empty the vault.
	s.keys.mu.RLock()
	key := s.keys.key
	params := s.keys.params
	encrypted := s.keys.encrypted
	s.keys.mu.RUnlock()

	if encrypted {
		if len(key) == 0 {
			return ErrLocked
		}
		buf, err = crypto.Encrypt(key, buf, params)
		if err != nil {
			return fmt.Errorf("encrypt ledger: %w", err)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".countnumbas-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // no-op after a successful rename
	if _, err := tmp.Write(buf); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, s.path)
}

// ---------------------------------------------------------------------------
// ID generation
// ---------------------------------------------------------------------------

// NewID makes a short, sortable id: unix-millis in base36, then four random
// bytes. The time prefix keeps ids roughly ordered in JSON; the random suffix
// is what actually guarantees uniqueness — an earlier counter-based scheme
// wrapped after 1000 ids and could collide within one millisecond.
func NewID(prefix string) string {
	var rnd [4]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		// crypto/rand failing is not recoverable in a meaningful way here;
		// fall back to the clock so the id is still unique-enough to proceed.
		binary.BigEndian.PutUint32(rnd[:], uint32(time.Now().UnixNano()))
	}
	return prefix + "_" + strconv36(time.Now().UnixMilli()) + hex.EncodeToString(rnd[:])
}

func strconv36(v int64) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	if v == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = digits[v%36]
		v /= 36
	}
	return string(b[i:])
}

// ---------------------------------------------------------------------------
// Lookup helpers
// ---------------------------------------------------------------------------

// Client returns the client with the given id.
func (d *Data) Client(id string) (Client, bool) {
	for _, c := range d.Clients {
		if c.ID == id {
			return c, true
		}
	}
	return Client{}, false
}

// ClientName resolves an id to a display name, or "—" when unknown.
func (d *Data) ClientName(id string) string {
	if c, ok := d.Client(id); ok {
		if c.Company != "" {
			return c.Company
		}
		return c.Name
	}
	return "—"
}

// Project returns the project with the given id.
func (d *Data) Project(id string) (Project, bool) {
	for _, p := range d.Projects {
		if p.ID == id {
			return p, true
		}
	}
	return Project{}, false
}

// Retainer returns the retainer with the given id.
func (d *Data) Retainer(id string) (Retainer, bool) {
	for _, r := range d.Retainers {
		if r.ID == id {
			return r, true
		}
	}
	return Retainer{}, false
}

// Invoice returns the invoice with the given id.
func (d *Data) Invoice(id string) (Invoice, bool) {
	for _, i := range d.Invoices {
		if i.ID == id {
			return i, true
		}
	}
	return Invoice{}, false
}

// TimeEntry returns the time entry with the given id.
func (d *Data) TimeEntry(id string) (TimeEntry, bool) {
	for _, t := range d.Time {
		if t.ID == id {
			return t, true
		}
	}
	return TimeEntry{}, false
}

// Expense returns the expense with the given id.
func (d *Data) Expense(id string) (Expense, bool) {
	for _, e := range d.Expenses {
		if e.ID == id {
			return e, true
		}
	}
	return Expense{}, false
}

// NextInvoiceNumber formats the next sequential invoice number, e.g. INV-0007.
func (d *Data) NextInvoiceNumber() string {
	prefix := d.Settings.InvoicePrefix
	if prefix == "" {
		prefix = "INV"
	}
	return fmt.Sprintf("%s-%04d", prefix, d.Counters.Invoice+1)
}

// SortInvoicesNewestFirst orders invoices by issue date then number, newest
// first — the order the UI and reports both expect.
func SortInvoicesNewestFirst(list []Invoice) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].IssuedOn != list[j].IssuedOn {
			return list[i].IssuedOn > list[j].IssuedOn
		}
		return list[i].Number > list[j].Number
	})
}

// SortExpensesNewestFirst orders expenses by date descending.
func SortExpensesNewestFirst(list []Expense) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].Date > list[j].Date })
}

// Normalize trims whitespace on the free-text fields a human types.
func (c *Client) Normalize() {
	c.Name = strings.TrimSpace(c.Name)
	c.Company = strings.TrimSpace(c.Company)
	c.Email = strings.TrimSpace(c.Email)
}

// Recurrence intervals a recurring expense can use.
const (
	RecurMonthly   = "month"
	RecurQuarterly = "quarter"
	RecurYearly    = "year"
)

// PerMonthCents converts this expense's amount into a monthly cost, so
// different intervals can be compared and summed in the forecast.
//
// A quarterly bill of 300 is 100/month; a yearly bill of 1200 is also
// 100/month. Non-recurring expenses contribute nothing.
func (e Expense) PerMonthCents() int64 {
	if !e.Recurring {
		return 0
	}
	switch e.RecurEvery {
	case RecurQuarterly:
		return e.AmountCents / 3
	case RecurYearly:
		return e.AmountCents / 12
	default:
		// Month, or a legacy record with only the boolean set.
		return e.AmountCents
	}
}
