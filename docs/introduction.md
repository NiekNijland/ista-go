---
title: Introduction
weight: 1
---

Go client for the Ista energy consumption portal at `mijn.ista.nl`.

- Reads the customers (dwellings), billing services and periods, meters, temperatures, the month-by-month history and the building averages.
- Follows the current login chain: browser navigation headers, the Keycloak OpenID Connect login (PKCE and `form_post` are handled by the portal and Keycloak, the client only follows the chain), a cookie session plus the CSRF token.
- Reads the account profile and the display language settings (read-only).
- Retries with jittered backoff, request delays, request windows, session cookies per host, proxies and polling of `MonthValues` while the server answers HTTP 425.
- Pluggable HTTP transport, clock, cache and randomness so tests never need the network.

```go
client, err := ista.New("your@email.com", "your-password")
if err != nil {
	return err
}

userValues, err := client.GetUserValues(ctx)
if err != nil {
	return err
}

fmt.Println(len(userValues.Customers), "dwelling(s)")
```

This is the Go port of [ista-rust](https://github.com/NiekNijland/ista-rust), itself a port of [ista-php](https://github.com/nieknijland/ista-php). Behaviour follows the Rust crate, with Go idioms: `error` values with `errors.Is` instead of exceptions or a `Result` enum, a `context.Context` on every call, functional options instead of a `Config` builder, `time.Time` instead of `time::Date`.

| Rust | Go |
|---|---|
| `Ista`, `IstaClient` | `ista.Client`, `ista.Ista` (interface) |
| `Config::with_*` | `ista.With...` options |
| `Error` enum | `*ista.Error` with a `Kind` and sentinels for `errors.Is` |
| `support::HttpTransport`, `Clock`, `Cache` | `ista.Transport`, `ista.Clock`, `ista.Cache` |
| `testing::FakeIsta` | `istatest.FakeClient` |

The login chain is unverified against the live site, see [Login flow](login-flow.md).
