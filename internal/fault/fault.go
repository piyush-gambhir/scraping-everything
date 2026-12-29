// Package fault holds the error codes that every layer reports and every caller sees.
package fault

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// Code says why a page could not be read.
type Code string

const (
	InvalidURL         Code = "invalid_url"
	AddressNotAllowed  Code = "address_not_allowed"
	RobotsDisallowed   Code = "robots_disallowed"
	RobotsUnavailable  Code = "robots_unavailable"
	DNSFailed          Code = "dns_failed"
	ConnectFailed      Code = "connect_failed"
	TLSFailed          Code = "tls_failed"
	Timeout            Code = "timeout"
	TooLarge           Code = "too_large"
	TooManyRedirects   Code = "too_many_redirects"
	HTTPError          Code = "http_error"
	Blocked            Code = "blocked"
	Captcha            Code = "captcha"
	LoginRequired      Code = "login_required"
	RateLimited        Code = "rate_limited"
	EmptyPage          Code = "empty_page"
	NotFoundPage       Code = "not_found_page"
	Incomplete         Code = "incomplete"
	UnsupportedContent Code = "unsupported_content"
	BrowserUnavailable Code = "browser_unavailable"
	BrowserFailed      Code = "browser_failed"
	ProxyUnavailable   Code = "proxy_unavailable"
	ProxyFailed        Code = "proxy_failed"
	Cancelled          Code = "cancelled"
	Internal           Code = "internal"

	// ModelUnavailable and ModelFailed only come from extract.
	ModelUnavailable Code = "model_unavailable"
	ModelFailed      Code = "model_failed"
)

// Codes lists every code, for the API description.
var Codes = []Code{
	InvalidURL, AddressNotAllowed, RobotsDisallowed, RobotsUnavailable, DNSFailed, ConnectFailed,
	TLSFailed, Timeout, TooLarge, TooManyRedirects, HTTPError, Blocked, Captcha, LoginRequired,
	RateLimited, EmptyPage, NotFoundPage, Incomplete, UnsupportedContent, BrowserUnavailable, BrowserFailed, ProxyUnavailable,
	ProxyFailed, Cancelled, Internal, ModelUnavailable, ModelFailed,
}

// Error is a failed read. Message is safe to show: it never holds a secret.
type Error struct {
	Code      Code   `json:"code" jsonschema:"Why the page could not be read"`
	Message   string `json:"message" jsonschema:"The same in words"`
	Retryable bool   `json:"retryable" jsonschema:"True when the same request may work later"`
	// RetryAfterMS is how long the site asked us to wait.
	RetryAfterMS int64 `json:"retry_after_ms,omitempty" jsonschema:"How long to wait before the next try, when the site has said so"`
	// Missing is what an Incomplete page lacks, in the words of the request.
	Missing []string `json:"missing,omitempty" jsonschema:"What an incomplete page lacks, in the words of the request"`
	cause   error
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

func (e *Error) Unwrap() error { return e.cause }

// New makes an error. Whether it is worth retrying follows from the code.
func New(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Retryable: retryable(code)}
}

// Wrap is New with a cause, which is kept for errors.Is and never shown.
func Wrap(cause error, code Code, format string, args ...any) *Error {
	e := New(code, format, args...)
	e.cause = cause
	return e
}

func retryable(code Code) bool {
	switch code {
	case RobotsUnavailable, DNSFailed, ConnectFailed, Timeout, RateLimited, BrowserFailed, ProxyFailed, Internal, ModelFailed:
		return true
	}
	return false
}

// From returns a copy of the Error inside err. Anything else becomes a timeout, a cancellation or fallback.
func From(err error, fallback Code) *Error {
	if e, ok := errors.AsType[*Error](err); ok {
		owned := *e
		owned.Missing = slices.Clone(e.Missing)
		return &owned
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return Wrap(err, Timeout, "the page took too long")
	case errors.Is(err, context.Canceled):
		return Wrap(err, Cancelled, "the read was cancelled")
	}
	return Wrap(err, fallback, "%s", describe(fallback))
}

func describe(code Code) string {
	switch code {
	case ConnectFailed:
		return "the connection failed"
	case BrowserFailed:
		return "the browser failed"
	case ProxyFailed:
		return "the proxy failed"
	}
	return "something went wrong inside the engine"
}
