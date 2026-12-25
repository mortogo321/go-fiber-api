package utils

import (
	"errors"
	"strconv"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"
)

// ValidationError represents a single field validation error.
type ValidationError struct {
	Field   string `json:"field"`
	Tag     string `json:"tag"`
	Message string `json:"message"`
}

// StructValidator plugs go-playground/validator into Fiber, so binding a request also validates it.
type StructValidator struct {
	validate *validator.Validate
}

// NewStructValidator returns a validator that knows the API's custom tags.
func NewStructValidator() (*StructValidator, error) {
	validate := validator.New(validator.WithRequiredStructEnabled())
	if err := validate.RegisterValidation("maxbytes", hasMaxBytes); err != nil {
		return nil, err
	}
	return &StructValidator{validate: validate}, nil
}

// Validate implements fiber.StructValidator.
func (v *StructValidator) Validate(out any) error {
	return v.validate.Struct(out)
}

// BindBody decodes the request body into out and validates it.
func BindBody(c fiber.Ctx, out any) error {
	err := c.Bind().Body(out)
	if err == nil {
		return nil
	}

	var invalid validator.ValidationErrors
	if errors.As(err, &invalid) {
		return err
	}
	return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
}

// hasMaxBytes backs the "maxbytes" tag. The built-in "max" counts characters, but bcrypt's
// 72 limit is in bytes, which a password in a non-Latin script reaches three times sooner.
func hasMaxBytes(fl validator.FieldLevel) bool {
	limit, err := strconv.Atoi(fl.Param())
	return err == nil && len(fl.Field().String()) <= limit
}

func describeValidation(invalid validator.ValidationErrors) []ValidationError {
	described := make([]ValidationError, 0, len(invalid))
	for _, e := range invalid {
		described = append(described, ValidationError{
			Field:   e.Field(),
			Tag:     e.Tag(),
			Message: formatMessage(e),
		})
	}
	return described
}

func formatMessage(e validator.FieldError) string {
	switch e.Tag() {
	case "required":
		return e.Field() + " is required"
	case "email":
		return e.Field() + " must be a valid email"
	case "min":
		return e.Field() + " must be at least " + e.Param() + " characters"
	case "max":
		return e.Field() + " must be at most " + e.Param() + " characters"
	case "maxbytes":
		return e.Field() + " must be at most " + e.Param() + " bytes"
	case "gt":
		return e.Field() + " must be greater than " + e.Param()
	case "lte":
		return e.Field() + " must not exceed " + e.Param()
	default:
		return e.Field() + " failed on " + e.Tag() + " validation"
	}
}
