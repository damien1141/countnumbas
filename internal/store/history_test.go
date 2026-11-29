package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJournalRecordsFieldDiffs(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "ledger.json"))
	j, err := OpenJournal(filepath.Join(dir, "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	s.SetJournal(j)

	// Create a client.
	s.SetSource("POST /api/clients")
	if err := s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "c1", Name: "Before", Email: "a@b.co"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Change just the name.
	s.SetSource("PUT /api/clients/c1")
	if err := s.Write(func(d *Data) error {
		for i := range d.Clients {
			if d.Clients[i].ID == "c1" {
				d.Clients[i].Name = "After"
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if j.Count() != 2 {
		t.Fatalf("journal count = %d, want 2", j.Count())
	}
	list := j.List() // newest first
	if list[0].Action != "update" || list[1].Action != "create" {
		t.Errorf("actions = %s, %s", list[0].Action, list[1].Action)
	}
	if list[0].Source != "PUT /api/clients/c1" {
		t.Errorf("source = %q", list[0].Source)
	}
	f := list[0].Fields
	if _, ok := f["name"]; !ok {
		t.Fatalf("name change was not recorded: %+v", f)
	}
	if got := string(f["name"].Before); got != `"Before"` {
		t.Errorf("before = %s", got)
	}
	if got := string(f["name"].After); got != `"After"` {
		t.Errorf("after = %s", got)
	}
	// Unchanged fields must not appear — the journal stays readable.
	if _, ok := f["email"]; ok {
		t.Error("unchanged email was recorded")
	}
}

func TestJournalRecordsDeletion(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "ledger.json"))
	j, _ := OpenJournal(filepath.Join(dir, "history.jsonl"))
	s.SetJournal(j)

	_ = s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "c1", Name: "Gone"})
		return nil
	})
	_ = s.Write(func(d *Data) error {
		d.Clients = nil
		return nil
	})

	list := j.List()
	if list[0].Action != "delete" || list[0].RecordID != "c1" {
		t.Errorf("delete not recorded: %+v", list[0])
	}
	if !strings.Contains(string(list[0].Fields["record"].Before), "Gone") {
		t.Error("deleted record's value was not preserved")
	}
}

func TestRejectedWriteLeavesNoTrace(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "ledger.json"))
	j, _ := OpenJournal(filepath.Join(dir, "history.jsonl"))
	s.SetJournal(j)

	err := s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "ghost", Name: "Ghost"})
		return ErrNotFound
	})
	if err == nil {
		t.Fatal("expected rejection")
	}
	if j.Count() != 0 {
		t.Errorf("a rejected write left %d journal entries", j.Count())
	}
	s.Read(func(d *Data) {
		if len(d.Clients) != 0 {
			t.Error("rejected write leaked into memory")
		}
	})
}

func TestJournalSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.jsonl")

	s, _ := Open(filepath.Join(dir, "ledger.json"))
	j, _ := OpenJournal(path)
	s.SetJournal(j)
	_ = s.Write(func(d *Data) error {
		d.Invoices = append(d.Invoices, Invoice{ID: "i1", Number: "INV-0001", AmountCents: 12345})
		return nil
	})

	// Simulate a service restart.
	j2, err := OpenJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	if j2.Count() != 1 {
		t.Fatalf("journal after restart = %d, want 1", j2.Count())
	}
	// Appending after restart must continue the sequence, not restart it.
	s2, _ := Open(filepath.Join(dir, "ledger.json"))
	s2.SetJournal(j2)
	_ = s2.Write(func(d *Data) error {
		d.Invoices[0].AmountCents = 54321
		return nil
	})
	list := j2.List()
	if len(list) != 2 || list[0].Seq != 2 || list[1].Seq != 1 {
		t.Errorf("sequence after restart = %+v", []int64{list[0].Seq, list[1].Seq})
	}
}

func TestJournalDoesNotRecordNoise(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "ledger.json"))
	j, _ := OpenJournal(filepath.Join(dir, "history.jsonl"))
	s.SetJournal(j)

	// Saving with no actual change must not create a journal entry. CreatedAt
	// and the like are skipped, so this should be silent.
	if err := s.Write(func(d *Data) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if j.Count() != 0 {
		t.Errorf("a no-op save created %d entries", j.Count())
	}
}

func TestJournalIsJSONLines(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "ledger.json"))
	j, _ := OpenJournal(filepath.Join(dir, "history.jsonl"))
	s.SetJournal(j)
	_ = s.Write(func(d *Data) error {
		d.Expenses = append(d.Expenses, Expense{ID: "e1", AmountCents: 100})
		return nil
	})

	raw, err := os.ReadFile(filepath.Join(dir, "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(lines))
	}
	var c Change
	if err := json.Unmarshal([]byte(lines[0]), &c); err != nil {
		t.Fatalf("journal line is not valid JSON: %v", err)
	}
	if c.Collection != "expenses" || c.Action != "create" {
		t.Errorf("change = %+v", c)
	}
}

func TestPriceHistoryAppendOnly(t *testing.T) {
	r := Retainer{ID: "r1", StartDate: "2025-01-01", AmountCents: 100_000}

	// First call seeds the initial point from the existing amount.
	AppendRetainerPrice(&r, 100_000, "2025-01-01", "initial")
	if len(r.PriceHistory) != 1 || r.PriceHistory[0].AmountCents != 100_000 {
		t.Fatalf("seed = %+v", r.PriceHistory)
	}

	// No-op amount does not add a point.
	AppendRetainerPrice(&r, 100_000, "2025-06-01", "no change")
	if len(r.PriceHistory) != 1 {
		t.Errorf("unchanged amount added a point: %+v", r.PriceHistory)
	}

	// A change appends and keeps the old point intact.
	AppendRetainerPrice(&r, 125_000, "2025-07-01", "review")
	if len(r.PriceHistory) != 2 {
		t.Fatalf("history = %+v", r.PriceHistory)
	}
	if r.PriceHistory[0].AmountCents != 100_000 || r.PriceHistory[1].AmountCents != 125_000 {
		t.Errorf("old point was overwritten: %+v", r.PriceHistory)
	}
	if r.AmountCents != 125_000 {
		t.Errorf("current amount = %d, want 125000", r.AmountCents)
	}

	// Historical value lookup.
	if got := r.HistoryValue("2025-03-01"); got != 100_000 {
		t.Errorf("value at March = %d, want 100000", got)
	}
	if got := r.HistoryValue("2025-09-01"); got != 125_000 {
		t.Errorf("value at September = %d, want 125000", got)
	}
}

func TestProjectPriceHistory(t *testing.T) {
	p := Project{ID: "p1", StartDate: "2025-02-01", PriceCents: 500_000}
	AppendProjectPrice(&p, 500_000, "2025-02-01", "initial")
	AppendProjectPrice(&p, 650_000, "2025-05-01", "scope change")

	if len(p.PriceHistory) != 2 {
		t.Fatalf("history = %+v", p.PriceHistory)
	}
	if got := p.HistoryValue("2025-03-01"); got != 500_000 {
		t.Errorf("old fee = %d, want 500000", got)
	}
	if p.PriceCents != 650_000 {
		t.Errorf("current fee = %d, want 650000", p.PriceCents)
	}
}

func TestStampedWriteRecordsSource(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "ledger.json"))
	j, _ := OpenJournal(filepath.Join(dir, "history.jsonl"))
	s.SetJournal(j)

	s.SetSource("POST /api/clients")
	_ = s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "c1", Name: "Stamped"})
		return nil
	})
	s.Read(func(d *Data) {
		if d.Clients[0].LastChanged != "POST /api/clients" {
			t.Errorf("lastChanged = %q", d.Clients[0].LastChanged)
		}
		if d.Clients[0].UpdatedAt.IsZero() {
			t.Error("updatedAt was not stamped")
		}
	})

	// An unrelated write must not restamp the first client.
	s.SetSource("POST /api/expenses")
	_ = s.Write(func(d *Data) error {
		d.Expenses = append(d.Expenses, Expense{ID: "e1", AmountCents: 100})
		return nil
	})
	s.Read(func(d *Data) {
		if d.Clients[0].LastChanged != "POST /api/clients" {
			t.Error("an unrelated write restamped the client")
		}
	})
}
