// Package ista is a client for the Ista energy consumption portal at https://mijn.ista.nl.
//
// This is the Go port of the ista-rust crate, itself a port of ista-php. It follows the current
// login flow of the portal (browser navigation headers, a Keycloak OpenID Connect login with
// PKCE and a form_post callback, a cookie session plus CSRF token), returns strongly typed
// values and handles retries, backoff, request windows, session caching and the polling of
// MonthValues.
//
// The login chain is unverified against the live site: the credential POST and the
// /signin-oidc callback could only be covered by offline tests.
//
// The default transport uses net/http. Everything that touches the outside world (Transport,
// Clock, Cache and Rand) is injectable; the istatest package ships fakes and factories.
package ista
