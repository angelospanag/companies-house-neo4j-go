package companieshouse

import "testing"

func TestNormalizeCompanyNumber(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"00610095", "00610095"},
		{"48839", "00048839"},
		{"Sc095000", "SC095000"},
		{"R123", "R0000123"},
		{" 0061 0095 ", "00610095"},
		{"HRB12345", ""},
		{"123456789", ""},
		{"", ""},
		{"ABC", ""},
	}
	for _, c := range cases {
		if got := normalizeCompanyNumber(c.input); got != c.want {
			t.Errorf("normalizeCompanyNumber(%q) = %q, want %q", c.input, got, c.want)
		}
	}
}

func TestUKRegistrationNumber(t *testing.T) {
	cases := []struct {
		name string
		id   *Identification
		want string
	}{
		{"nil", nil, ""},
		{"no number", &Identification{CountryRegistered: "England"}, ""},
		{
			"Companies Act",
			&Identification{LegalAuthority: "Companies Act 2006", RegistrationNumber: "610095"},
			"00610095",
		},
		{
			"Companies House",
			&Identification{PlaceRegistered: "Companies House", RegistrationNumber: "00610095"},
			"00610095",
		},
		{
			"England & Wales",
			&Identification{CountryRegistered: "England & Wales", RegistrationNumber: "00610095"},
			"00610095",
		},
		{
			"U.K.",
			&Identification{CountryRegistered: "U.K.", RegistrationNumber: "00610095"},
			"00610095",
		},
		{"no country", &Identification{RegistrationNumber: "00610095"}, "00610095"},
		{"Germany", &Identification{CountryRegistered: "Germany", RegistrationNumber: "12345"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.id.UKRegistrationNumber(); got != c.want {
				t.Errorf("UKRegistrationNumber() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestOfficer(t *testing.T) {
	o := Officer{OfficerRole: "corporate-director"}
	o.Links.Officer.Appointments = "/officers/abc-123/appointments"
	if !o.IsCorporate() {
		t.Error("corporate-director: IsCorporate() = false")
	}
	if got := o.ID(); got != "abc-123" {
		t.Errorf("ID() = %q, want abc-123", got)
	}

	person := Officer{OfficerRole: "director"}
	if person.IsCorporate() {
		t.Error("director: IsCorporate() = true")
	}
	if got := person.ID(); got != "" {
		t.Errorf("ID() with no link = %q, want empty", got)
	}
	if got := person.UKRegistrationNumber(); got != "" {
		t.Errorf("UKRegistrationNumber() with no identification = %q, want empty", got)
	}
}

func TestPSCIsCorporate(t *testing.T) {
	if !(&PSC{Kind: "corporate-entity-person-with-significant-control"}).IsCorporate() {
		t.Error("corporate entity: IsCorporate() = false")
	}
	if (&PSC{Kind: "individual-person-with-significant-control"}).IsCorporate() {
		t.Error("individual: IsCorporate() = true")
	}
}

func TestAddressString(t *testing.T) {
	a := Address{Premises: "1", AddressLine1: "High Street", Locality: "London", Country: "England"}
	if got, want := a.String(), "1, High Street, London, England"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	if got := (Address{}).String(); got != "" {
		t.Errorf("empty String() = %q", got)
	}
}
