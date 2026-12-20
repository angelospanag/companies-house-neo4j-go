package companieshouse

import "strings"

// CompanyProfile is returned by GET /company/{company_number}. Only the fields this tool
// stores are decoded.
type CompanyProfile struct {
	CompanyNumber           string  `json:"company_number"`
	CompanyName             string  `json:"company_name"`
	CompanyStatus           string  `json:"company_status"`
	DateOfCreation          string  `json:"date_of_creation"`
	RegisteredOfficeAddress Address `json:"registered_office_address"`
}

// Officer is an item of GET /company/{company_number}/officers: a director, secretary and so
// on. Corporate officers are companies themselves.
type Officer struct {
	Name           string          `json:"name"`
	OfficerRole    string          `json:"officer_role"`
	AppointedOn    string          `json:"appointed_on"`
	ResignedOn     string          `json:"resigned_on,omitempty"`
	Identification *Identification `json:"identification,omitempty"`
	Links          OfficerLinks    `json:"links"`
}

type OfficerLinks struct {
	Officer OfficerLinkItem `json:"officer"`
}

type OfficerLinkItem struct {
	Appointments string `json:"appointments"`
}

// IsCorporate reports whether the officer is a company rather than a person: a
// corporate-director, corporate-secretary, corporate-nominee-director and so on.
func (o *Officer) IsCorporate() bool {
	return strings.HasPrefix(o.OfficerRole, "corporate-")
}

// ID returns the officer's Companies House ID, taken from the link to their appointments
// (/officers/{id}/appointments), or "" if there is no such link.
func (o *Officer) ID() string {
	rest, ok := strings.CutPrefix(o.Links.Officer.Appointments, "/officers/")
	if !ok {
		return ""
	}
	id, _, _ := strings.Cut(rest, "/")
	return id
}

// UKRegistrationNumber returns the company number of a corporate officer registered in the
// UK; see Identification.UKRegistrationNumber.
func (o *Officer) UKRegistrationNumber() string {
	return o.Identification.UKRegistrationNumber()
}

// PSC is an item of GET /company/{company_number}/persons-with-significant-control.
type PSC struct {
	Name           string          `json:"name"`
	Kind           string          `json:"kind"` // individual-person-with-significant-control | corporate-entity-person-with-significant-control | ...
	NotifiedOn     string          `json:"notified_on"`
	CeasedOn       string          `json:"ceased_on,omitempty"`
	Identification *Identification `json:"identification,omitempty"`
	Links          PSCLinks        `json:"links"`
}

type PSCLinks struct {
	Self string `json:"self"`
}

// IsCorporate reports whether the PSC is a corporate entity.
func (p *PSC) IsCorporate() bool {
	return strings.Contains(p.Kind, "corporate-entity")
}

// UKRegistrationNumber returns the company number of a corporate PSC registered in the UK;
// see Identification.UKRegistrationNumber.
func (p *PSC) UKRegistrationNumber() string {
	return p.Identification.UKRegistrationNumber()
}

// Identification describes the company behind a corporate officer or corporate PSC.
type Identification struct {
	LegalAuthority     string `json:"legal_authority"`
	LegalForm          string `json:"legal_form"`
	RegistrationNumber string `json:"registration_number,omitempty"`
	CountryRegistered  string `json:"country_registered,omitempty"`
	PlaceRegistered    string `json:"place_registered,omitempty"`
}

// UKRegistrationNumber returns the Companies House company number, in the canonical
// 8-character form, when the entity is registered in the UK, and "" otherwise or when id is
// nil. The identification block is free text typed in by the filer, so the number and country
// come in many spellings ("48839", "Sc095000", "England & Wales", "Uk"); anything that doesn't
// normalise to a valid Companies House number is treated as non-UK.
func (id *Identification) UKRegistrationNumber() string {
	if id == nil || id.RegistrationNumber == "" || !id.isUK() {
		return ""
	}
	return normalizeCompanyNumber(id.RegistrationNumber)
}

func (id *Identification) isUK() bool {
	// "Companies Act" in the legal authority, or "Companies House" as the place registered,
	// are the most reliable UK signals.
	if strings.Contains(strings.ToLower(id.LegalAuthority), "companies act") ||
		strings.Contains(strings.ToLower(id.PlaceRegistered), "companies house") {
		return true
	}
	c := normalizeCountry(id.CountryRegistered)
	if c == "" || strings.HasPrefix(c, "united kingdom") {
		return true
	}
	switch c {
	case "uk", "gb", "great britain", "britain",
		"england", "wales", "scotland", "northern ireland",
		"england and wales":
		return true
	}
	return false
}

// normalizeCountry lowercases a free-text country, spells out "&" and drops dots and repeated
// spaces, so "England & Wales" and "U.K." compare equal to "england and wales" and "uk".
func normalizeCountry(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "&", " and "))
	s = strings.ReplaceAll(s, ".", "")
	return strings.Join(strings.Fields(s), " ")
}

// normalizeCompanyNumber returns s as an 8-character Companies House company number: upper
// case, with the digits zero-padded after any letter prefix ("48839" → "00048839",
// "Sc095000" → "SC095000", "R123" → "R0000123"). It returns "" when s isn't shaped like a
// Companies House number.
func normalizeCompanyNumber(s string) string {
	s = strings.ToUpper(strings.Join(strings.Fields(s), ""))
	prefix := strings.TrimRightFunc(s, func(r rune) bool { return r >= '0' && r <= '9' })
	digits := s[len(prefix):]
	if len(prefix) > 2 || digits == "" || len(s) > 8 {
		return ""
	}
	for _, r := range prefix {
		if r < 'A' || r > 'Z' {
			return ""
		}
	}
	return prefix + strings.Repeat("0", 8-len(s)) + digits
}

// Address is a postal address.
type Address struct {
	CareOf       string `json:"care_of,omitempty"`
	POBox        string `json:"po_box,omitempty"`
	Premises     string `json:"premises,omitempty"`
	AddressLine1 string `json:"address_line_1"`
	AddressLine2 string `json:"address_line_2,omitempty"`
	Locality     string `json:"locality,omitempty"`
	Region       string `json:"region,omitempty"`
	PostalCode   string `json:"postal_code,omitempty"`
	Country      string `json:"country,omitempty"`
}

// String joins the address's non-empty parts with commas.
func (a Address) String() string {
	var parts []string
	for _, p := range []string{
		a.CareOf, a.POBox, a.Premises, a.AddressLine1, a.AddressLine2,
		a.Locality, a.Region, a.PostalCode, a.Country,
	} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}
