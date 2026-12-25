package config

import (
	"errors"
	"strings"
	"testing"
)

func TestLoad_JWTSecret(t *testing.T) {
	tests := []struct {
		name, env, secret string
		want              error
	}{
		{"development allows the default", "development", "changeme", nil},
		{"production rejects the default", "production", "changeme", ErrWeakSecret},
		{"production rejects an empty secret", "production", "", ErrWeakSecret},
		{"production accepts a long secret", "production", strings.Repeat("s", minSecretLength), nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_ENV", tt.env)
			t.Setenv("JWT_SECRET", tt.secret)

			if _, err := Load(); !errors.Is(err, tt.want) {
				t.Errorf("Load() error = %v, want %v", err, tt.want)
			}
		})
	}
}
