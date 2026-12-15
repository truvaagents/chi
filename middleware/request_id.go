package middleware

// Ported from Goji's middleware, source:
// https://github.com/zenazn/goji/tree/master/web/middleware

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
)

// Key to use when setting the request ID.
type ctxKeyRequestID int

// RequestIDKey is the key that holds the unique request ID in a request context.
const RequestIDKey ctxKeyRequestID = 0

// RequestIDHeader is the name of the HTTP header from which RequestID reads an
// incoming request ID. Use RequestIDWithOpts to configure a header per instance.
var RequestIDHeader = "X-Request-Id"

var prefix string
var reqid atomic.Uint64

// A quick note on the statistics here: we're trying to calculate the chance that
// two randomly generated base62 prefixes will collide. We use the formula from
// http://en.wikipedia.org/wiki/Birthday_problem
//
// P[m, n] \approx 1 - e^{-m^2/2n}
//
// We ballpark an upper bound for $m$ by imagining (for whatever reason) a server
// that restarts every second over 10 years, for $m = 86400 * 365 * 10 = 315360000$
//
// For a $k$ character base-62 identifier, we have $n(k) = 62^k$
//
// Plugging this in, we find $P[m, n(10)] \approx 5.75%$, which is good enough for
// our purposes, and is surely more than anyone would ever need in practice -- a
// process that is rebooted a handful of times a day for a hundred years has less
// than a millionth of a percent chance of generating two colliding IDs.

func init() {
	hostname, err := os.Hostname()
	if hostname == "" || err != nil {
		hostname = "localhost"
	}
	var buf [12]byte
	var b64 string
	for len(b64) < 10 {
		rand.Read(buf[:])
		b64 = base64.StdEncoding.EncodeToString(buf[:])
		b64 = strings.NewReplacer("+", "", "/", "").Replace(b64)
	}

	prefix = fmt.Sprintf("%s/%s", hostname, b64[0:10])
}

// RequestID is a middleware that injects a request ID into the context of each
// request. It reads RequestIDHeader on each request and uses any non-empty
// incoming ID as-is. Otherwise it generates an ID of the form
// "host.example.com/random-000001", where "random" identifies this Go process
// and the last number is an atomically incremented request counter.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveWithRequestID(w, r, next, RequestIDHeader, defaultRequestID)
	})
}

// RequestIDOpts configures an instance of the request ID middleware.
type RequestIDOpts struct {
	// Header is the incoming request header to read. If empty, the value of
	// RequestIDHeader at the time of the RequestIDWithOpts call is used.
	Header string

	// Generator is called when the selected header is missing or empty. If
	// nil, the same generator as RequestID is used. A custom generator must
	// be safe for concurrent calls.
	Generator func() string
}

// RequestIDWithOpts returns middleware that stores a request ID in the context,
// where it can be read with GetReqID. A non-empty ID in the selected header is
// used as-is without calling the generator. Otherwise the generator's result is
// used, even if another header contains an ID.
func RequestIDWithOpts(opts RequestIDOpts) func(http.Handler) http.Handler {
	if opts.Header == "" {
		opts.Header = RequestIDHeader
	}
	if opts.Generator == nil {
		opts.Generator = defaultRequestID
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			serveWithRequestID(w, r, next, opts.Header, opts.Generator)
		})
	}
}

func serveWithRequestID(w http.ResponseWriter, r *http.Request, next http.Handler, header string, generator func() string) {
	requestID := r.Header.Get(header)
	if requestID == "" {
		requestID = generator()
	}
	ctx := context.WithValue(r.Context(), RequestIDKey, requestID)
	next.ServeHTTP(w, r.WithContext(ctx))
}

func defaultRequestID() string {
	return fmt.Sprintf("%s-%06d", prefix, NextRequestID())
}

// GetReqID returns a request ID from the given context if one is present.
// Returns the empty string if a request ID cannot be found.
func GetReqID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if reqID, ok := ctx.Value(RequestIDKey).(string); ok {
		return reqID
	}
	return ""
}

// NextRequestID generates the next request ID in the sequence.
func NextRequestID() uint64 {
	return reqid.Add(1)
}
