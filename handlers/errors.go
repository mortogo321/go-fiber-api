package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"
)

// clientError answers with status and message when err is the expected database outcome,
// such as a missing row or a duplicate key. Any other error is returned unchanged, so an
// outage reaches the client as a 500 and the log, not as "not found".
func clientError(err, expected error, status int, message string) error {
	if errors.Is(err, expected) {
		return fiber.NewError(status, message)
	}
	return err
}
