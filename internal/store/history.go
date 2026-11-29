package store

import (
	"countnumbas/internal/crypto"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Change is one recorded mutation: which record, which fields, what they were
// and what they became. It is the atom of the audit trail.
//
// Values are stored as JSON fragments so the journal stays generic — a new
// field on a new record type is recorded automatically without a schema change
// in this file.
type Change struct {
	ID         string    `json:"id"`
	Seq        int64     `json:"seq"`
	At         time.Time `json:"at"`
	Collection string    `json:"collection"` // "clients", "invoices", …
	RecordID   string    `json:"recordId"`
	Action     string    `json:"action"` // create | update | delete
	// Fields maps a field name to its old and new JSON values.
	Fields map[string]FieldChange `json:"fields"`
	// Source is the request path that made the change, e.g. "PUT /api/retainers/r1".
	Source string `json:"source,omitempty"`
	// UndoesSeq, when set, marks this as the compensating entry that reversed
	// an earlier change. Undo never erases history.
	UndoesSeq int64 `json:"undoesSeq,omitempty"`
}

// FieldChange is one field's before and after.
type FieldChange struct {
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after,omitempty"`
}

// Journal is an append-only log of changes, persisted as JSON lines.
//
// Append-only matters: an accountant must be able to see that a number was
// corrected, not just its final value. A truncated or rewritten journal would
// defeat the entire purpose.
type Journal struct {
	mu      sync.RWMutex
	path    string
	seq     int64
	changes []Change
	// maxEntries bounds memory and disk. A local studio will not approach it;
	// it exists so a runaway loop cannot fill the disk with a journal.
	maxEntries int
	// key seals the journal when encryption is enabled. Nil means plaintext.
	key       []byte
	params    cryptoParams
	encrypted bool
}

// cryptoParams aliases the crypto package's parameter block without making the
// rest of the journal code care where it came from.
type cryptoParams = crypto.Params

const defaultMaxJournalEntries = 100_000

// OpenJournal loads (or creates) the journal at path.
func OpenJournal(path string) (*Journal, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	j := &Journal{path: path, maxEntries: defaultMaxJournalEntries}

	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return j, nil
	}
	if err != nil {
		return nil, err
	}
	// Encrypted journals are decrypted by UnlockJournal once the key exists;
	// until then the journal is simply empty, not an error.
	if crypto.IsEncrypted(raw) {
		saved, err := crypto.HeaderOf(raw)
		if err != nil {
			return nil, err
		}
		j.encrypted = true
		j.params = saved
		return j, nil
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		var c Change
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			// A corrupted tail must not make the whole ledger unopenable. Skip
			// the bad line and keep the preceding history.
			continue
		}
		j.changes = append(j.changes, c)
		if c.Seq > j.seq {
			j.seq = c.Seq
		}
	}
	return j, nil
}

// Append writes one change durably. Returns the recorded change with its
// sequence number assigned.
func (j *Journal) Append(c Change) (Change, error) {
	j.mu.Lock()
	defer j.mu.Unlock()

	j.seq++
	c.Seq = j.seq
	if c.ID == "" {
		c.ID = NewID("chg")
	}
	if c.At.IsZero() {
		c.At = time.Now()
	}

	line, err := json.Marshal(c)
	if err != nil {
		j.seq--
		return Change{}, err
	}

	j.changes = append(j.changes, c)

	if len(j.key) > 0 {
		// Encrypted journals are one sealed blob, so the file is rewritten whole.
		// The journal is small (thousands of lines at most) so this is cheap.
		if err := j.rewriteSealedLocked(); err != nil {
			j.changes = j.changes[:len(j.changes)-1]
			j.seq--
			return Change{}, err
		}
		if len(j.changes) > j.maxEntries {
			j.changes = j.changes[len(j.changes)-j.maxEntries:]
		}
		return c, nil
	}

	f, err := os.OpenFile(j.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		j.changes = j.changes[:len(j.changes)-1]
		j.seq--
		return Change{}, err
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		j.changes = j.changes[:len(j.changes)-1]
		j.seq--
		return Change{}, err
	}
	if err := f.Sync(); err != nil {
		j.changes = j.changes[:len(j.changes)-1]
		j.seq--
		return Change{}, err
	}

	if len(j.changes) > j.maxEntries {
		j.changes = j.changes[len(j.changes)-j.maxEntries:]
	}
	return c, nil
}

// rewriteSealedLocked writes the whole journal as one sealed blob. The caller
// must hold j.mu.
func (j *Journal) rewriteSealedLocked() error {
	var buf []byte
	for _, ch := range j.changes {
		line, err := json.Marshal(ch)
		if err != nil {
			return err
		}
		buf = append(buf, line...)
		buf = append(buf, '\n')
	}
	sealed, err := crypto.Encrypt(j.key, buf, j.params)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(j.path), ".countnumbas-hist-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(sealed); err != nil {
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
	return os.Rename(name, j.path)
}

// Unlock decrypts the journal with key. Called alongside the store unlock.
func (j *Journal) Unlock(key []byte, params crypto.Params) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	raw, err := os.ReadFile(j.path)
	if os.IsNotExist(err) {
		j.key = append([]byte(nil), key...)
		j.params = params
		j.encrypted = true
		return nil
	}
	if err != nil {
		return err
	}
	if crypto.IsEncrypted(raw) {
		plain, err := crypto.Decrypt(key, raw)
		if err != nil {
			return ErrWrongKey
		}
		j.changes = j.changes[:0]
		j.seq = 0
		for _, line := range strings.Split(strings.TrimSpace(string(plain)), "\n") {
			if line == "" {
				continue
			}
			var c Change
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				continue
			}
			j.changes = append(j.changes, c)
			if c.Seq > j.seq {
				j.seq = c.Seq
			}
		}
	}
	j.key = append([]byte(nil), key...)
	j.params = params
	j.encrypted = true
	return nil
}

// List returns a copy of the journal, newest first.
func (j *Journal) List() []Change {
	j.mu.RLock()
	defer j.mu.RUnlock()
	out := make([]Change, 0, len(j.changes))
	for i := len(j.changes) - 1; i >= 0; i-- {
		out = append(out, j.changes[i])
	}
	return out
}

// ForRecord returns the changes to one record, oldest first — the history of
// an amount, in the order it happened.
func (j *Journal) ForRecord(collection, id string) []Change {
	j.mu.RLock()
	defer j.mu.RUnlock()
	var out []Change
	for _, c := range j.changes {
		if c.Collection == collection && c.RecordID == id {
			out = append(out, c)
		}
	}
	return out
}

// Count returns how many changes are recorded.
func (j *Journal) Count() int {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return len(j.changes)
}

// rawJSON converts a value to a JSON fragment for the journal.
func rawJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}

// diffRecords compares two representations of the same record. Only fields that
// actually changed are recorded, which keeps the journal readable and small.
//
// CreatedAt/UpdatedAt are deliberately skipped: they change on every save and
// would bury the fields a person actually wants to see.
func diffRecords(before, after any) map[string]FieldChange {
	b, _ := json.Marshal(before)
	a, _ := json.Marshal(after)
	var bm, am map[string]json.RawMessage
	_ = json.Unmarshal(b, &bm)
	_ = json.Unmarshal(a, &am)

	skip := map[string]bool{
		"createdAt": true, "updatedAt": true, "updatedBy": true,
	}
	out := map[string]FieldChange{}
	for k, av := range am {
		if skip[k] {
			continue
		}
		bv, existed := bm[k]
		if !existed {
			out[k] = FieldChange{After: av}
			continue
		}
		if !equalJSON(bv, av) {
			out[k] = FieldChange{Before: bv, After: av}
		}
	}
	for k, bv := range bm {
		if skip[k] {
			continue
		}
		if _, ok := am[k]; !ok {
			out[k] = FieldChange{Before: bv}
		}
	}
	return out
}

func equalJSON(a, b json.RawMessage) bool {
	var av, bv any
	if err := json.Unmarshal(a, &av); err != nil {
		return string(a) == string(b)
	}
	if err := json.Unmarshal(b, &bv); err != nil {
		return string(a) == string(b)
	}
	// Numbers from JSON decode as float64; compare their text instead to avoid
	// precision loss on large cent values.
	if an, ok := av.(float64); ok {
		if bn, ok := bv.(float64); ok {
			return fmt.Sprintf("%.0f", an) == fmt.Sprintf("%.0f", bn)
		}
	}
	return fmt.Sprint(av) == fmt.Sprint(bv)
}

// collectChanges walks every collection and emits one Change per inserted,
// updated or removed record.
//
// Records are matched by ID. A deletion is recorded with the full before value.
// Bulk data operations (demo seed, wipe) are recorded as one change per record,
// which is verbose but exact — a journal that summarises is a journal that
// cannot answer "what happened to this cent".
func collectChanges(before, after *Data) []Change {
	var out []Change

	type group struct {
		name   string
		before []rawRecord
		after  []rawRecord
	}

	groups := []group{
		{"clients", clientRecords(before.Clients), clientRecords(after.Clients)},
		{"projects", projectRecords(before.Projects), projectRecords(after.Projects)},
		{"retainers", retainerRecords(before.Retainers), retainerRecords(after.Retainers)},
		{"invoices", invoiceRecords(before.Invoices), invoiceRecords(after.Invoices)},
		{"expenses", expenseRecords(before.Expenses), expenseRecords(after.Expenses)},
		{"time", timeRecords(before.Time), timeRecords(after.Time)},
	}

	for _, g := range groups {
		bIndex := map[string]any{}
		for _, r := range g.before {
			bIndex[r.id] = r.value
		}
		aIndex := map[string]any{}
		for _, r := range g.after {
			aIndex[r.id] = r.value
		}

		for _, id := range sortedKeys(aIndex) {
			av := aIndex[id]
			bv, existed := bIndex[id]
			if !existed {
				out = append(out, Change{
					Collection: g.name, RecordID: id, Action: "create",
					Fields: map[string]FieldChange{"record": {After: rawJSON(av)}},
				})
				continue
			}
			fields := diffRecords(bv, av)
			if len(fields) > 0 {
				out = append(out, Change{
					Collection: g.name, RecordID: id, Action: "update", Fields: fields,
				})
			}
		}
		for _, id := range sortedKeys(bIndex) {
			if _, ok := aIndex[id]; !ok {
				out = append(out, Change{
					Collection: g.name, RecordID: id, Action: "delete",
					Fields: map[string]FieldChange{"record": {Before: rawJSON(bIndex[id])}},
				})
			}
		}
	}

	// Settings are a single synthetic record. Tax rates and the studio rate are
	// financial values, so a change to them belongs in the trail too.
	if fields := diffRecords(before.Settings, after.Settings); len(fields) > 0 {
		out = append(out, Change{
			Collection: "settings", RecordID: "settings", Action: "update", Fields: fields,
		})
	}

	return out
}

type rawRecord struct {
	id    string
	value any
}

func clientRecords(v []Client) []rawRecord {
	out := make([]rawRecord, 0, len(v))
	for _, r := range v {
		out = append(out, rawRecord{r.ID, r})
	}
	return out
}

func projectRecords(v []Project) []rawRecord {
	out := make([]rawRecord, 0, len(v))
	for _, r := range v {
		out = append(out, rawRecord{r.ID, r})
	}
	return out
}

func retainerRecords(v []Retainer) []rawRecord {
	out := make([]rawRecord, 0, len(v))
	for _, r := range v {
		out = append(out, rawRecord{r.ID, r})
	}
	return out
}

func invoiceRecords(v []Invoice) []rawRecord {
	out := make([]rawRecord, 0, len(v))
	for _, r := range v {
		out = append(out, rawRecord{r.ID, r})
	}
	return out
}

func expenseRecords(v []Expense) []rawRecord {
	out := make([]rawRecord, 0, len(v))
	for _, r := range v {
		out = append(out, rawRecord{r.ID, r})
	}
	return out
}

func timeRecords(v []TimeEntry) []rawRecord {
	out := make([]rawRecord, 0, len(v))
	for _, r := range v {
		out = append(out, rawRecord{r.ID, r})
	}
	return out
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// stamp records last-write metadata on records whose fields changed. The
// previous state is passed explicitly so the comparison is honest: comparing a
// record against itself would stamp everything on every save.
func stamp(prev, next *Data, source string, now time.Time) {
	type indexed struct {
		id     string
		before any
		touch  func(time.Time, string)
	}

	var rows []indexed

	oldClients := map[string]Client{}
	for _, r := range prev.Clients {
		oldClients[r.ID] = r
	}
	for i := range next.Clients {
		r := &next.Clients[i]
		old, existed := oldClients[r.ID]
		if !existed {
			r.UpdatedAt, r.LastChanged = now, source
			continue
		}
		idx := i
		rows = append(rows, indexed{r.ID, old, func(t time.Time, s string) {
			next.Clients[idx].UpdatedAt, next.Clients[idx].LastChanged = t, s
		}})
	}

	oldProjects := map[string]Project{}
	for _, r := range prev.Projects {
		oldProjects[r.ID] = r
	}
	for i := range next.Projects {
		r := &next.Projects[i]
		old, existed := oldProjects[r.ID]
		if !existed {
			r.UpdatedAt, r.LastChanged = now, source
			continue
		}
		idx := i
		rows = append(rows, indexed{r.ID, old, func(t time.Time, s string) {
			next.Projects[idx].UpdatedAt, next.Projects[idx].LastChanged = t, s
		}})
	}

	oldRetainers := map[string]Retainer{}
	for _, r := range prev.Retainers {
		oldRetainers[r.ID] = r
	}
	for i := range next.Retainers {
		r := &next.Retainers[i]
		old, existed := oldRetainers[r.ID]
		if !existed {
			r.UpdatedAt, r.LastChanged = now, source
			continue
		}
		idx := i
		rows = append(rows, indexed{r.ID, old, func(t time.Time, s string) {
			next.Retainers[idx].UpdatedAt, next.Retainers[idx].LastChanged = t, s
		}})
	}

	for _, row := range rows {
		var after any
		switch row.before.(type) {
		case Client:
			for _, r := range next.Clients {
				if r.ID == row.id {
					after = r
				}
			}
		case Project:
			for _, r := range next.Projects {
				if r.ID == row.id {
					after = r
				}
			}
		case Retainer:
			for _, r := range next.Retainers {
				if r.ID == row.id {
					after = r
				}
			}
		}
		if after != nil && len(diffRecords(row.before, after)) > 0 {
			row.touch(now, source)
		}
	}
}

// AppendRetainerPrice records a new monthly amount if it differs from the
// current one. The first point is seeded from creation so every retainer has a
// complete history from day one.
func AppendRetainerPrice(r *Retainer, amount int64, on, note string) {
	if len(r.PriceHistory) == 0 {
		r.PriceHistory = []PricePoint{{Date: r.StartDate, AmountCents: r.AmountCents, Note: "initial"}}
	}
	last := r.PriceHistory[len(r.PriceHistory)-1]
	if last.AmountCents == amount {
		return
	}
	if on == "" {
		on = time.Now().Format("2006-01-02")
	}
	r.PriceHistory = append(r.PriceHistory, PricePoint{Date: on, AmountCents: amount, Note: note})
	r.AmountCents = amount
}

// AppendProjectPrice is the equivalent for a quoted project fee.
func AppendProjectPrice(p *Project, amount int64, on, note string) {
	if len(p.PriceHistory) == 0 {
		p.PriceHistory = []PricePoint{{Date: p.StartDate, AmountCents: p.PriceCents, Note: "initial"}}
	}
	last := p.PriceHistory[len(p.PriceHistory)-1]
	if last.AmountCents == amount {
		return
	}
	if on == "" {
		on = time.Now().Format("2006-01-02")
	}
	p.PriceHistory = append(p.PriceHistory, PricePoint{Date: on, AmountCents: amount, Note: note})
	p.PriceCents = amount
}

// BySeq finds a change by its sequence number.
func (j *Journal) BySeq(seq int64) (Change, bool) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	for _, c := range j.changes {
		if c.Seq == seq {
			return c, true
		}
	}
	return Change{}, false
}

// IsUndone reports whether a change has already been reversed.
func (j *Journal) IsUndone(seq int64) bool {
	j.mu.RLock()
	defer j.mu.RUnlock()
	for _, c := range j.changes {
		if c.UndoesSeq == seq {
			return true
		}
	}
	return false
}

// HasLaterChangeTo reports whether anything touched the same record after seq.
// Undoing an older change on top of newer edits would rewrite the meaning of
// those edits, so it is refused rather than guessed.
func (j *Journal) HasLaterChangeTo(c Change) bool {
	j.mu.RLock()
	defer j.mu.RUnlock()
	for _, other := range j.changes {
		if other.Seq <= c.Seq || other.UndoesSeq != 0 {
			continue
		}
		if other.Collection == c.Collection && other.RecordID == c.RecordID {
			return true
		}
	}
	return false
}
