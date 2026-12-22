package dockerproxy

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAllowlistAndRequestIsolation(t *testing.T) {
	calls := 0
	proxy := handler(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != "http://docker/containers/json?all=0" || r.Body != nil ||
			r.Header.Get("Authorization") != "" || r.Header.Get("X-Test") != "" {
			t.Errorf("caller data forwarded: %+v", r)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("[]")), Header: make(http.Header)}, nil
	})})
	request := httptest.NewRequest("GET", "/containers/json", strings.NewReader("ignored"))
	request.Header.Set("Authorization", "Bearer caller-data")
	request.Header.Set("X-Test", "not-forwarded")
	response := httptest.NewRecorder()
	proxy.ServeHTTP(response, request)
	if response.Code != 200 || response.Body.String() != "[]" || calls != 1 {
		t.Fatalf("valid list call failed: %+v calls=%d", response, calls)
	}
	for _, path := range []string{
		"/version", "/containers/json?all=1", "/containers/json?", "/containers/json/../create",
		"/v1.47/containers/json", "/containers/id/archive?path=/", "/containers/%6ason",
	} {
		response = httptest.NewRecorder()
		proxy.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 403 {
			t.Errorf("%s: status=%d", path, response.Code)
		}
	}
	for _, method := range []string{"POST", "PUT", "DELETE", "HEAD"} {
		response = httptest.NewRecorder()
		proxy.ServeHTTP(response, httptest.NewRequest(method, "/containers/json", nil))
		if response.Code != 405 {
			t.Errorf("%s: status=%d", method, response.Code)
		}
	}
	if calls != 1 {
		t.Fatalf("blocked requests reached Docker: %d", calls)
	}
}

func TestDockerFailureIsNotSuccessfulEmptyList(t *testing.T) {
	for _, status := range []int{500, 301} {
		proxy := handler(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("error")), Header: make(http.Header)}, nil
		})})
		w := httptest.NewRecorder()
		proxy.ServeHTTP(w, httptest.NewRequest("GET", "/containers/json", nil))
		if w.Code != 502 {
			t.Fatal(w.Code)
		}
	}
	proxy := handler(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("socket unavailable")
	})})
	w := httptest.NewRecorder()
	proxy.ServeHTTP(w, httptest.NewRequest("GET", "/containers/json", nil))
	if w.Code != 502 {
		t.Fatal(w.Code)
	}
}
