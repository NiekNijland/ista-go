package istatest

import (
	"context"
	"errors"
	"sync"

	ista "github.com/NiekNijland/ista-go"
)

// ErrNoQueuedResponse is returned by a FakeTransport whose queue is empty.
var ErrNoQueuedResponse = errors.New("no queued mock response")

// Responder builds the reply of a FakeTransport from the request.
type Responder func(req *ista.Request) (*ista.Response, error)

type queued struct {
	response  *ista.Response
	err       error
	responder Responder
}

// FakeTransport is an ista.Transport that replays queued responses (or errors, or functions that
// build the reply from the request) and records every request, so the real client can be tested
// without the network. It is safe for concurrent use.
type FakeTransport struct {
	mu       sync.Mutex
	queue    []queued
	requests []*ista.Request
}

// NewFakeTransport creates an empty transport.
func NewFakeTransport() *FakeTransport {
	return &FakeTransport{}
}

// PushResponse queues a response.
func (t *FakeTransport) PushResponse(response *ista.Response) *FakeTransport {
	t.push(queued{response: response})

	return t
}

// PushResponses queues several responses.
func (t *FakeTransport) PushResponses(responses ...*ista.Response) *FakeTransport {
	for _, response := range responses {
		t.PushResponse(response)
	}

	return t
}

// PushError queues a transport error.
func (t *FakeTransport) PushError(err error) *FakeTransport {
	t.push(queued{err: err})

	return t
}

// PushResponder queues a function that builds the reply from the request.
func (t *FakeTransport) PushResponder(responder Responder) *FakeTransport {
	t.push(queued{responder: responder})

	return t
}

func (t *FakeTransport) push(entry queued) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.queue = append(t.queue, entry)
}

// Remaining returns the number of queued replies that were not used yet.
func (t *FakeTransport) Remaining() int {
	t.mu.Lock()
	defer t.mu.Unlock()

	return len(t.queue)
}

// Requests returns the requests received so far.
func (t *FakeTransport) Requests() []*ista.Request {
	t.mu.Lock()
	defer t.mu.Unlock()

	return append([]*ista.Request(nil), t.requests...)
}

// Do replays the next queued reply and records the request.
func (t *FakeTransport) Do(_ context.Context, req *ista.Request) (*ista.Response, error) {
	t.mu.Lock()

	var next queued

	hasNext := len(t.queue) > 0
	if hasNext {
		next = t.queue[0]
		t.queue = t.queue[1:]
	}

	t.requests = append(t.requests, req)
	t.mu.Unlock()

	switch {
	case !hasNext:
		return nil, ErrNoQueuedResponse
	case next.responder != nil:
		return next.responder(req)
	case next.err != nil:
		return nil, next.err
	default:
		return next.response, nil
	}
}
