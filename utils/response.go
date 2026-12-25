package utils

import (
	"errors"
	"log"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"
)

// SuccessResponse sends a standardized success JSON response.
func SuccessResponse(c fiber.Ctx, status int, message string, data any) error {
	return c.Status(status).JSON(fiber.Map{
		"success": true,
		"message": message,
		"data":    data,
	})
}

// PaginateResponse sends a standardized paginated JSON response.
func PaginateResponse(c fiber.Ctx, status int, message string, data any, page, limit int, total int64) error {
	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	return c.Status(status).JSON(fiber.Map{
		"success": true,
		"message": message,
		"data":    data,
		"meta": fiber.Map{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": totalPages,
		},
	})
}

// ErrorHandler renders every error a handler returns in the API's JSON envelope.
// Anything that is not a deliberate client error is logged and answered with a plain 500,
// so database and driver messages never reach the caller.
func ErrorHandler(c fiber.Ctx, err error) error {
	var invalid validator.ValidationErrors
	if errors.As(err, &invalid) {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
			"success": false,
			"errors":  describeValidation(invalid),
		})
	}

	status, message := fiber.StatusInternalServerError, "internal server error"
	var known *fiber.Error
	if errors.As(err, &known) {
		status, message = known.Code, known.Message
	} else {
		log.Printf("unhandled error on %s %s: %v", c.Method(), c.Path(), err)
	}

	return c.Status(status).JSON(fiber.Map{
		"success": false,
		"error":   message,
	})
}
