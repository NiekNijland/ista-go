package ista

import "time"

// Stats are the request statistics of a client.
type Stats struct {
	// Requests is the total number of HTTP requests attempted, including retries and redirects.
	Requests int
	// Successes is the number of operations that ended in a successful response.
	Successes int
	// Failures counts transport style failures: network errors, HTTP 5xx and the window limit.
	Failures int
	// ContentFailures counts HTTP 4xx and other non-success, non-5xx answers.
	ContentFailures int
	// Retries is the number of retried attempts, including the single re-login after an
	// expired session.
	Retries int
	// SessionResets is the number of session cookie resets.
	SessionResets int
	// LastRequestAt is the time of the last request attempt, zero when there was none.
	LastRequestAt time.Time
	// TotalSleep is the total time slept for delays, retries and polling.
	TotalSleep time.Duration
}
