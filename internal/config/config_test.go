package config

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	good := strings.Repeat("s", MinJWTSecretLen)

	cases := []struct {
		name    string
		cfg     Config
		wantErr []string
	}{
		{"valid", Config{JwtSecret: good, WebhookToken: "verify"}, nil},
		{"missing jwt secret", Config{WebhookToken: "verify"}, []string{"JWT_SECRET"}},
		{"short jwt secret", Config{JwtSecret: "short", WebhookToken: "verify"}, []string{"JWT_SECRET"}},
		{"missing webhook token", Config{JwtSecret: good}, []string{"WEBHOOK_TOKEN"}},
		{"both missing", Config{}, []string{"JWT_SECRET", "WEBHOOK_TOKEN"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if len(tc.wantErr) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tc.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q should mention %s", err, want)
				}
			}
		})
	}
}
