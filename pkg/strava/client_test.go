package strava

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// failingTransport simulates a network-level failure (timeout, DNS, reset),
// which http.Client reports as a *url.Error carrying the full request URL.
type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection reset by peer")
}

func TestTransportErrorsDoNotLeakSecrets(t *testing.T) {
	const secret, code, verify = "SECRET_abc123", "CODE_xyz789", "VERIFY_tok456"
	c := New("12345", secret, &http.Client{Transport: failingTransport{}})
	ctx := context.Background()

	_, err1 := c.ExchangeCodeForToken(ctx, code)
	_, err2 := c.CreateSubscription(ctx, "https://example.com/cb", verify)
	_, err3 := c.ListSubscriptions(ctx)
	err4 := c.DeleteSubscription(ctx, 1)

	for i, err := range []error{err1, err2, err3, err4} {
		if err == nil {
			t.Fatalf("call %d: expected an error", i+1)
		}
		msg := err.Error()
		for _, s := range []string{secret, code, verify, "client_secret"} {
			if strings.Contains(msg, s) {
				t.Errorf("call %d: error leaks %q: %s", i+1, s, msg)
			}
		}
		if !strings.Contains(msg, "connection reset by peer") {
			t.Errorf("call %d: underlying cause lost: %s", i+1, msg)
		}
	}
}

func TestExchangeCodeEscapesCode(t *testing.T) {
	var gotQuery string
	c := New("12345", "secret", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotQuery = r.URL.RawQuery
		return nil, errors.New("stop")
	})})

	c.ExchangeCodeForToken(context.Background(), "abc&grant_type=refresh_token")

	if strings.Count(gotQuery, "grant_type=") != 1 || !strings.Contains(gotQuery, "code=abc%26grant_type%3Drefresh_token") {
		t.Fatalf("code was not escaped: %s", gotQuery)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
