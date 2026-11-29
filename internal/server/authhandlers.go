package server

import (
	cryptox "countnumbas/internal/crypto"
	"net/http"
	"time"

	"countnumbas/internal/auth"
)

// sessionResponse tells the UI whether to render the app or the login screen.
type sessionResponse struct {
	Authenticated bool `json:"authenticated"`
	Configured    bool `json:"configured"`
}

// handleSession is unauthenticated on purpose: the login screen needs to know
// whether a password exists yet (first run) and whether this browser already
// holds a session.
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	authed := s.isAuthed(r) || !s.requireAuth
	writeJSON(w, http.StatusOK, sessionResponse{
		Authenticated: authed,
		Configured:    s.auth.Configured() && s.requireAuth,
	})
}

type loginRequest struct {
	Password string `json:"password"`
}

// unlockOrSeal derives the data key from pw and either unlocks an encrypted
// ledger or seals a plaintext one for the first time.
func (s *Server) unlockOrSeal(pw string) error {
	if s.store.Encrypted() {
		raw := s.store.EncryptionHeader()
		key, err := cryptox.DeriveKey(pw, raw)
		if err != nil {
			return err
		}
		if err := s.store.UnlockWith(key); err != nil {
			return err
		}
		if s.store.Journal() != nil {
			return s.store.Journal().Unlock(key, raw)
		}
		return nil
	}

	// Plaintext (fresh install or a pre-encryption ledger): seal it now.
	salt, err := cryptox.NewSalt()
	if err != nil {
		return err
	}
	params := cryptox.CurrentParams(salt)
	key, err := cryptox.DeriveKey(pw, params)
	if err != nil {
		return err
	}
	if err := s.store.EnableEncryption(key, params); err != nil {
		return err
	}
	if s.store.Journal() != nil {
		return s.store.Journal().Unlock(key, params)
	}
	return nil
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ip := clientIP(r)

	if ok, wait := s.auth.Allow(ip); !ok {
		w.Header().Set("Retry-After", formatSeconds(wait))
		writeErr(w, http.StatusTooManyRequests,
			"too many attempts; try again in "+wait.Round(time.Second).String())
		return
	}

	// First run: the very first password submitted becomes the password, so a
	// fresh install is usable without shell access to set one.
	if !s.auth.Configured() {
		if len(req.Password) < 8 {
			writeErr(w, http.StatusBadRequest, "choose a password of at least 8 characters")
			return
		}
		if err := s.auth.SetPassword(req.Password); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		// First password also becomes the encryption key, so a fresh install is
		// sealed from the very first save.
		if err := s.unlockOrSeal(req.Password); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.issueCookie(w, r)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "created": true})
		return
	}

	if !s.auth.Verify(req.Password) {
		s.auth.RecordFailure(ip)
		writeErr(w, http.StatusUnauthorized, "incorrect password")
		return
	}

	// The password must also unlock the data. If it verifies but cannot decrypt
	// the ledger, the two have diverged and refusing is the only safe answer.
	if err := s.unlockOrSeal(req.Password); err != nil {
		s.auth.RecordFailure(ip)
		writeErr(w, http.StatusUnauthorized, "that password does not unlock the ledger")
		return
	}
	s.auth.ClearFailures(ip)
	s.issueCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// issueCookie sets the signed session cookie. HttpOnly and SameSite=Strict
// keep it out of JS and off cross-site requests; Secure is left off because
// the app is served over plain loopback HTTP.
func (s *Server) issueCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName(),
		Value:    s.auth.NewSession(),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName(),
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type passwordRequest struct {
	Current string `json:"current"`
	Next    string `json:"next"`
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req passwordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if !s.requireAuth {
		writeErr(w, http.StatusOK, "auth disabled in this build")
		return
	}
	if err := s.auth.ChangePassword(req.Current, req.Next); err != nil {
		status := http.StatusBadRequest
		if err == auth.ErrBadPassword {
			status = http.StatusUnauthorized
		}
		writeErr(w, status, err.Error())
		return
	}
	// Re-issue so other sessions keep working with the new credential state.
	s.issueCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func formatSeconds(d time.Duration) string {
	secs := int(d.Seconds())
	if secs < 1 {
		secs = 1
	}
	return itoa(secs)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
