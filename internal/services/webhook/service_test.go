package webhook

import (
	"context"
	"testing"
)

func TestVerifyCallback(t *testing.T) {
	ctx := context.Background()

	s := &service{verifyToken: "secret"}
	if got, err := s.VerifyCallback(ctx, "subscribe", "chal", "secret"); err != nil || got != "chal" {
		t.Fatalf("valid token rejected: %q %v", got, err)
	}
	if _, err := s.VerifyCallback(ctx, "subscribe", "chal", "wrong"); err == nil {
		t.Fatal("wrong token accepted")
	}
	if _, err := s.VerifyCallback(ctx, "subscribe", "", "secret"); err == nil {
		t.Fatal("empty challenge accepted")
	}

	// An unconfigured token must not match an empty one from the request.
	empty := &service{verifyToken: ""}
	if _, err := empty.VerifyCallback(ctx, "subscribe", "chal", ""); err == nil {
		t.Fatal("empty verify token accepted when none is configured")
	}
}
