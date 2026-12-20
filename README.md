# companies-house-neo4j-go

A proof of concept CLI app that stores the full graph network (officers, persons with significant control) of a UK company in [Neo4j](https://neo4j.com) using the [Companies House Public Data API](https://developer-specs.company-information.service.gov.uk/companies-house-public-data-api/reference).

![Graph company data of Waterstones Booksellers Limited (00610095)](images/neo4j-query-example.png)
*Graph company data of [Waterstones Booksellers Limited (00610095)](https://find-and-update.company-information.service.gov.uk/company/00610095)*

## Features

- Stores a company, its officers and its persons with significant control (PSCs) as a Neo4j graph
- Follows UK-registered corporate officers and corporate PSCs recursively, visiting each company once
- Stays within the Companies House rate limit (600 requests per 5 minutes) and retries when throttled
- Idempotent: running it again, or on companies whose networks overlap, adds no duplicates
- Single static binary, no runtime dependencies

## Getting Started

[mise](https://mise.jdx.dev/) manages the pinned toolchain (Go 1.27, golangci-lint).

```bash
# macOS / Linux
curl https://mise.run | sh

# Windows
winget install jdx.mise
```

Activate mise in your shell (`~/.zshrc`):

```zsh
eval "$(mise activate zsh)"
```

Then, in the repo:

```bash
mise trust         # one-time
mise install       # downloads Go and golangci-lint
mise run build     # builds bin/chneo4j
```

Or install the binary straight into `$GOBIN`:

```bash
go install github.com/angelospanag/companies-house-neo4j-go/cmd/chneo4j@latest
```

Create a `.env` file in the directory you run it from. Generate an API key using the [Companies House API guidelines](https://developer-specs.company-information.service.gov.uk/guides/authorisation).

```dotenv
COMPANIES_HOUSE_API_KEY="change_me"

NEO4J_URI="neo4j://localhost:7687"
NEO4J_USER="neo4j"
NEO4J_PASSWORD="password"
```

Variables already set in the environment take precedence over `.env`.

Optionally run Neo4j as a container:

```bash
podman compose up -d neo4j   # or: docker compose up -d neo4j
```

## Usage

```bash
chneo4j <COMPANY_NUMBER>
```

Example — Waterstones Booksellers Limited:

```bash
chneo4j 00610095
```

Without installing, use `go run ./cmd/chneo4j` in place of `chneo4j`.

| Variable                   | Default                                          | Description                                   |
|----------------------------|--------------------------------------------------|-----------------------------------------------|
| `COMPANIES_HOUSE_API_KEY`  | required                                         | Companies House API key                       |
| `NEO4J_PASSWORD`           | required                                         | Neo4j password                                |
| `NEO4J_URI`                | `neo4j://localhost:7687`                         | Neo4j URI                                     |
| `NEO4J_USER`               | `neo4j`                                          | Neo4j user                                    |
| `COMPANIES_HOUSE_BASE_URL` | `https://api.company-information.service.gov.uk` | Companies House API base URL                  |
| `RATE_LIMIT_RPS`           | `2`                                              | Sustained Companies House requests per second |
| `RATE_LIMIT_BURST`         | `10`                                             | Requests allowed in a burst                   |
| `LOG_LEVEL`                | `INFO`                                           | `DEBUG`, `INFO`, `WARN` or `ERROR`            |

## Graph

| Node                          | For                                                                    |
|-------------------------------|------------------------------------------------------------------------|
| `(:Company {company_number})` | Companies, including UK-registered corporate officers and PSCs         |
| `(:Company {name})`           | Corporate officers and PSCs registered abroad, which have no UK number |
| `(:Officer {officer_id})`     | Officers who are people                                                |
| `(:Individual {psc_id})`      | PSCs that aren't corporate entities                                    |

Relationships go from a company to `HAS_OFFICER`, `HAS_CORPORATE_OFFICER`, `HAS_PSC` and
`HAS_CORPORATE_PSC`. An officer's role and appointment dates are on the relationship, since
the same person can hold different roles in different companies.

Corporate officers and PSCs registered abroad are stored but not followed, since Companies
House has no data on them.

## Development

| Command              | Description                                           |
|----------------------|-------------------------------------------------------|
| `mise run build`     | Build the `chneo4j` binary into `bin/`                |
| `mise run test`      | Run tests with the race detector                      |
| `mise run fmt`       | Format code via `golangci-lint fmt`                   |
| `mise run lint`      | Lint code via `golangci-lint run`                     |
| `mise run vuln`      | Scan dependencies for known vulnerabilities           |
| `mise run deps`      | Update dependencies                                   |
| `mise run check`     | Format, lint, test and audit; run before pushing      |
| `mise run clean`     | Remove build artifacts                                |

The Neo4j integration test runs only when `NEO4J_TEST_URI` is set, and empties that
database; see [AGENTS.md](AGENTS.md).
