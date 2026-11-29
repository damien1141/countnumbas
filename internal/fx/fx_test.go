package fx

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConvertRoundsToCents(t *testing.T) {
	cases := []struct {
		amount int64
		rate   float64
		want   int64
	}{
		{100_00, 1.0, 100_00},
		{100_00, 1.25, 125_00},
		// 101 cents * 1.1975 = 120.9475 -> 121
		{101, 1.1975, 121},
		// half-up, not banker's rounding
		{50, 1.01, 51},
		{0, 1.5, 0},
	}
	for _, c := range cases {
		if got := Convert(c.amount, c.rate); got != c.want {
			t.Errorf("Convert(%d, %v) = %d, want %d", c.amount, c.rate, got, c.want)
		}
	}
}

func TestRateParsesTheProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("from"); got != "GBP" {
			t.Errorf("from = %q", got)
		}
		if got := r.URL.Query().Get("to"); got != "EUR" {
			t.Errorf("to = %q", got)
		}
		fmt.Fprint(w, `{"amount":1.0,"base":"GBP","date":"2026-11-27","rates":{"EUR":1.1975}}`)
	}))
	defer srv.Close()

	old := Endpoint
	Endpoint = srv.URL
	defer func() { Endpoint = old }()

	c := New()
	r, err := c.Rate(context.Background(), "gbp", "eur")
	if err != nil {
		t.Fatalf("Rate: %v", err)
	}
	if r.Base != "GBP" || r.Quote != "EUR" || r.Value != 1.1975 {
		t.Errorf("rate = %+v", r)
	}
	if r.Date != "2026-11-27" {
		t.Errorf("date = %q", r.Date)
	}
}

func TestRateCachesWithinTTL(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		fmt.Fprint(w, `{"base":"GBP","date":"2026-11-27","rates":{"EUR":1.2}}`)
	}))
	defer srv.Close()
	old := Endpoint
	Endpoint = srv.URL
	defer func() { Endpoint = old }()

	c := New()
	for i := 0; i < 3; i++ {
		if _, err := c.Rate(context.Background(), "GBP", "EUR"); err != nil {
			t.Fatal(err)
		}
	}
	if hits != 1 {
		t.Errorf("provider called %d times, want 1 (cache should absorb the rest)", hits)
	}
}

func TestSameCurrencyNeedsNoCall(t *testing.T) {
	old := Endpoint
	Endpoint = "http://127.0.0.1:1/should-never-be-called"
	defer func() { Endpoint = old }()

	r, err := New().Rate(context.Background(), "GBP", "GBP")
	if err != nil {
		t.Fatalf("same-currency lookup should not hit the network: %v", err)
	}
	if r.Value != 1 {
		t.Errorf("identity rate = %v, want 1", r.Value)
	}
}

func TestUnknownCodeIsRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"base":"GBP","date":"2026-11-27","rates":{}}`)
	}))
	defer srv.Close()
	old := Endpoint
	Endpoint = srv.URL
	defer func() { Endpoint = old }()

	if _, err := New().Rate(context.Background(), "GBP", "XXX"); err != ErrUnknownCode {
		t.Errorf("unknown code = %v, want ErrUnknownCode", err)
	}
}

func TestProviderErrorSurfaces(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	old := Endpoint
	Endpoint = srv.URL
	defer func() { Endpoint = old }()

	if _, err := New().Rate(context.Background(), "GBP", "EUR"); err == nil {
		t.Error("a 500 from the provider should be an error")
	}
}
