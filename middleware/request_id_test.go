package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func maintainDefaultRequestID() func() {
	original := RequestIDHeader

	return func() {
		RequestIDHeader = original
	}
}

func TestRequestID(t *testing.T) {
	tests := map[string]struct {
		requestIDHeader  string
		request          func() *http.Request
		expectedResponse string
	}{
		"Retrieves Request Id from default header": {
			"X-Request-Id",
			func() *http.Request {
				req, _ := http.NewRequest("GET", "/", nil)
				req.Header.Add("X-Request-Id", "req-123456")

				return req
			},
			"RequestID: req-123456",
		},
		"Retrieves Request Id from custom header": {
			"X-Trace-Id",
			func() *http.Request {
				req, _ := http.NewRequest("GET", "/", nil)
				req.Header.Add("X-Trace-Id", "trace:abc123")

				return req
			},
			"RequestID: trace:abc123",
		},
	}

	defer maintainDefaultRequestID()()

	for _, test := range tests {
		w := httptest.NewRecorder()

		r := chi.NewRouter()

		RequestIDHeader = test.requestIDHeader

		r.Use(RequestID)

		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			requestID := GetReqID(r.Context())
			response := fmt.Sprintf("RequestID: %s", requestID)

			w.Write([]byte(response))
		})
		r.ServeHTTP(w, test.request())

		if w.Body.String() != test.expectedResponse {
			t.Fatalf("RequestID was not the expected value")
		}
	}
}

func TestRequestIDWithOpts(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, GetReqID(r.Context()))
	})
	check := func(t *testing.T, h http.Handler, req *http.Request, want string) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if got := w.Body.String(); got != want {
			t.Errorf("GetReqID() = %q, want %q", got, want)
		}
	}

	t.Run("independent instances", func(t *testing.T) {
		firstCalls, secondCalls := 0, 0
		first := RequestIDWithOpts(RequestIDOpts{
			Header: "X-First-Id",
			Generator: func() string {
				firstCalls++
				return "first-generated"
			},
		})(handler)
		second := RequestIDWithOpts(RequestIDOpts{
			Header: "X-Second-Id",
			Generator: func() string {
				secondCalls++
				return "second-generated"
			},
		})(handler)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(RequestIDHeader, "legacy-incoming")
		req.Header.Set("X-First-Id", "first-incoming")
		req.Header.Set("X-Second-Id", "second-incoming")
		check(t, first, req, "first-incoming")
		check(t, second, req, "second-incoming")
		if firstCalls != 0 || secondCalls != 0 {
			t.Errorf("generators called on pass-through: first=%d, second=%d", firstCalls, secondCalls)
		}

		req.Header.Del("X-First-Id")
		req.Header.Set("X-Second-Id", "")
		check(t, first, req, "first-generated")
		check(t, second, req, "second-generated")
		if firstCalls != 1 || secondCalls != 1 {
			t.Errorf("generator calls for missing or empty header: first=%d, second=%d; want 1 each", firstCalls, secondCalls)
		}
	})

	t.Run("unset header", func(t *testing.T) {
		defer maintainDefaultRequestID()()
		RequestIDHeader = "X-Legacy-Id"
		mw := RequestIDWithOpts(RequestIDOpts{Generator: func() string { return "generated" }})
		RequestIDHeader = "X-New-Legacy-Id"

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Legacy-Id", "legacy-incoming")
		req.Header.Set("X-New-Legacy-Id", "new-legacy-incoming")
		check(t, mw(handler), req, "legacy-incoming")
		check(t, RequestID(handler), req, "new-legacy-incoming")
	})

	t.Run("unset generator", func(t *testing.T) {
		h := RequestIDWithOpts(RequestIDOpts{Header: "X-Custom-Id"})(handler)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(RequestIDHeader, "ignored")
		previous := NextRequestID()
		check(t, h, req, fmt.Sprintf("%s-%06d", prefix, previous+1))
	})
}
