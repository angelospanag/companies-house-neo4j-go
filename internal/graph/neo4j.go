package graph

import (
	"context"

	"github.com/angelospanag/companies-house-neo4j-go/internal/companieshouse"
	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
)

// Neo4jStore writes the graph to Neo4j. It MERGEs every node and relationship, so storing a
// company twice, or companies whose networks overlap, doesn't create duplicates.
//
// Nodes:
//   - (:Company {company_number}) for companies, and for UK-registered corporate officers and
//     PSCs, which therefore merge with the companies the walk reaches through them
//   - (:Company {name}) for corporate officers and PSCs with no UK company number
//   - (:Officer {officer_id}) for officers who are people
//   - (:Individual {psc_id}) for PSCs that aren't corporate entities
//
// Relationships, from the company: HAS_OFFICER, HAS_CORPORATE_OFFICER, HAS_PSC and
// HAS_CORPORATE_PSC. An officer's role and appointment dates are on HAS_OFFICER and
// HAS_CORPORATE_OFFICER, since the same officer can hold different roles in different
// companies.
type Neo4jStore struct {
	driver neo4j.Driver
}

// NewNeo4jStore returns a store that writes through driver.
func NewNeo4jStore(driver neo4j.Driver) *Neo4jStore {
	return &Neo4jStore{driver: driver}
}

func (s *Neo4jStore) write(ctx context.Context, query string, params map[string]any) error {
	_, err := neo4j.ExecuteQuery(ctx, s.driver, query, params, neo4j.EagerResultTransformer,
		neo4j.ExecuteQueryWithWritersRouting())
	return err
}

// SaveCompany stores a company.
func (s *Neo4jStore) SaveCompany(ctx context.Context, c *companieshouse.CompanyProfile) error {
	return s.write(ctx, `
		MERGE (c:Company {company_number: $company_number})
		SET c.name = $name,
		    c.status = $status,
		    c.address = $address,
		    c.incorporation_date = $incorporation_date`,
		map[string]any{
			"company_number":     c.CompanyNumber,
			"name":               c.CompanyName,
			"status":             c.CompanyStatus,
			"address":            c.RegisteredOfficeAddress.String(),
			"incorporation_date": c.DateOfCreation,
		})
}

// mergeCorporate returns a clause that MERGEs the company node co for a corporate officer or
// PSC: on its company number when it has a UK one, so it merges with the company the walk
// stores for that number, and otherwise on its name. It sets params["registration_number"].
func mergeCorporate(registrationNumber string, params map[string]any) string {
	if registrationNumber == "" {
		return `MERGE (co:Company {name: $name})`
	}
	params["registration_number"] = registrationNumber
	return `
		MERGE (co:Company {company_number: $registration_number})
		ON CREATE SET co.name = $name`
}

// SaveOfficer stores an officer of the company with the given number and links it to the
// company.
func (s *Neo4jStore) SaveOfficer(
	ctx context.Context,
	companyNumber string,
	o *companieshouse.Officer,
) error {
	params := map[string]any{
		"company_number": companyNumber,
		"name":           o.Name,
		"role":           o.OfficerRole,
		"appointed_on":   nullIfEmpty(o.AppointedOn),
		"resigned_on":    nullIfEmpty(o.ResignedOn),
	}
	if o.IsCorporate() {
		return s.write(ctx, mergeCorporate(o.UKRegistrationNumber(), params)+`
			WITH co
			MATCH (c:Company {company_number: $company_number})
			MERGE (c)-[r:HAS_CORPORATE_OFFICER]->(co)
			SET r.role = $role, r.appointed_on = $appointed_on, r.resigned_on = $resigned_on`,
			params)
	}
	id := o.ID()
	if id == "" {
		id = o.Name
	}
	params["officer_id"] = id
	return s.write(ctx, `
		MERGE (o:Officer {officer_id: $officer_id})
		SET o.name = $name
		WITH o
		MATCH (c:Company {company_number: $company_number})
		MERGE (c)-[r:HAS_OFFICER]->(o)
		SET r.role = $role, r.appointed_on = $appointed_on, r.resigned_on = $resigned_on`,
		params)
}

// SavePSC stores a person with significant control of the company with the given number and
// links it to the company.
func (s *Neo4jStore) SavePSC(
	ctx context.Context,
	companyNumber string,
	p *companieshouse.PSC,
) error {
	params := map[string]any{
		"company_number": companyNumber,
		"name":           p.Name,
		"notified_on":    nullIfEmpty(p.NotifiedOn),
		"ceased_on":      nullIfEmpty(p.CeasedOn),
	}
	if p.IsCorporate() {
		return s.write(ctx, mergeCorporate(p.UKRegistrationNumber(), params)+`
			WITH co
			MATCH (c:Company {company_number: $company_number})
			MERGE (c)-[r:HAS_CORPORATE_PSC]->(co)
			SET r.notified_on = $notified_on, r.ceased_on = $ceased_on`,
			params)
	}
	params["psc_id"] = p.Links.Self
	return s.write(ctx, `
		MERGE (psc:Individual {psc_id: $psc_id})
		SET psc.name = $name,
		    psc.notified_on = $notified_on,
		    psc.ceased_on = $ceased_on
		WITH psc
		MATCH (c:Company {company_number: $company_number})
		MERGE (c)-[:HAS_PSC]->(psc)`,
		params)
}

// nullIfEmpty returns nil for "", so Neo4j stores no property rather than an empty string.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
