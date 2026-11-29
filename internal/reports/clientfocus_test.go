package reports

import (
	"strings"
	"testing"
)

func rev(pairs ...any) []ClientRevenue {
	var out []ClientRevenue
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, ClientRevenue{
			Name:          pairs[i].(string),
			InvoicedCents: int64(pairs[i+1].(int)),
		})
	}
	return out
}

func TestClientFocusDominant(t *testing.T) {
	f := ClientFocusOf(rev("Meridian", 4_050_000, "Northgate", 1_840_000, "Osei", 890_000), "$")
	// 4.05m of 6.78m = 60%.
	if !strings.Contains(f.Headline, "carrying the year") {
		t.Errorf("headline for 60%% share = %q", f.Headline)
	}
	if !strings.Contains(f.Detail, "60%") {
		t.Errorf("detail should state the share: %q", f.Detail)
	}
	if !strings.Contains(f.Detail, "Meridian") {
		t.Errorf("detail should name the client: %q", f.Detail)
	}
}

func TestClientFocusBalanced(t *testing.T) {
	// 40% top share: spread, not dominance.
	f := ClientFocusOf(rev("A", 400_000, "B", 350_000, "C", 250_000), "$")
	if !strings.Contains(f.Headline, "balanced") {
		t.Errorf("headline for 40%% share = %q", f.Headline)
	}
}

func TestClientFocusHealthySpread(t *testing.T) {
	// 25% top share: no concern to raise.
	f := ClientFocusOf(rev("A", 250_000, "B", 250_000, "C", 250_000, "D", 250_000), "$")
	if !strings.Contains(f.Headline, "No single client dominates") {
		t.Errorf("headline for 25%% share = %q", f.Headline)
	}
}

func TestClientFocusSingleClient(t *testing.T) {
	f := ClientFocusOf(rev("Only", 500_000), "$")
	if !strings.Contains(f.Headline, "one client") {
		t.Errorf("headline for a single client = %q", f.Headline)
	}
	if !strings.Contains(f.Detail, "100%") {
		t.Errorf("detail should say 100%%: %q", f.Detail)
	}
}

func TestClientFocusEmpty(t *testing.T) {
	for _, in := range [][]ClientRevenue{nil, rev("Zero", 0)} {
		f := ClientFocusOf(in, "$")
		// No data must produce silence, not a fabricated observation.
		if f.Headline != "" || f.Detail != "" {
			t.Errorf("empty input produced %+v", f)
		}
	}
}

func TestClientFocusRespectsCurrency(t *testing.T) {
	f := ClientFocusOf(rev("A", 4_000_000, "B", 1_000_000), "£")
	if strings.Contains(f.Detail, "$") {
		t.Errorf("detail used $ for a £ ledger: %q", f.Detail)
	}
	if !strings.Contains(f.Detail, "£") {
		t.Errorf("detail should use the ledger symbol: %q", f.Detail)
	}
}
