package handlers

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/mortogo321/go-fiber-api/config"
	"github.com/mortogo321/go-fiber-api/middleware"
	"github.com/mortogo321/go-fiber-api/models"
	"github.com/mortogo321/go-fiber-api/utils"
)

const tokenTTL = 24 * time.Hour

// AuthHandler serves registration, login and the caller's own profile.
type AuthHandler struct {
	db  *gorm.DB
	cfg *config.Config
}

// NewAuthHandler creates an AuthHandler that signs tokens with the configured secret.
func NewAuthHandler(db *gorm.DB, cfg *config.Config) *AuthHandler {
	return &AuthHandler{db: db, cfg: cfg}
}

// RegisterRequest is the body of POST /api/auth/register.
type RegisterRequest struct {
	Email    string `json:"email" validate:"required,email,max=255"`
	Password string `json:"password" validate:"required,min=8,maxbytes=72"`
	Name     string `json:"name" validate:"required,min=2,max=255"`
}

// LoginRequest is the body of POST /api/auth/login.
type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

// LoginResponse carries the signed token and the user it belongs to.
type LoginResponse struct {
	Token string              `json:"token"`
	User  models.UserResponse `json:"user"`
}

// Register creates a new user account with a hashed password.
func (h *AuthHandler) Register(c fiber.Ctx) error {
	var req RegisterRequest
	if err := utils.BindBody(c, &req); err != nil {
		return err
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	user := models.User{
		Email:    req.Email,
		Password: string(hashed),
		Name:     req.Name,
		Role:     "user",
	}
	err = h.db.WithContext(c.Context()).Create(&user).Error
	if err != nil {
		return clientError(err, gorm.ErrDuplicatedKey, fiber.StatusConflict, "email already registered")
	}

	return utils.SuccessResponse(c, fiber.StatusCreated, "user registered successfully", user.ToResponse())
}

// Login authenticates a user and returns a JWT token.
func (h *AuthHandler) Login(c fiber.Ctx) error {
	var req LoginRequest
	if err := utils.BindBody(c, &req); err != nil {
		return err
	}

	const denied = "invalid credentials"

	var user models.User
	err := h.db.WithContext(c.Context()).Where("email = ?", req.Email).First(&user).Error
	if err != nil {
		return clientError(err, gorm.ErrRecordNotFound, fiber.StatusUnauthorized, denied)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, denied)
	}

	token, err := utils.GenerateToken(user.ID, user.Role, h.cfg.JWTSecret, tokenTTL)
	if err != nil {
		return fmt.Errorf("sign token: %w", err)
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "login successful", LoginResponse{
		Token: token,
		User:  user.ToResponse(),
	})
}

// GetProfile returns the current authenticated user's profile.
func (h *AuthHandler) GetProfile(c fiber.Ctx) error {
	claims, err := middleware.Claims(c)
	if err != nil {
		return err
	}

	var user models.User
	err = h.db.WithContext(c.Context()).First(&user, claims.UserID).Error
	if err != nil {
		return clientError(err, gorm.ErrRecordNotFound, fiber.StatusNotFound, "user not found")
	}

	return utils.SuccessResponse(c, fiber.StatusOK, "profile retrieved", user.ToResponse())
}
