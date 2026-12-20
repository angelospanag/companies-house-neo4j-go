package main

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"
)

func TestRunArguments(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		environ []string
		want    string
	}{
		{"no company number", nil, nil, "exactly one company number"},
		{
			"two company numbers",
			[]string{"00000001", "00000002"},
			nil,
			"exactly one company number",
		},
		{"missing configuration", []string{"00000001"}, nil, "COMPANIES_HOUSE_API_KEY"},
		{
			"bad Neo4j URI",
			[]string{"00000001"},
			[]string{
				"COMPANIES_HOUSE_API_KEY=key",
				"NEO4J_PASSWORD=secret",
				"NEO4J_URI=ftp://nowhere",
			},
			"neo4j",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stderr bytes.Buffer
			err := run(t.Context(), c.args, c.environ, &stderr)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("run() error = %v, want it to mention %q", err, c.want)
			}
		})
	}
}

func TestRunHelp(t *testing.T) {
	var stderr bytes.Buffer
	if err := run(t.Context(), []string{"-h"}, nil, &stderr); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("run(-h) error = %v, want flag.ErrHelp", err)
	}
	if !strings.Contains(stderr.String(), "Usage: chneo4j COMPANY_NUMBER") {
		t.Errorf("usage = %q", stderr.String())
	}
}
