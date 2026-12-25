package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"

	"github.com/mortogo321/go-fiber-api/utils"
)

const testJWTSecret = "test-secret-key"

func signedToken(t *testing.T, secret string, expiry time.Duration) string {
	t.Helper()
	token, err := utils.GenerateToken(42, "admin", secret, expiry)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return token
}

// getProtected sends header to a route behind JWTMiddleware that answers with the token claims.
func getProtected(t *testing.T, header string) (status int, claims utils.JWTClaims) {
	t.Helper()
	app := fiber.New()
	app.Get("/protected", JWTMiddleware(testJWTSecret), func(c fiber.Ctx) error {
		claims, err := Claims(c)
		if err != nil {
			return err
		}
		return c.JSON(claims)
	})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/protected", http.NoBody)
	if header != "" {
		req.Header.Set(fiber.HeaderAuthorization, header)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == fiber.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&claims); err != nil {
			t.Fatalf("decode claims: %v", err)
		}
	}
	return resp.StatusCode, claims
}

func TestJWTMiddleware_Rejects(t *testing.T) {
	otherAlgorithm, err := jwt.NewWithClaims(jwt.SigningMethodHS512, utils.JWTClaims{
		UserID:           42,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
	}).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("build HS512 token: %v", err)
	}
	endless, err := jwt.NewWithClaims(jwt.SigningMethodHS256, utils.JWTClaims{UserID: 42}).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("build token without expiry: %v", err)
	}

	tests := []struct{ name, header string }{
		{"missing header", ""},
		{"scheme without a token", "Bearer"},
		{"other scheme", "Basic " + signedToken(t, testJWTSecret, time.Hour)},
		{"garbage token", "Bearer not.a.token"},
		{"expired token", "Bearer " + signedToken(t, testJWTSecret, -time.Hour)},
		{"other secret", "Bearer " + signedToken(t, "another-secret", time.Hour)},
		{"other algorithm", "Bearer " + otherAlgorithm},
		{"token that never expires", "Bearer " + endless},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if status, _ := getProtected(t, tt.header); status != fiber.StatusUnauthorized {
				t.Errorf("status = %d, want %d", status, fiber.StatusUnauthorized)
			}
		})
	}
}

func TestJWTMiddleware_PassesClaimsOn(t *testing.T) {
	for _, scheme := range []string{"Bearer", "bearer"} {
		status, claims := getProtected(t, scheme+" "+signedToken(t, testJWTSecret, time.Hour))
		if status != fiber.StatusOK || claims.UserID != 42 || claims.Role != "admin" {
			t.Errorf("%s: got %d with claims %d %q, want 200 with 42 admin", scheme, status, claims.UserID, claims.Role)
		}
	}
}

func TestClaims_WithoutMiddleware(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c fiber.Ctx) error {
		_, err := Claims(c)
		return err
	})

	resp, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Errorf("status = %d, want %d", resp.StatusCode, fiber.StatusUnauthorized)
	}
}
