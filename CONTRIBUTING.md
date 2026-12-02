# Contributing

Contributions are welcome. Before opening a pull request run `scripts/check.sh` (set `FULL=1` for the coverage gate); see [docs/testing.md](docs/testing.md).

- Include a regression test for every bug fix and update the Markdown examples when the public API changes.
- Follow the go-strong house rules enforced by `.golangci.yml`: errors are values wrapped with `%w`, `context.Context` first, no package-level mutable state, no `init()`, no panics or printing in library code, doc comments on every exported identifier, external test packages with `t.Parallel()`.
- Where a linter is wrong for one spot use `//nolint:name // specific reason`; never lower the configuration.
- Keep `go.sum` committed so CI is reproducible.
- Never commit real names, addresses, customer ids, user keys, cookies, CSRF tokens or credentials. Fixtures hold obvious placeholders; replace every session value of a captured page before adding it.
- Error messages must never contain credentials, cookies, tokens, response bodies or URL query strings.
- Do not add comments that restate code, and no em-dashes in text.
