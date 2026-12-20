# AGENTS.md

This file provides guidance to AI coding agents working with code in this repository.

## Commands

All tasks run via `mise run <task>`. The toolchain (Go 1.27.5, golangci-lint 2.16.0) is pinned in `mise.toml`. govulncheck is a Go tool dependency in `go.mod`, run with `go tool govulncheck`.

| Task | Command |
|---|---|
| Build `bin/chneo4j` | `mise run build` |
| Format | `mise run fmt` |
| Lint | `mise run lint` |
| Run tests (race detector) | `mise run test` |
| Vulnerability audit | `mise run vuln` |
| All of the above but build | `mise run check` |
| Upgrade dependencies | `mise run deps` |

## Architecture

This is a CLI application — there is no web server. Given a UK company number, it stores the company's network (officers, persons with significant control) in Neo4j, following corporate officers and corporate PSCs recursively.

- `cmd/chneo4j` — CLI entry point. `run()` parses arguments (stdlib `flag`), loads config, connects to Neo4j and walks the network; `main()` only loads `.env`, wires signals and sets the exit code, so `run()` is testable.
- `internal/config` — env-var config (`caarlos0/env` struct tags); `.env` is loaded by `godotenv` in `main()`, and real environment variables win.
- `internal/companieshouse` — Companies House Public Data API client: Basic auth (API key as username, empty password), token-bucket rate limiting (`golang.org/x/time/rate`; the API allows 600 requests per 5 minutes per key — don't bypass it), retries on 429/5xx with jittered backoff, and pagination of officer and PSC lists.
  - `Identification.UKRegistrationNumber` normalises the free-text registration number of a corporate officer or PSC to the 8-character Companies House form, and returns "" for entities registered abroad. Only those numbers are followed.
- `internal/graph` — `Walker` walks the network through the `Source` and `Store` interfaces, visiting each company once. Failing to fetch the starting company is an error; failing to fetch a related company or a list is a logged warning. `Neo4jStore` implements `Store` with Cypher `MERGE`s, so writes are idempotent; see its doc comment for the graph schema.

Dependencies: `neo4j-go-driver/v6`, `caarlos0/env/v11`, `joho/godotenv`, `golang.org/x/time`.

## Testing

Tests need no API key: the client is tested against `httptest` servers, and the walker against in-memory fakes of `Source` and `Store`.

`internal/graph/neo4j_test.go` runs against a real Neo4j and is skipped unless `NEO4J_TEST_URI` is set (with `NEO4J_TEST_PASSWORD`, and optionally `NEO4J_TEST_USER`). It **deletes everything in that database**, so point it only at a throwaway one. CI runs it against a Neo4j service container. Locally:

```bash
podman run -d --rm --name chneo4j-test -p 17687:7687 -e NEO4J_AUTH=neo4j/password neo4j:2026.10.1-community-trixie
NEO4J_TEST_URI=neo4j://localhost:17687 NEO4J_TEST_PASSWORD=password mise run test
podman stop chneo4j-test
```

## Key constraints

- `.env` is gitignored. Never commit it or any file containing `COMPANIES_HOUSE_API_KEY`.
- Keep the Neo4j image tag in `compose.yml` and in the CI test job's service container in step.
