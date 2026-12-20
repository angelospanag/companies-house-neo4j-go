package graph

import (
	"context"
	"os"
	"testing"

	"github.com/angelospanag/companies-house-neo4j-go/internal/companieshouse"
	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
)

// newTestStore connects to the Neo4j at NEO4J_TEST_URI, skipping the test if it is unset, and
// empties the database. Point it only at a throwaway database.
func newTestStore(t *testing.T) (*Neo4jStore, neo4j.Driver) {
	t.Helper()
	uri := os.Getenv("NEO4J_TEST_URI")
	if uri == "" {
		t.Skip("NEO4J_TEST_URI not set")
	}
	user := cmp(os.Getenv("NEO4J_TEST_USER"), "neo4j")
	driver, err := neo4j.NewDriver(uri, neo4j.BasicAuth(user, os.Getenv("NEO4J_TEST_PASSWORD"), ""))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = driver.Close(context.Background()) })
	if err := driver.VerifyConnectivity(t.Context()); err != nil {
		t.Fatal(err)
	}
	store := NewNeo4jStore(driver)
	if err := store.write(t.Context(), "MATCH (n) DETACH DELETE n", nil); err != nil {
		t.Fatal(err)
	}
	return store, driver
}

func cmp(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// count returns the single integer the query returns.
func count(t *testing.T, driver neo4j.Driver, query string) int64 {
	t.Helper()
	res, err := neo4j.ExecuteQuery(t.Context(), driver, query, nil, neo4j.EagerResultTransformer)
	if err != nil {
		t.Fatal(err)
	}
	n, _, err := neo4j.GetRecordValue[int64](res.Records[0], "n")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestNeo4jStore(t *testing.T) {
	store, driver := newTestStore(t)
	ctx := t.Context()

	one := &companieshouse.CompanyProfile{
		CompanyNumber:  "00000001",
		CompanyName:    "ONE LIMITED",
		CompanyStatus:  "active",
		DateOfCreation: "1959-01-01",
		RegisteredOfficeAddress: companieshouse.Address{
			AddressLine1: "1 High Street",
			Locality:     "London",
		},
	}
	two := &companieshouse.CompanyProfile{CompanyNumber: "00000002", CompanyName: "TWO LIMITED"}

	director := companieshouse.Officer{
		Name:        "DOE, Jane",
		OfficerRole: "director",
		AppointedOn: "2020-01-01",
	}
	director.Links.Officer.Appointments = "/officers/jane-1/appointments"
	secretary := director
	secretary.OfficerRole = "secretary"
	corporate := companieshouse.Officer{
		Name:        "TWO LIMITED",
		OfficerRole: "corporate-director",
		// Written without leading zeros, so it is stored under the canonical number.
		Identification: &companieshouse.Identification{
			LegalAuthority:     "Companies Act 2006",
			RegistrationNumber: "2",
		},
	}
	foreign := companieshouse.PSC{
		Name: "FOREIGN GMBH",
		Kind: "corporate-entity-person-with-significant-control",
		Identification: &companieshouse.Identification{
			CountryRegistered:  "Germany",
			RegistrationNumber: "HRB1",
		},
	}
	individual := companieshouse.PSC{
		Name: "Ms Jane Doe",
		Kind: "individual-person-with-significant-control",
	}
	individual.Links.Self = "/company/00000001/persons-with-significant-control/individual/abc"

	// Everything twice, to show that storing is idempotent.
	for range 2 {
		for _, err := range []error{
			store.SaveCompany(ctx, one),
			store.SaveOfficer(ctx, "00000001", &director),
			store.SaveOfficer(ctx, "00000001", &corporate),
			store.SavePSC(ctx, "00000001", &foreign),
			store.SavePSC(ctx, "00000001", &individual),
			store.SaveCompany(ctx, two),
			store.SaveOfficer(ctx, "00000002", &secretary),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	cases := []struct {
		query string
		want  int64
	}{
		{"MATCH (c:Company) RETURN count(c) AS n", 3},
		{`MATCH (c:Company {company_number: "00000001", name: "ONE LIMITED",
			address: "1 High Street, London", incorporation_date: "1959-01-01"}) RETURN count(c) AS n`, 1},
		// The corporate officer merged with the company stored for its number.
		{
			`MATCH (:Company {company_number: "00000001"})-[:HAS_CORPORATE_OFFICER {role: "corporate-director"}]->
			(:Company {company_number: "00000002", name: "TWO LIMITED"}) RETURN count(*) AS n`,
			1,
		},
		{`MATCH (:Company {company_number: "00000001"})-[:HAS_CORPORATE_PSC]->
			(c:Company {name: "FOREIGN GMBH"}) WHERE c.company_number IS NULL RETURN count(*) AS n`, 1},
		// One officer, with a different role in each company.
		{`MATCH (o:Officer {officer_id: "jane-1", name: "DOE, Jane"}) RETURN count(o) AS n`, 1},
		{
			`MATCH (:Company {company_number: "00000001"})-[r:HAS_OFFICER {role: "director"}]->(:Officer)
			WHERE r.resigned_on IS NULL RETURN count(r) AS n`,
			1,
		},
		{
			`MATCH (:Company {company_number: "00000002"})-[:HAS_OFFICER {role: "secretary"}]->(:Officer)
			RETURN count(*) AS n`,
			1,
		},
		{
			`MATCH (:Company {company_number: "00000001"})-[:HAS_PSC]->(:Individual {name: "Ms Jane Doe"})
			RETURN count(*) AS n`,
			1,
		},
		{"MATCH ()-[r]->() RETURN count(r) AS n", 5},
	}
	for _, c := range cases {
		if got := count(t, driver, c.query); got != c.want {
			t.Errorf("%s\n= %d, want %d", c.query, got, c.want)
		}
	}
}
