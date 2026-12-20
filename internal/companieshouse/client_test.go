package companieshouse

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewClient("test-key", 1000, 1000).WithBaseURL(srv.URL + "/")
}

func writeJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Error(err)
	}
}

func TestGetCompany(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/company/00610095"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "test-key" || pass != "" {
			t.Errorf(
				"basic auth = %q, %q, %v; want the API key and an empty password",
				user,
				pass,
				ok,
			)
		}
		writeJSON(t, w, map[string]any{
			"company_number": "00610095",
			"company_name":   "WATERSTONES BOOKSELLERS LIMITED",
			"registered_office_address": map[string]string{
				"address_line_1": "203-206 Piccadilly",
				"locality":       "London",
				"postal_code":    "W1J 9HD",
			},
		})
	})

	got, err := c.GetCompany(t.Context(), "00610095")
	if err != nil {
		t.Fatal(err)
	}
	if got.CompanyName != "WATERSTONES BOOKSELLERS LIMITED" {
		t.Errorf("CompanyName = %q", got.CompanyName)
	}
	if got, want := got.RegisteredOfficeAddress.String(), "203-206 Piccadilly, London, W1J 9HD"; got != want {
		t.Errorf("address = %q, want %q", got, want)
	}
}

func TestGetCompanyNotFound(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	if _, err := c.GetCompany(t.Context(), "99999999"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestGetOfficersPaginates(t *testing.T) {
	const total = 230
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/company/00610095/officers"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		start, _ := strconv.Atoi(r.URL.Query().Get("start_index"))
		size, _ := strconv.Atoi(r.URL.Query().Get("items_per_page"))
		var items []map[string]string
		for i := start; i < min(start+size, total); i++ {
			items = append(items, map[string]string{"name": fmt.Sprint("officer ", i)})
		}
		writeJSON(t, w, map[string]any{"items": items, "total_results": total})
	})

	got, err := c.GetOfficers(t.Context(), "00610095")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != total {
		t.Fatalf("got %d officers, want %d", len(got), total)
	}
	if got[total-1].Name != fmt.Sprint("officer ", total-1) {
		t.Errorf("last officer = %q", got[total-1].Name)
	}
}

func TestGetPSCsRetriesTooManyRequests(t *testing.T) {
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/company/00610095/persons-with-significant-control"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		writeJSON(t, w, map[string]any{
			"items":         []map[string]string{{"name": "Jane Doe"}},
			"total_results": 1,
		})
	})

	got, err := c.GetPSCs(t.Context(), "00610095")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Jane Doe" {
		t.Errorf("got %+v", got)
	}
	if n := calls.Load(); n != 2 {
		t.Errorf("made %d requests, want 2", n)
	}
}

func TestFetchUnexpectedStatus(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	_, err := c.GetCompany(t.Context(), "00610095")
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want an unexpected status error", err)
	}
}
