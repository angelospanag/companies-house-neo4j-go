// Package graph walks a company's network of officers and persons with significant control
// (PSCs) and stores it. Corporate officers and corporate PSCs registered in the UK are
// companies themselves, so the walk follows them recursively, visiting each company once.
package graph

import (
	"context"
	"errors"
	"log/slog"

	"github.com/angelospanag/companies-house-neo4j-go/internal/companieshouse"
)

// Source fetches company data. *companieshouse.Client implements it.
type Source interface {
	GetCompany(ctx context.Context, companyNumber string) (*companieshouse.CompanyProfile, error)
	GetOfficers(ctx context.Context, companyNumber string) ([]companieshouse.Officer, error)
	GetPSCs(ctx context.Context, companyNumber string) ([]companieshouse.PSC, error)
}

// Store saves the graph. *Neo4jStore implements it.
type Store interface {
	SaveCompany(ctx context.Context, c *companieshouse.CompanyProfile) error
	SaveOfficer(ctx context.Context, companyNumber string, o *companieshouse.Officer) error
	SavePSC(ctx context.Context, companyNumber string, p *companieshouse.PSC) error
}

// Walker copies company networks from a Source to a Store.
type Walker struct {
	src     Source
	store   Store
	logger  *slog.Logger
	visited map[string]bool
}

// NewWalker returns a Walker that reads from src, writes to store and logs to logger.
func NewWalker(src Source, store Store, logger *slog.Logger) *Walker {
	return &Walker{src: src, store: store, logger: logger, visited: make(map[string]bool)}
}

// Companies returns how many companies the walker has visited.
func (w *Walker) Companies() int {
	return len(w.visited)
}

// Walk stores the company with the given number, its officers and PSCs, and then the networks
// of its UK-registered corporate officers and corporate PSCs. Companies already visited are
// skipped.
//
// Failing to fetch the starting company is an error. Failing to fetch a related company or a
// list of officers or PSCs is logged as a warning and the walk carries on; a missing list is
// taken as empty. Failing to store anything is an error.
func (w *Walker) Walk(ctx context.Context, companyNumber string) error {
	return w.walk(ctx, companyNumber, true)
}

func (w *Walker) walk(ctx context.Context, number string, root bool) error {
	if w.visited[number] {
		w.logger.Debug("company already visited, skipping", "company", number)
		return nil
	}
	w.visited[number] = true

	company, err := w.src.GetCompany(ctx, number)
	switch {
	case err == nil:
	case root || ctx.Err() != nil:
		return err
	default:
		w.logger.Warn("skipping related company", "company", number, "error", err)
		return nil
	}
	if err := w.store.SaveCompany(ctx, company); err != nil {
		return err
	}
	w.logger.Info("stored company", "company", company.CompanyNumber, "name", company.CompanyName)

	officers, err := fetchList(ctx, w, number, w.src.GetOfficers)
	if err != nil {
		return err
	}
	for i := range officers {
		o := &officers[i]
		if err := w.store.SaveOfficer(ctx, company.CompanyNumber, o); err != nil {
			return err
		}
		if n := o.UKRegistrationNumber(); o.IsCorporate() && n != "" {
			if err := w.walk(ctx, n, false); err != nil {
				return err
			}
		}
	}

	pscs, err := fetchList(ctx, w, number, w.src.GetPSCs)
	if err != nil {
		return err
	}
	for i := range pscs {
		p := &pscs[i]
		if err := w.store.SavePSC(ctx, company.CompanyNumber, p); err != nil {
			return err
		}
		if n := p.UKRegistrationNumber(); p.IsCorporate() && n != "" {
			if err := w.walk(ctx, n, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// fetchList calls fetch for the company with the given number. A missing list is empty; any
// other failure is logged and taken as empty, unless ctx is done.
func fetchList[T any](
	ctx context.Context,
	w *Walker,
	number string,
	fetch func(context.Context, string) ([]T, error),
) ([]T, error) {
	items, err := fetch(ctx, number)
	switch {
	case err == nil:
		return items, nil
	case ctx.Err() != nil:
		return nil, err
	case !errors.Is(err, companieshouse.ErrNotFound):
		w.logger.Warn("skipping list", "company", number, "error", err)
	}
	return nil, nil
}
