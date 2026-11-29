// Package fx converts foreign-currency amounts into the ledger's home currency.
//
// Deliberately isolated and opt-in. The app otherwise makes no outbound calls,
// so this package is the only place that touches the network, and the server
// only reaches it when the owner turns the feature on.
//
// The design rule that matters: a conversion happens ONCE, at the moment an
// amount is entered, and the result is stored as integer cents in the home
// currency. Every report, total and PDF then works on one currency with plain
// integer arithmetic. Rates are never applied to stored values later, because a
// ledger whose historic totals drift with today's exchange rate is not a ledger.
package fx

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Endpoint is Frankfurter's current API root. It is a variable so tests can
// point at a local server instead of the internet.
var Endpoint = "https://api.frankfurter.dev/v1"

// ErrUnknownCode is returned for a currency the provider does not publish.
var ErrUnknownCode = fmt.Errorf("unknown currency code")

// Rate is one observed exchange rate and the day it applied.
type Rate struct {
	Base  string  `json:"base"`
	Quote string  `json:"quote"`
	Value float64 `json:"rate"`
	Date  string  `json:"date"`
}

// Client fetches and briefly caches rates. A single user enters a handful of
// foreign amounts a month, so the cache exists to avoid hammering a free
// service, not for performance.
type Client struct {
	HTTP *http.Client

	mu    sync.Mutex
	cache map[string]cachedRate
	ttl   time.Duration
}

type cachedRate struct {
	rate Rate
	at   time.Time
}

// New returns a client with a sane timeout and a one-hour cache.
func New() *Client {
	return &Client{
		HTTP:  &http.Client{Timeout: 8 * time.Second},
		cache: map[string]cachedRate{},
		ttl:   time.Hour,
	}
}

// Rate fetches the rate to convert one unit of base into quote.
func (c *Client) Rate(ctx context.Context, base, quote string) (Rate, error) {
	base = strings.ToUpper(strings.TrimSpace(base))
	quote = strings.ToUpper(strings.TrimSpace(quote))
	if base == "" || quote == "" {
		return Rate{}, ErrUnknownCode
	}
	if base == quote {
		return Rate{Base: base, Quote: quote, Value: 1, Date: time.Now().Format("2006-01-02")}, nil
	}

	key := base + ">" + quote
	c.mu.Lock()
	if hit, ok := c.cache[key]; ok && time.Since(hit.at) < c.ttl {
		c.mu.Unlock()
		return hit.rate, nil
	}
	c.mu.Unlock()

	url := fmt.Sprintf("%s/latest?from=%s&to=%s", Endpoint, base, quote)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Rate{}, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Rate{}, fmt.Errorf("exchange rate lookup failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Rate{}, fmt.Errorf("exchange rate lookup failed: %s", resp.Status)
	}

	var payload struct {
		Base  string             `json:"base"`
		Date  string             `json:"date"`
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return Rate{}, fmt.Errorf("exchange rate response was not understood: %w", err)
	}
	v, ok := payload.Rates[quote]
	if !ok || v <= 0 {
		return Rate{}, ErrUnknownCode
	}

	r := Rate{Base: base, Quote: quote, Value: v, Date: payload.Date}
	c.mu.Lock()
	c.cache[key] = cachedRate{rate: r, at: time.Now()}
	c.mu.Unlock()
	return r, nil
}

// Convert turns amountCents at a rate into cents of the target currency.
//
// Rounding is half-up to the nearest cent, applied once at the end: the float
// only ever holds the rate, never an accumulated balance, and the result is an
// int64 in the same units as everything else in the ledger.
func Convert(amountCents int64, rate float64) int64 {
	return int64(math.Round(float64(amountCents) * rate))
}
