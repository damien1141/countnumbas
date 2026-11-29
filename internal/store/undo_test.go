package store

import (
	"path/filepath"
	"testing"
)

func undoStore(t *testing.T) (*Store, *Journal) {
	t.Helper()
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "ledger.json"))
	j, _ := OpenJournal(filepath.Join(dir, "history.jsonl"))
	s.SetJournal(j)
	return s, j
}

func TestUndoUpdate(t *testing.T) {
	s, j := undoStore(t)
	_ = s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "c1", Name: "Before"})
		return nil
	})
	s.SetSource("PUT /api/clients/c1")
	_ = s.Write(func(d *Data) error {
		d.Clients[0].Name = "After"
		return nil
	})

	// Change 2 is the rename; 1 is the create.
	if err := s.Undo(2); err != nil {
		t.Fatalf("undo: %v", err)
	}
	s.Read(func(d *Data) {
		if d.Clients[0].Name != "Before" {
			t.Errorf("name after undo = %q, want Before", d.Clients[0].Name)
		}
	})

	// History must still contain everything, plus a compensating entry.
	if j.Count() != 3 {
		t.Fatalf("journal count = %d, want 3 (append-only)", j.Count())
	}
	last := j.List()[0]
	if last.UndoesSeq != 2 {
		t.Errorf("compensating entry UndoesSeq = %d, want 2", last.UndoesSeq)
	}
}

func TestUndoCreateDeletesRecord(t *testing.T) {
	s, _ := undoStore(t)
	_ = s.Write(func(d *Data) error {
		d.Expenses = append(d.Expenses, Expense{ID: "e1", AmountCents: 100})
		return nil
	})
	if err := s.Undo(1); err != nil {
		t.Fatalf("undo: %v", err)
	}
	s.Read(func(d *Data) {
		if len(d.Expenses) != 0 {
			t.Errorf("created expense was not removed: %+v", d.Expenses)
		}
	})
}

func TestUndoDeleteRestoresRecord(t *testing.T) {
	s, _ := undoStore(t)
	_ = s.Write(func(d *Data) error {
		d.Invoices = append(d.Invoices, Invoice{ID: "i1", Number: "INV-0001", AmountCents: 5000})
		return nil
	})
	_ = s.Write(func(d *Data) error {
		d.Invoices = nil
		return nil
	})
	if err := s.Undo(2); err != nil {
		t.Fatalf("undo: %v", err)
	}
	s.Read(func(d *Data) {
		if len(d.Invoices) != 1 || d.Invoices[0].Number != "INV-0001" {
			t.Errorf("invoice not restored: %+v", d.Invoices)
		}
	})
}

func TestUndoRefusesDoubleUndo(t *testing.T) {
	s, _ := undoStore(t)
	_ = s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "c1", Name: "A"})
		return nil
	})
	_ = s.Write(func(d *Data) error {
		d.Clients[0].Name = "B"
		return nil
	})
	if err := s.Undo(2); err != nil {
		t.Fatal(err)
	}
	if err := s.Undo(2); err != ErrAlreadyUndone {
		t.Errorf("second undo = %v, want ErrAlreadyUndone", err)
	}
}

func TestUndoRefusesSupersededChange(t *testing.T) {
	s, _ := undoStore(t)
	_ = s.Write(func(d *Data) error {
		d.Clients = append(d.Clients, Client{ID: "c1", Name: "A"})
		return nil
	})
	_ = s.Write(func(d *Data) error {
		d.Clients[0].Name = "B"
		return nil
	})
	_ = s.Write(func(d *Data) error {
		d.Clients[0].Email = "new@x.co"
		return nil
	})
	// Undoing change 2 would clobber change 3's email edit.
	if err := s.Undo(2); err != ErrSuperseded {
		t.Errorf("superseded undo = %v, want ErrSuperseded", err)
	}
	// The newest change is still undoable.
	if err := s.Undo(3); err != nil {
		t.Errorf("newest undo = %v", err)
	}
}

func TestUndoMissingAndNoJournal(t *testing.T) {
	s, _ := undoStore(t)
	if err := s.Undo(999); err != ErrChangeNotFound {
		t.Errorf("missing seq = %v", err)
	}
	plain, _ := Open(filepath.Join(t.TempDir(), "ledger.json"))
	if err := plain.Undo(1); err != ErrJournalMissing {
		t.Errorf("no journal = %v", err)
	}
}

func TestUndoPricePointIsAppended(t *testing.T) {
	s, _ := undoStore(t)
	_ = s.Write(func(d *Data) error {
		d.Retainers = append(d.Retainers, Retainer{
			ID: "r1", StartDate: "2025-01-01", AmountCents: 100_000,
		})
		return nil
	})
	AppendRetainerPrice(&s.data.Retainers[0], 100_000, "2025-01-01", "initial")
	// Deliberately save the seeded history so the change set includes it.
	_ = s.Write(func(d *Data) error { return nil })

	s.SetSource("PUT /api/retainers/r1")
	_ = s.Write(func(d *Data) error {
		AppendRetainerPrice(&d.Retainers[0], 150_000, "2025-06-01", "review")
		return nil
	})

	// The most recent change is the price edit.
	list := s.journal.List()
	target := list[0].Seq
	if err := s.Undo(target); err != nil {
		t.Fatalf("undo: %v", err)
	}
	s.Read(func(d *Data) {
		r := d.Retainers[0]
		if r.AmountCents != 100_000 {
			t.Errorf("amount after undo = %d, want 100000", r.AmountCents)
		}
		if len(r.PriceHistory) < 2 {
			t.Fatalf("price history was truncated: %+v", r.PriceHistory)
		}
		last := r.PriceHistory[len(r.PriceHistory)-1]
		if last.Note != "undone" || last.AmountCents != 100_000 {
			t.Errorf("reversing point = %+v", last)
		}
	})
}
