package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// currentTimeDate is the effective date of a reversing price point.
func currentTimeDate() string { return time.Now().Format("2006-01-02") }

// Errors returned by Undo. Each is a refusal with a reason, never a silent no-op.
var (
	ErrJournalMissing = errors.New("no audit journal is attached")
	ErrChangeNotFound = errors.New("change not found")
	ErrAlreadyUndone  = errors.New("this change has already been undone")
	ErrSuperseded     = errors.New("a later change touched this record; undo the newer one first")
	ErrCannotUndo     = errors.New("this change cannot be undone safely")
)

// Undo reverses one recorded change by applying its inverse as a NEW write.
//
// The journal is never edited or truncated. The compensating entry carries
// UndoesSeq, so the history reads: "price changed to X", then "that change was
// undone" — both visible, in order. That is what makes undo safe for books.
//
// Refusals are deliberate:
//   - an already-undone change would flip the record back and forth on repeat clicks;
//   - a superseded change's old value would overwrite later legitimate edits.
func (s *Store) Undo(seq int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.journal == nil {
		return ErrJournalMissing
	}
	c, ok := s.journal.BySeq(seq)
	if !ok {
		return ErrChangeNotFound
	}
	if s.journal.IsUndone(seq) {
		return ErrAlreadyUndone
	}
	if s.journal.HasLaterChangeTo(c) {
		return ErrSuperseded
	}

	// The inverse is applied to a copy, inside the same write path as any other
	// mutation — so it is saved atomically and journalled like everything else.
	next := s.data.clone()
	if err := applyInverse(&next, c); err != nil {
		return err
	}
	changes := collectChanges(&s.data, &next)
	for i := range changes {
		changes[i].Source = fmt.Sprintf("UNDO change %d", seq)
		changes[i].UndoesSeq = seq
	}

	prev := s.data
	s.data = next
	if err := s.save(); err != nil {
		s.data = prev
		return err
	}
	for _, ch := range changes {
		if _, err := s.journal.Append(ch); err != nil {
			return fmt.Errorf("ledger saved but undo was not journalled: %w", err)
		}
	}
	return nil
}

func applyInverse(d *Data, c Change) error {
	switch c.Collection {
	case "clients":
		return inverseList(&d.Clients, c, func(raw json.RawMessage) (Client, error) {
			var v Client
			err := json.Unmarshal(raw, &v)
			return v, err
		})
	case "projects":
		return inverseList(&d.Projects, c, func(raw json.RawMessage) (Project, error) {
			var v Project
			err := json.Unmarshal(raw, &v)
			return v, err
		})
	case "retainers":
		return inverseList(&d.Retainers, c, func(raw json.RawMessage) (Retainer, error) {
			var v Retainer
			err := json.Unmarshal(raw, &v)
			return v, err
		})
	case "invoices":
		return inverseList(&d.Invoices, c, func(raw json.RawMessage) (Invoice, error) {
			var v Invoice
			err := json.Unmarshal(raw, &v)
			return v, err
		})
	case "expenses":
		return inverseList(&d.Expenses, c, func(raw json.RawMessage) (Expense, error) {
			var v Expense
			err := json.Unmarshal(raw, &v)
			return v, err
		})
	case "time":
		return inverseList(&d.Time, c, func(raw json.RawMessage) (TimeEntry, error) {
			var v TimeEntry
			err := json.Unmarshal(raw, &v)
			return v, err
		})
	case "settings":
		return inverseSettings(d, c)
	default:
		return fmt.Errorf("%w: unknown collection %q", ErrCannotUndo, c.Collection)
	}
}

// inverseList handles all three actions for a slice of identified records.
// T must have an ID field; callers pass typed constructors.
func inverseList[T any](list *[]T, c Change, decode func(json.RawMessage) (T, error)) error {
	index := func(id string) int {
		for i := range *list {
			var raw json.RawMessage
			b, _ := json.Marshal((*list)[i])
			raw = b
			var probe struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(raw, &probe)
			if probe.ID == id {
				return i
			}
		}
		return -1
	}

	switch c.Action {
	case "create":
		// Inverse of a create is a delete.
		i := index(c.RecordID)
		if i < 0 {
			return fmt.Errorf("%w: created record no longer exists", ErrCannotUndo)
		}
		*list = append((*list)[:i], (*list)[i+1:]...)
		return nil

	case "delete":
		// Inverse of a delete restores the whole record.
		raw, ok := c.Fields["record"]
		if !ok || len(raw.Before) == 0 {
			return fmt.Errorf("%w: delete did not preserve the record", ErrCannotUndo)
		}
		v, err := decode(raw.Before)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrCannotUndo, err)
		}
		if index(c.RecordID) >= 0 {
			return fmt.Errorf("%w: record already restored", ErrCannotUndo)
		}
		*list = append(*list, v)
		return nil

	case "update":
		// Inverse of an update restores the changed fields' before-values.
		i := index(c.RecordID)
		if i < 0 {
			return fmt.Errorf("%w: updated record no longer exists", ErrCannotUndo)
		}
		b, _ := json.Marshal((*list)[i])
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(b, &obj); err != nil {
			return fmt.Errorf("%w: %v", ErrCannotUndo, err)
		}
		// PriceHistory is append-only: undoing a price edit adds a reversing
		// point rather than deleting the recorded one.
		if ph, ok := c.Fields["priceHistory"]; ok && len(ph.Before) > 0 {
			var before []PricePoint
			_ = json.Unmarshal(ph.Before, &before)
			if len(before) > 0 {
				last := before[len(before)-1]
				var current []PricePoint
				_ = json.Unmarshal(obj["priceHistory"], &current)
				current = append(current, PricePoint{
					Date: currentTimeDate(), AmountCents: last.AmountCents, Note: "undone",
				})
				obj["priceHistory"], _ = json.Marshal(current)
			}
		}
		for field, ch := range c.Fields {
			if field == "priceHistory" && len(c.Fields["priceHistory"].Before) > 0 {
				continue // handled above
			}
			if len(ch.Before) == 0 {
				// A field that was added has no before-value: undo removes it.
				delete(obj, field)
				continue
			}
			obj[field] = ch.Before
		}
		final, err := json.Marshal(obj)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrCannotUndo, err)
		}
		v, err := decode(final)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrCannotUndo, err)
		}
		(*list)[i] = v
		return nil
	}
	return fmt.Errorf("%w: unknown action %q", ErrCannotUndo, c.Action)
}

func inverseSettings(d *Data, c Change) error {
	b, _ := json.Marshal(d.Settings)
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	for field, ch := range c.Fields {
		if len(ch.Before) == 0 {
			delete(obj, field)
		} else {
			obj[field] = ch.Before
		}
	}
	final, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return json.Unmarshal(final, &d.Settings)
}
