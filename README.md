# Ista Go

[![CI](https://github.com/NiekNijland/ista-go/actions/workflows/ci.yml/badge.svg)](https://github.com/NiekNijland/ista-go/actions/workflows/ci.yml)

Go client for the Ista energy consumption portal at `mijn.ista.nl`. This is the Go port of [ista-rust](https://github.com/NiekNijland/ista-rust), itself a port of [ista-php](https://github.com/nieknijland/ista-php).

> **Status: the login chain is unverified against the live site.** The portal changed its login in late 2026 (browser navigation headers, a Keycloak OpenID Connect flow with PKCE and a `form_post` callback, a cookie session plus CSRF token). This module follows that flow, but the credential POST and the `/signin-oidc` callback could not be tested against the real site: they are covered by offline tests whose fixtures are shaped like the live pages (the Keycloak page is an anonymised copy). The API calls after the login follow what was observed on a signed-in session. Expect to adjust the login step if the live flow differs, and please report what you see.
>
> To check it yourself with your own account, run the live tests. They are behind the `live` build tag, and the credentials are read from your environment only and are never stored or logged:
>
> ```bash
> ISTA_USERNAME='you@example.com' ISTA_PASSWORD='your-password' \
>   go test -tags live -run Live -count=1 -p 1 ./...
> ```

## Installation

```bash
go get github.com/NiekNijland/ista-go
```

The module needs Go 1.24 or newer. It has no dependencies outside the standard library; the HTML pages are read with a small tolerant parser in the `parser` package.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"

	ista "github.com/NiekNijland/ista-go"
)

func main() {
	client, err := ista.New("your@email.com", "your-password")
	if err != nil {
		log.Fatal(err)
	}

	userValues, err := client.GetUserValues(context.Background())
	if err != nil {
		log.Fatal(err)
	}

	for _, customer := range userValues.Customers {
		for _, service := range customer.Consumption.Services {
			fmt.Println("Current usage:", service.TotalNow)
			fmt.Println("Previous year:", service.TotalPrevious)

			for _, meter := range service.CurrentMeters {
				fmt.Printf("  %s: %d\n", meter.Position, meter.Value)
			}
		}
	}
}
```

Depend on the `ista.Ista` interface in your own code to swap in `istatest.FakeClient` in tests.

## Documentation

- **[Introduction](docs/introduction.md)**: What the module does and how it maps to the Rust and PHP packages
- **[Installation and setup](docs/installation-and-setup.md)**: Dependencies, options, building a client
- **[Usage](docs/usage.md)**: Methods, monthly data and HTTP 425, caching, data types, errors
- **[Login flow](docs/login-flow.md)**: The login chain, session handling and what is unverified
- **[Resilience](docs/resilience.md)**: Options, retries, `Retry-After`, redirects, cookies, stats
- **[Testing](docs/testing.md)**: `FakeClient`, `FakeTransport`, `FakeClock`, factories, live tests
- **[Changelog](docs/changelog.md)**

## Development

```bash
scripts/check.sh           # mod tidy, fmt, vet, golangci-lint, tests (race), govulncheck, typos
FULL=1 scripts/check.sh    # plus the coverage gate (85%)
```

See [CONTRIBUTING](CONTRIBUTING.md) and [SECURITY](SECURITY.md).

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
