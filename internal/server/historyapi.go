package server

import (
	"errors"
	"net/http"
	"strconv"

	"countnumbas/internal/store"
)

// historyResponse lists changes, newest first, plus the current sequence.
type historyResponse struct {
	Changes []store.Change `json:"changes"`
	Count   int            `json:"count"`
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	j := s.store.Journal()
	if j == nil {
		writeJSON(w, http.StatusOK, historyResponse{Changes: []store.Change{}})
		return
	}
	changes := j.List()
	writeJSON(w, http.StatusOK, historyResponse{Changes: changes, Count: len(changes)})
}

func (s *Server) handleRecordHistory(w http.ResponseWriter, r *http.Request) {
	j := s.store.Journal()
	if j == nil {
		writeJSON(w, http.StatusOK, historyResponse{Changes: []store.Change{}})
		return
	}
	collection := r.PathValue("collection")
	id := r.PathValue("id")
	changes := j.ForRecord(collection, id)
	writeJSON(w, http.StatusOK, historyResponse{Changes: changes, Count: len(changes)})
}

// handleUndo reverses one recorded change. The response reports the resulting
// state so the UI can update without a separate round trip.
func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	seq, err := strconv.ParseInt(r.PathValue("seq"), 10, 64)
	if err != nil || seq <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid change sequence")
		return
	}
	if err := s.store.Undo(seq); err != nil {
		status := http.StatusBadRequest
		switch {
		case errors.Is(err, store.ErrChangeNotFound):
			status = http.StatusNotFound
		case errors.Is(err, store.ErrJournalMissing):
			status = http.StatusServiceUnavailable
		case errors.Is(err, store.ErrAlreadyUndone):
			status = http.StatusConflict
		case errors.Is(err, store.ErrSuperseded):
			status = http.StatusConflict
		}
		writeErr(w, status, err.Error())
		return
	}

	j := s.store.Journal()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"undone":  seq,
		"changes": j.Count(),
	})
}
