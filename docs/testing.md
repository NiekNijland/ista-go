---
title: Testing
weight: 6
---

The `istatest` package ships test doubles and factories for downstream consumers and for this module's own tests.

## FakeClient

`istatest.FakeClient` implements `ista.Ista` and lets you seed results, force errors and assert method calls. Write your application code against `ista.Ista` to swap it in:

```go
fake := istatest.NewFakeClient().SeedUserValuesResult(istatest.UserValuesResult())

var client ista.Ista = fake

result, err := client.GetUserValues(ctx)

fake.AssertCalled(t, "GetUserValues")
fake.AssertCalledTimes(t, "GetUserValues", 1)
```

Seeded results are consumed in FIFO order; an exhausted queue returns an error matching `ista.ErrClient` ("No ... seeded in FakeIsta"). `ShouldFail(err)` makes every call fail, `SeedStats(stats)` sets what `Stats()` returns, and `RecordedCalls()` returns every call with its arguments (strings, `time.Time` and `int64` values). `ResetSession` increments `SessionResets`.

## FakeTransport and FakeClock

`FakeTransport` replays queued `*ista.Response`s (or errors, or a function that builds the reply from the request) and records every `*ista.Request`, so you can test the real `ista.Client` without the network:

```go
transport := istatest.NewFakeTransport().PushResponse(ista.NewResponse(200, "{}"))

client, err := ista.New("user", "password",
	ista.WithTransport(transport),
	ista.WithClock(istatest.NewFakeClock()),
)
```

`FakeClock` records the requested sleeps (`Sleeps()`) instead of sleeping and advances its time, so retry and polling tests never wait.

## Factories

Every data type has a factory function that returns sensible fictional defaults; adjust the fields of the returned struct:

```go
meter := istatest.Meter()
meter.Value = 200
```

| Factory | Creates |
|---|---|
| `UserValuesResult`, `Customer`, `ConsumptionPeriod` | `data.UserValuesResult`, `data.Customer`, `data.ConsumptionPeriod` |
| `ServiceComparison`, `Meter` | `data.ServiceComparison`, `data.Meter` |
| `BillingService`, `BillingPeriod` | `data.BillingService`, `data.BillingPeriod` |
| `ConsumptionAverageResult`, `ConsumptionValuesResult` | The averages and values results |
| `MonthlyConsumptionResult`, `MonthlyConsumption`, `MonthlyServiceConsumption`, `MonthlyDeviceConsumption` | The monthly types |
| `Profile`, `Settings` | `data.Profile`, `data.Settings` |

## This module's own tests

```bash
scripts/check.sh           # everything below
go test -race -shuffle=on ./...
go test -fuzz FuzzParse ./parser
```

The default test run is fully offline (the transport tests talk to a local `httptest` server). The live tests in `live_test.go` are behind the `live` build tag, see [Login flow](login-flow.md). Fixtures live in `testdata/` and are anonymised.
