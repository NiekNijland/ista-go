---
title: Resilience
weight: 5
---

Every request goes through one engine that applies the same resilience options as the other MotorMonitor client packages. Set them with options on `ista.New` (the PHP package uses camelCase names for the same options).

```go
client, err := ista.New("your@email.com", "your-password",
	ista.WithRequestTimeout(10*time.Second),
	ista.WithMaxRetries(2),
	ista.WithRetryDelay(200*time.Millisecond),
	ista.WithRequestDelay(500*time.Millisecond),
	ista.WithRequestDelayJitter(250*time.Millisecond),
	ista.WithMaxRequestsPerWindow(100),
	ista.WithMonthlyMaxAttempts(20),
	ista.WithProxyURL("socks5://127.0.0.1:9050"),
)
```

| Option | Default | Meaning |
|---|---|---|
| `WithRequestTimeout` | `10s` | Timeout of a single HTTP request, must be greater than 0 |
| `WithMaxRetries` | `0` | Extra attempts after a transport error, 403, 429 or 5xx (`0` means one attempt) |
| `WithRetryDelay` | `200ms` | Base for exponential backoff (`base * 2^(attempt-1)`, +-25% jitter); `0` disables it (a `Retry-After` header is still honoured) |
| `WithDefaultHeaders` | empty | Headers merged over the browser headers (names compared case insensitively) |
| `WithRequestDelay` | `0` | Delay between operations (skipped before the first) |
| `WithRequestDelayJitter` | `0` | Random `0..jitter` added to that delay |
| `WithMaxRequestsPerWindow` | `0` | Max HTTP attempts until `ResetStats()`; `0` is unlimited. Exceeding it returns an error matching `ErrRequestLimit` |
| `WithProxyURL` | none | Proxy URL with scheme and host (`http`, `https`, `socks5`); without it the proxy environment variables (`HTTPS_PROXY` and friends) apply |
| `WithMonthlyMaxAttempts` | `10` | Polls of `GetMonthlyConsumption` while the server answers 425 |
| `WithCacheTTL` | `1h` | Time to live of cached entries and of the cached session |

The clock (`ista.Clock`, `ista.SystemClock` by default), the transport (`ista.Transport`, `ista.HTTPTransport` by default) and the random source (`ista.Rand`) are injectable. Invalid values make `New` return an error matching `ErrInvalidConfig`.

- 429 and 5xx are retried, 403 is retried after clearing the session cookies, transport errors are retried.
- On 429 and 503 a `Retry-After` header (seconds or HTTP date) is honoured when it is larger than the backoff, capped at 60 seconds.
- Redirects (301, 302, 303, 307, 308) are followed up to 5 times by the engine itself; 301/302/303 turn a POST into a body-less GET, 307/308 replay the request.
- Cookies are kept per host (`mijn.ista.nl` and `login.ista.com` never see each other's) and honour `Path`, `Max-Age` and `Expires`.
- The credential POST is never retried.
- A cancelled context aborts requests, retries and sleeps immediately; the context error is returned wrapped.

## Stats

```go
stats := client.Stats()
// Requests, Successes, Failures (transport errors and 5xx), ContentFailures (other non-success),
// Retries, SessionResets, LastRequestAt (zero when there was none), TotalSleep
client.ResetStats()            // zeroes the stats and reopens the request window
client.ResetSession(ctx)       // clears cookies and the cached session
```
