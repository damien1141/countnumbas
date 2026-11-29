package store

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestOpenCreatesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "ledger.json")

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("ledger file was not created: %v", err)
	}
	s.Read(func(d *Data) {
		if d.Version != DataVersion {
			t.Errorf("version = %d, want %d", d.Version, DataVersion)
		}
		if len(d.Settings.Categories) == 0 {
			t.Error("default categories missing")
		}
		if d.Settings.Currency == "" {
			t.Error("default currency missing")
		}
	})
}

func TestWritePersistsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "c1", Name: "Persisted"})
		return nil
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	// A second Store over the same file must see the write — this is what makes
	// the on-disk file the source of truth rather than process memory.
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	var got string
	s2.Read(func(d *Data) {
		if c, ok := d.Client("c1"); ok {
			got = c.Name
		}
	})
	if got != "Persisted" {
		t.Errorf("client not persisted, got %q", got)
	}
}

func TestWriteRejectsWithoutSaving(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	s, _ := Open(path)

	err := s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "c1", Name: "Ghost"})
		return ErrNotFound
	})
	if err == nil {
		t.Fatal("expected the callback's error to be returned")
	}
	// A rejected mutation must leave the in-memory ledger untouched.
	s.Read(func(d *Data) {
		if len(d.Clients) != 0 {
			t.Errorf("a rejected write leaked into memory: %d clients", len(d.Clients))
		}
	})
}

func TestSnapshotIsIndependent(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "ledger.json"))
	_ = s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "c1", Name: "Original"})
		d.Expenses = append(d.Expenses, Expense{ID: "e1", AmountCents: 100})
		return nil
	})

	snap := s.Snapshot()
	snap.Clients[0].Name = "Mutated"
	snap.Expenses[0].AmountCents = 999

	s.Read(func(d *Data) {
		if d.Clients[0].Name != "Original" {
			t.Error("Snapshot aliased the client slice")
		}
		if d.Expenses[0].AmountCents != 100 {
			t.Error("Snapshot aliased the expense slice")
		}
	})
}

func TestConcurrentAccess(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "ledger.json"))
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_ = s.Write(func(d *Data) error {
				d.Clients = append(d.Clients, Client{ID: NewID("cli"), Name: "x"})
				return nil
			})
			_ = s.Snapshot()
			s.Read(func(d *Data) { _ = len(d.Clients) })
		}(i)
	}
	wg.Wait()

	s.Read(func(d *Data) {
		if len(d.Clients) != 20 {
			t.Errorf("client count = %d, want 20 (lost writes)", len(d.Clients))
		}
	})
}

func TestNewIDIsUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		id := NewID("cli")
		if seen[id] {
			t.Fatalf("duplicate id generated: %s", id)
		}
		seen[id] = true
	}
}

func TestLookups(t *testing.T) {
	d := Data{
		Clients:   []Client{{ID: "c1", Name: "Alpha", Company: "Alpha Ltd"}},
		Projects:  []Project{{ID: "p1"}},
		Retainers: []Retainer{{ID: "r1"}},
		Invoices:  []Invoice{{ID: "i1"}},
		Expenses:  []Expense{{ID: "e1"}},
	}
	if c, ok := d.Client("c1"); !ok || c.ID != "c1" {
		t.Error("Client lookup failed")
	}
	if _, ok := d.Client("missing"); ok {
		t.Error("Client lookup should fail for a missing id")
	}
	if got := d.ClientName("c1"); got != "Alpha Ltd" {
		t.Errorf("ClientName prefers company, got %q", got)
	}
	if got := d.ClientName("nope"); got != "—" {
		t.Errorf("ClientName for unknown = %q", got)
	}
	if _, ok := d.Project("p1"); !ok {
		t.Error("Project lookup failed")
	}
	if _, ok := d.Retainer("r1"); !ok {
		t.Error("Retainer lookup failed")
	}
	if _, ok := d.Invoice("i1"); !ok {
		t.Error("Invoice lookup failed")
	}
	if _, ok := d.Expense("e1"); !ok {
		t.Error("Expense lookup failed")
	}
}

func TestInvoiceNumberSequence(t *testing.T) {
	d := Data{Settings: Settings{InvoicePrefix: "ACME"}, Counters: Counters{Invoice: 41}}
	if got, want := d.NextInvoiceNumber(), "ACME-0042"; got != want {
		t.Errorf("NextInvoiceNumber = %q, want %q", got, want)
	}
	// A missing prefix still produces a sane number.
	d2 := Data{}
	if got, want := d2.NextInvoiceNumber(), "INV-0001"; got != want {
		t.Errorf("default prefix = %q, want %q", got, want)
	}
}

func TestInvoiceTotal(t *testing.T) {
	inv := Invoice{AmountCents: 100_000, TaxCents: 8_500}
	if got, want := inv.Total(), int64(108_500); got != want {
		t.Errorf("Total = %d, want %d", got, want)
	}
}

func TestOldDocumentGetsDefaults(t *testing.T) {
	// A file written before categories existed must still open with sensible
	// settings rather than an empty dropdown.
	path := filepath.Join(t.TempDir(), "ledger.json")
	raw := `{"version":1,"settings":{"businessName":"Old"}}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	s.Read(func(d *Data) {
		if len(d.Settings.Categories) == 0 {
			t.Error("categories not backfilled")
		}
		if d.Settings.Currency == "" {
			t.Error("currency not backfilled")
		}
		if d.Settings.PaymentTermsDays == 0 {
			t.Error("payment terms not backfilled")
		}
	})
}

func TestPerMonthNormalisesIntervals(t *testing.T) {
	cases := []struct {
		e    Expense
		want int64
	}{
		{Expense{Recurring: true, RecurEvery: RecurMonthly, AmountCents: 5000}, 5000},
		{Expense{Recurring: true, RecurEvery: "", AmountCents: 5000}, 5000}, // legacy
		{Expense{Recurring: true, RecurEvery: RecurQuarterly, AmountCents: 9000}, 3000},
		{Expense{Recurring: true, RecurEvery: RecurYearly, AmountCents: 12000}, 1000},
		{Expense{Recurring: false, RecurEvery: RecurMonthly, AmountCents: 5000}, 0},
	}
	for _, c := range cases {
		if got := c.e.PerMonthCents(); got != c.want {
			t.Errorf("%+v: PerMonthCents = %d, want %d", c.e, got, c.want)
		}
	}
}
