# AGENTS.md

Go client for the Ista energy consumption portal (`mijn.ista.nl`), ported from `ista-rust` (which is ported from `ista-php`). The Rust crate is the behavioural reference.

- Run `scripts/check.sh` (`FULL=1` adds the coverage floor of 85%). It must exit 0 with zero findings.
- Lints are strict (see `.golangci.yml`, from the go-strong baseline). Do not lower the configuration; use `//nolint:name // specific reason` sparingly.
- Every request goes through the unexported `engine`, which owns the browser headers (`browserHeaders`, the single place for headers), redirects, per-host cookies, retries, `Retry-After`, the request window and the stats. Never bypass it.
- mijn.ista.nl answers an empty 401 to requests without browser navigation headers (`Sec-Fetch-*`).
- A 401 on an API call triggers exactly one re-login; a second 401 is an authentication error. Never turn this into a loop. The credential POST is never retried.
- Offline tests only: no test may call the live site. The live tests in `live_test.go` are behind the `live` build tag and read `ISTA_USERNAME` and `ISTA_PASSWORD` from the environment. Never request or store real credentials.
- Fixtures in `testdata/` are anonymised; never commit real names, addresses, customer ids, user keys, cookies or tokens.
- No comments beyond doc comments, no em-dashes.
