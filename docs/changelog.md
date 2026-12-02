---
title: Changelog
weight: 99
---

# Changelog

All notable changes to `ista-go` will be documented in this file.

## Unreleased

### Added

- Go port of `ista-rust`: login chain (`/home/login`, Keycloak form, `/signin-oidc`), `GetUserValues`, `GetConsumptionValues`, `GetMonthlyConsumption` with polling on HTTP 425, `GetConsumptionAverages`, `GetProfile`, `GetSettings`, `RefreshSession`, `Stats`, `ResetStats` and `ResetSession`.
- Resilience engine: retries with jittered backoff, `Retry-After`, redirects, per-host cookies, request delay, request window and proxy, with injectable `Transport`, `Clock`, `Cache` and `Rand`.
- Session caching under `ista:session` and exactly one re-login on an expired session.
- `istatest` package: `FakeClient`, `FakeTransport`, `FakeClock` and factories.
- Live tests behind the `live` build tag that read `ISTA_USERNAME` and `ISTA_PASSWORD` from the environment.

### Known limitations

- The login chain is unverified against the live site (credential POST and `/signin-oidc` callback).
