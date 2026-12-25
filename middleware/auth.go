package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/mortogo321/go-fiber-api/utils"
)

// claimsKey keeps the token claims apart from anything else stored in the request.
type claimsKey struct{}

// JWTMiddleware validates the Bearer token from the Authorization header
// and stores its claims for Claims to read.
func JWTMiddleware(secret string) fiber.Handler {
	return func(c fiber.Ctx) error {
		header := c.Get(fiber.HeaderAuthorization)
		if header == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "missing authorization header")
		}

		scheme, token, found := strings.Cut(header, " ")
		if !found || !strings.EqualFold(scheme, "Bearer") {
			return fiber.NewError(fiber.StatusUnauthorized, "invalid authorization format, expected: Bearer <token>")
		}

		claims, err := utils.ValidateToken(token, secret)
		if err != nil {
			return fiber.NewError(fiber.StatusUnauthorized, err.Error())
		}

		c.Locals(claimsKey{}, claims)
		return c.Next()
	}
}

// Claims returns the caller's token claims, or a 401 when the route is not behind JWTMiddleware.
func Claims(c fiber.Ctx) (*utils.JWTClaims, error) {
	claims := fiber.Locals[*utils.JWTClaims](c, claimsKey{})
	if claims == nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	return claims, nil
}
