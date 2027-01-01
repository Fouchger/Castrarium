package musicbrainz

import (
	"context"
	"errors"
	"fmt"
	"net"
)

// Kind says why a request to MusicBrainz failed, so the page can tell "busy, try again" from "blocked".
type Kind string

const (
	KindBusy        Kind = "busy"        // 503: the service is overloaded or throttling this address
	KindRateLimited Kind = "rateLimited" // 429: too many requests
	KindBlocked     Kind = "blocked"     // 403: the service refuses this address or client
	KindTimeout     Kind = "timeout"     // no answer in time
	KindNetwork     Kind = "network"     // could not connect at all
	KindOther       Kind = "other"       // any other status
)

// Error is a failed request with its reason. Status is the HTTP status, or 0 when there was none.
type Error struct {
	Kind   Kind
	Status int
	Err    error
}

func (e *Error) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("musicbrainz: status %d (%s)", e.Status, e.Kind)
	}
	return fmt.Sprintf("musicbrainz: %s: %v", e.Kind, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// KindOf returns the reason of err, or "" when err is not a request failure (for example ErrNotFound).
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return ""
}

// StatusOf returns the HTTP status of err, or 0.
func StatusOf(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

func statusError(code int) *Error {
	k := KindOther
	switch code {
	case 503:
		k = KindBusy
	case 429:
		k = KindRateLimited
	case 403:
		k = KindBlocked
	}
	return &Error{Kind: k, Status: code}
}

func transportError(err error) *Error {
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return &Error{Kind: KindTimeout, Err: err}
	}
	return &Error{Kind: KindNetwork, Err: err}
}
