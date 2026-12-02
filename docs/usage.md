---
title: Usage
weight: 3
---

Every method takes a `context.Context` first and returns an `error`. They are on `*ista.Client` and on the `ista.Ista` interface.

| Method | Description |
|--------|-------------|
| `GetUserValues(ctx)` | Customers (dwellings), billing services, billing periods, current and comparison period with all meters, temperatures, `UserKey` |
| `GetConsumptionValues(ctx, cuid, year, start, end)` | Consumption for one billing period (use the values of `Customer.Consumption.BillingPeriods`) |
| `GetMonthlyConsumption(ctx, cuid)` | Month-by-month history with per-room device readings and the building average. Polls while the server answers HTTP 425 |
| `GetConsumptionAverages(ctx, cuid, start, end, language)` | Normalised building average ("gebouw gemiddelde") per billing service |
| `GetProfile(ctx)` | Read-only account profile (name, username, e-mail, phone, MFA flag). The password is never returned |
| `GetSettings(ctx)` | Read-only server-side settings: current culture and the available cultures |
| `RefreshSession(ctx)` | Extends the session like the portal does every ten minutes; the client also does it on its own |
| `Stats()`, `ResetStats()`, `ResetSession(ctx)` | Request statistics, reopening the request window, clearing cookies and the cached session |

Not exposed on purpose: everything that writes (`/api/profile/set`, `/Settings/SetCulture`, account deletion). The pages `/Home`, `/Home/Graph`, `/Home/Monthly` and `/Home/Data` are static shells that render the data of the endpoints above in the browser.

```go
client, err := ista.New("your@email.com", "your-password")
if err != nil {
	return err
}

userValues, err := client.GetUserValues(ctx)
if err != nil {
	return err
}

customer := userValues.Customers[0]
period := customer.Consumption.BillingPeriods[1]

values, err := client.GetConsumptionValues(ctx, customer.Cuid, period.Year, period.Start, period.End)
averages, err := client.GetConsumptionAverages(ctx, customer.Cuid,
	customer.Consumption.Start, customer.Consumption.End, "nl")
months, err := client.GetMonthlyConsumption(ctx, customer.Cuid)
```

## Monthly data and HTTP 425

The server prepares month values on demand and answers `425 Too Early` until they are ready, which can take minutes (the portal polls for up to 30 minutes). `GetMonthlyConsumption` polls like the portal does: 2 s doubling to 15 s, `Retry-After` wins, at most `MonthlyMaxAttempts` times (default 10, `ista.WithMonthlyMaxAttempts`). A partial answer (`HasMonths < ShowMonths`) is returned when the attempts run out and is not cached; if nothing arrived at all an error matching `ista.ErrNotReady` is returned. Raise the attempts if you are willing to wait longer. `MonthlyConsumptionResult.IsComplete()` tells the two apart. The sleeps go through the `Clock` and stop as soon as the context is cancelled.

## Caching

Pass any `ista.Cache` (a minimal key/value interface for JSON-shaped values, `ista.MemoryCache` is included) to cache API responses and the session:

```go
client, err := ista.New("your@email.com", "your-password",
	ista.WithCache(ista.NewMemoryCache()),
	ista.WithCacheTTL(24*time.Hour),
)
```

| Key pattern | Data |
|-------------|------|
| `ista:session` | Session cookies and CSRF token (treat the cache like a credential store) |
| `ista:user-values` | `GetUserValues` response |
| `ista:consumption-averages:{cuid}:{start}:{end}` | `GetConsumptionAverages` response |
| `ista:monthly-consumption:{cuid}` | `GetMonthlyConsumption` response (complete results only) |
| `ista:consumption-values:{cuid}:{year}:{start}:{end}` | `GetConsumptionValues` response |

Cache failures must be swallowed by the `Cache` implementation: the client re-fetches from the API. Profile and settings are never cached.

## Data types

All responses are plain structs with exported fields in the `data` package. Every type has a `FromValue` constructor (for decoded JSON) and a `ToValue()` method, and implements `json.Marshaler` and `json.Unmarshaler` through that representation. Hydration casts like PHP does: missing or oddly typed fields become defaults. `UserValuesResultFromValue`, `CustomerFromValue` and `ConsumptionPeriodFromValue` return an error because the period dates (`dd-mm-yyyy`) must parse.

| Type | Description |
|-------|-------------|
| `UserValuesResult` | Top-level response with customers |
| `Customer` | A customer with address and consumption data |
| `ConsumptionPeriod` | A billing period with services, meters, and temperatures |
| `ServiceComparison` | Current vs. previous year totals for a service type |
| `Meter` | A single meter reading with all technical fields |
| `BillingService` | Service type definition (for example heating, hot water) |
| `BillingPeriod` | A billing year with start/end dates |
| `ConsumptionAverageResult` | Building average consumption |
| `ConsumptionValuesResult` | Consumption data for a specific billing period |
| `MonthlyConsumptionResult` | Monthly consumption history |
| `MonthlyConsumption`, `MonthlyServiceConsumption`, `MonthlyDeviceConsumption` | A month, its per-service totals and per-device readings |
| `Profile`, `Settings`, `Culture` | The read-only account pages |

## Errors

Errors are `*ista.Error` values with a `Kind`, a `Message` and, where it applies, the HTTP `Status`, the `Step` (label of the failing request), `RetryAfter` and a `Cause`. Test them with `errors.Is` and the sentinels, or `errors.As` for the fields:

| Sentinel | Kind | When |
|---|---|---|
| `ErrAuthentication` | `KindAuthentication` | The login flow failed; `AuthStep` and `Status` say where, `Cause` holds the HTTP error |
| `ErrHTTP` | `KindHTTP` | Non-success HTTP status; `Status` and `Step`. It also matches `ErrNotFound`, `ErrGone`, `ErrRateLimit` and `ErrNotReady` |
| `ErrNotFound` | `KindNotFound` | HTTP 404 (also matches for 410) |
| `ErrGone` | `KindGone` | HTTP 410 |
| `ErrRateLimit` | `KindRateLimit` | HTTP 429, with `RetryAfter` |
| `ErrNotReady` | `KindNotReady` | HTTP 425, with `RetryAfter` |
| `ErrTransport` | `KindTransport` | No HTTP response (DNS, connect, TLS, timeout); the `Cause` keeps `context.DeadlineExceeded` and friends |
| `ErrRequestLimit` | `KindRequestLimit` | `MaxRequestsPerWindow` exceeded |
| `ErrInvalidConfig` | `KindInvalidConfig` | Invalid option |
| `ErrClient` | `KindClient` | Anything else: undecodable response, changed HTML structure, unparsable date. It also matches `ErrNotFound` and `ErrGone` |

Messages state the step and the HTTP status and never contain credentials, cookies, CSRF tokens, response bodies or URL query strings. A cancelled or timed out context is returned wrapped, so `errors.Is(err, context.Canceled)` works. Helpers: `IsNotFound`, `IsGone`, `IsNotReady`, `IsRateLimit`, `IsAuthentication`.

```go
_, err := client.GetUserValues(ctx)

var failure *ista.Error

switch {
case err == nil:
case errors.As(err, &failure) && failure.Kind == ista.KindAuthentication:
	log.Printf("login failed at %s (HTTP %d)", failure.AuthStep, failure.Status)
default:
	log.Print(err)
}
```
