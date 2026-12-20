package graph

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/angelospanag/companies-house-neo4j-go/internal/companieshouse"
)

// fakeSource serves companies from maps; a missing company or list is ErrNotFound, and
// numbers in fail fail with another error.
type fakeSource struct {
	companies map[string]bool
	officers  map[string][]companieshouse.Officer
	pscs      map[string][]companieshouse.PSC
	fail      map[string]bool
}

func (s *fakeSource) err(number string) error {
	if s.fail[number] {
		return errors.New("boom")
	}
	return fmt.Errorf("company %s: %w", number, companieshouse.ErrNotFound)
}

func (s *fakeSource) GetCompany(
	_ context.Context,
	n string,
) (*companieshouse.CompanyProfile, error) {
	if !s.companies[n] || s.fail[n] {
		return nil, s.err(n)
	}
	return &companieshouse.CompanyProfile{CompanyNumber: n, CompanyName: "Company " + n}, nil
}

func (s *fakeSource) GetOfficers(_ context.Context, n string) ([]companieshouse.Officer, error) {
	if o, ok := s.officers[n]; ok {
		return o, nil
	}
	return nil, s.err(n)
}

func (s *fakeSource) GetPSCs(_ context.Context, n string) ([]companieshouse.PSC, error) {
	if p, ok := s.pscs[n]; ok {
		return p, nil
	}
	return nil, s.err(n)
}

// fakeStore records what it is asked to save.
type fakeStore struct {
	companies []string
	officers  []string // "company/officer name"
	pscs      []string // "company/psc name"
	err       error
}

func (s *fakeStore) SaveCompany(_ context.Context, c *companieshouse.CompanyProfile) error {
	s.companies = append(s.companies, c.CompanyNumber)
	return s.err
}

func (s *fakeStore) SaveOfficer(_ context.Context, n string, o *companieshouse.Officer) error {
	s.officers = append(s.officers, n+"/"+o.Name)
	return s.err
}

func (s *fakeStore) SavePSC(_ context.Context, n string, p *companieshouse.PSC) error {
	s.pscs = append(s.pscs, n+"/"+p.Name)
	return s.err
}

func uk(number string) *companieshouse.Identification {
	return &companieshouse.Identification{
		LegalAuthority:     "Companies Act 2006",
		RegistrationNumber: number,
	}
}

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestWalk(t *testing.T) {
	src := &fakeSource{
		companies: map[string]bool{"00000001": true, "00000002": true, "00000003": true},
		officers: map[string][]companieshouse.Officer{
			"00000001": {
				{Name: "Jane Doe", OfficerRole: "director"},
				// Followed: a UK corporate officer, written without its leading zeros.
				{Name: "Two Ltd", OfficerRole: "corporate-director", Identification: uk("2")},
			},
			"00000002": {
				// A cycle back to the starting company: not visited twice.
				{
					Name:           "One Ltd",
					OfficerRole:    "corporate-secretary",
					Identification: uk("00000001"),
				},
			},
		},
		pscs: map[string][]companieshouse.PSC{
			"00000001": {
				{
					Name:           "Three Ltd",
					Kind:           "corporate-entity-person-with-significant-control",
					Identification: uk("00000003"),
				},
				// Not followed: registered abroad.
				{
					Name: "Foreign GmbH",
					Kind: "corporate-entity-person-with-significant-control",
					Identification: &companieshouse.Identification{
						CountryRegistered:  "Germany",
						RegistrationNumber: "4",
					},
				},
			},
			// 00000002 and 00000003 have no PSC list: taken as empty.
		},
	}
	store := &fakeStore{}
	w := NewWalker(src, store, discard)

	if err := w.Walk(t.Context(), "00000001"); err != nil {
		t.Fatal(err)
	}

	if want := []string{"00000001", "00000002", "00000003"}; !slices.Equal(store.companies, want) {
		t.Errorf("companies = %v, want %v", store.companies, want)
	}
	if want := []string{
		"00000001/Jane Doe", "00000001/Two Ltd", "00000002/One Ltd",
	}; !slices.Equal(store.officers, want) {
		t.Errorf("officers = %v, want %v", store.officers, want)
	}
	if want := []string{
		"00000001/Three Ltd",
		"00000001/Foreign GmbH",
	}; !slices.Equal(
		store.pscs,
		want,
	) {
		t.Errorf("pscs = %v, want %v", store.pscs, want)
	}
	if got := w.Companies(); got != 3 {
		t.Errorf("Companies() = %d, want 3", got)
	}
}

func TestWalkSkipsRelatedCompaniesThatFail(t *testing.T) {
	src := &fakeSource{
		companies: map[string]bool{"00000001": true},
		officers: map[string][]companieshouse.Officer{
			"00000001": {
				{
					Name:           "Missing Ltd",
					OfficerRole:    "corporate-director",
					Identification: uk("00000002"),
				},
				{
					Name:           "Broken Ltd",
					OfficerRole:    "corporate-director",
					Identification: uk("00000003"),
				},
			},
		},
		fail: map[string]bool{"00000003": true},
	}
	store := &fakeStore{}

	if err := NewWalker(src, store, discard).Walk(t.Context(), "00000001"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"00000001"}; !slices.Equal(store.companies, want) {
		t.Errorf("companies = %v, want %v", store.companies, want)
	}
}

func TestWalkStartingCompanyNotFound(t *testing.T) {
	w := NewWalker(&fakeSource{}, &fakeStore{}, discard)
	if err := w.Walk(t.Context(), "00000001"); !errors.Is(err, companieshouse.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestWalkStoreError(t *testing.T) {
	src := &fakeSource{companies: map[string]bool{"00000001": true}}
	storeErr := errors.New("neo4j down")
	w := NewWalker(src, &fakeStore{err: storeErr}, discard)
	if err := w.Walk(t.Context(), "00000001"); !errors.Is(err, storeErr) {
		t.Errorf("err = %v, want %v", err, storeErr)
	}
}
