---
title: Installation and setup
weight: 2
---

Add the module:

```bash
go get github.com/NiekNijland/ista-go
```

The module needs Go 1.24 or newer and has no third-party dependencies. HTTP is done with `net/http` (no cookie jar, no automatic redirects: the client handles both itself), HTML is read with the small tolerant parser of the `parser` package (standard library only), dates are `time.Time`.

## Packages

| Package | Description |
|---|---|
| `github.com/NiekNijland/ista-go` | The client, options, errors, stats, `Transport`, `Clock`, `Cache` and `MemoryCache` |
| `.../data` | Typed values returned by the portal, with `FromValue` and `ToValue` |
| `.../parser` | Pure functions that read the HTML pages of the portal (fuzzed) |
| `.../istatest` | `FakeClient`, `FakeTransport`, `FakeClock` and factories |

## Building a client

```go
client, err := ista.New("your@email.com", "your-password",
	ista.WithMaxRetries(2),
	ista.WithRequestDelay(250*time.Millisecond),
)
```

`ista.New` validates the options and returns an error matching `ista.ErrInvalidConfig` when one is invalid. Besides the resilience options (see [Resilience](resilience.md)) it accepts `ista.WithCache(cache)`, `ista.WithClock(clock)`, `ista.WithTransport(transport)` and `ista.WithRand(source)`. `ista.WithConfig(config)` replaces the whole `ista.Config`; start from `ista.DefaultConfig()`.

The client is safe for concurrent use, but the session handling does not coordinate concurrent re-logins, so make calls one at a time when the session may expire.

## Release status

The module is not published or tagged yet. Depend on it through a pseudo-version or a replace directive until `v0.1.0` is tagged.
