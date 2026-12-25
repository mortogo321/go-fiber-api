package handlers

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"github.com/mortogo321/go-fiber-api/middleware"
	"github.com/mortogo321/go-fiber-api/models"
	"github.com/mortogo321/go-fiber-api/services"
	"github.com/mortogo321/go-fiber-api/utils"
)

const (
	productListCacheKey = "products:list:%d:%d"
	productCacheKey     = "products:%d"
	productCachePattern = "products:*"
	cacheTTL            = 5 * time.Minute

	defaultPageSize = 20
	maxPageSize     = 100

	skuTaken = "SKU already in use"
)

// ProductHandler serves product CRUD with cached reads.
type ProductHandler struct {
	db    *gorm.DB
	cache *services.CacheService
}

// NewProductHandler creates a ProductHandler that caches reads in the given cache.
func NewProductHandler(db *gorm.DB, cache *services.CacheService) *ProductHandler {
	return &ProductHandler{db: db, cache: cache}
}

// CreateProductRequest is the body of POST /api/products. Its limits match the columns.
type CreateProductRequest struct {
	Name        string  `json:"name" validate:"required,min=2,max=255"`
	Description string  `json:"description"`
	Price       float64 `json:"price" validate:"required,gt=0,lte=99999999.99"`
	SKU         string  `json:"sku" validate:"required,min=3,max=100"`
}

// UpdateProductRequest is the body of PUT /api/products/:id. Fields left out stay unchanged.
type UpdateProductRequest struct {
	Name        *string  `json:"name" validate:"omitempty,min=2,max=255"`
	Description *string  `json:"description"`
	Price       *float64 `json:"price" validate:"omitempty,gt=0,lte=99999999.99"`
	SKU         *string  `json:"sku" validate:"omitempty,min=3,max=100"`
}

// productPage is one cached page of the list. It keeps the total,
// so a cached reply has the same pagination meta as a fresh one.
type productPage struct {
	Products []models.Product `json:"products"`
	Total    int64            `json:"total"`
}

// GetProducts returns one page of products, newest first, with Redis cache-aside.
func (h *ProductHandler) GetProducts(c fiber.Ctx) error {
	// An int32 page cannot overflow the offset below. One that does not fit counts as page 1.
	page := max(int(fiber.Query[int32](c, "page", 1)), 1)
	limit := fiber.Query(c, "limit", defaultPageSize)
	if limit < 1 || limit > maxPageSize {
		limit = defaultPageSize
	}

	key := fmt.Sprintf(productListCacheKey, page, limit)
	list, hit, err := services.Remember(c.Context(), h.cache, key, cacheTTL, func() (productPage, error) {
		return h.findPage(c.Context(), (page-1)*limit, limit)
	})
	if err != nil {
		return err
	}

	return utils.PaginateResponse(c, fiber.StatusOK, cachedMessage("products retrieved", hit), list.Products, page, limit, list.Total)
}

// GetProduct returns a single product by ID with caching.
func (h *ProductHandler) GetProduct(c fiber.Ctx) error {
	id, err := productID(c)
	if err != nil {
		return err
	}

	key := fmt.Sprintf(productCacheKey, id)
	product, hit, err := services.Remember(c.Context(), h.cache, key, cacheTTL, func() (*models.Product, error) {
		return h.find(c.Context(), id)
	})
	if err != nil {
		return err
	}

	return utils.SuccessResponse(c, fiber.StatusOK, cachedMessage("product retrieved", hit), product)
}

// CreateProduct creates a new product for the authenticated user.
func (h *ProductHandler) CreateProduct(c fiber.Ctx) error {
	claims, err := middleware.Claims(c)
	if err != nil {
		return err
	}

	var req CreateProductRequest
	if err := utils.BindBody(c, &req); err != nil {
		return err
	}

	product := models.Product{
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		SKU:         req.SKU,
		UserID:      claims.UserID,
	}
	if err := h.db.WithContext(c.Context()).Create(&product).Error; err != nil {
		return clientError(err, gorm.ErrDuplicatedKey, fiber.StatusConflict, skuTaken)
	}
	h.invalidate(c.Context())

	return utils.SuccessResponse(c, fiber.StatusCreated, "product created", product)
}

// UpdateProduct updates an existing product owned by the authenticated user.
func (h *ProductHandler) UpdateProduct(c fiber.Ctx) error {
	product, err := h.findOwned(c)
	if err != nil {
		return err
	}

	var req UpdateProductRequest
	if err := utils.BindBody(c, &req); err != nil {
		return err
	}

	updates := make(map[string]any)
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Price != nil {
		updates["price"] = *req.Price
	}
	if req.SKU != nil {
		updates["sku"] = *req.SKU
	}

	if err := h.db.WithContext(c.Context()).Model(product).Updates(updates).Error; err != nil {
		return clientError(err, gorm.ErrDuplicatedKey, fiber.StatusConflict, skuTaken)
	}
	h.invalidate(c.Context())

	return utils.SuccessResponse(c, fiber.StatusOK, "product updated", product)
}

// DeleteProduct removes a product owned by the authenticated user.
func (h *ProductHandler) DeleteProduct(c fiber.Ctx) error {
	product, err := h.findOwned(c)
	if err != nil {
		return err
	}

	if err := h.db.WithContext(c.Context()).Delete(product).Error; err != nil {
		return fmt.Errorf("delete product: %w", err)
	}
	h.invalidate(c.Context())

	return utils.SuccessResponse(c, fiber.StatusOK, "product deleted", nil)
}

func (h *ProductHandler) findPage(ctx context.Context, offset, limit int) (productPage, error) {
	db := h.db.WithContext(ctx)

	var list productPage
	if err := db.Model(&models.Product{}).Count(&list.Total).Error; err != nil {
		return list, fmt.Errorf("count products: %w", err)
	}
	// IDs only grow, so this is newest first, and unlike created_at they are indexed and never tie.
	if err := db.Order("id DESC").Offset(offset).Limit(limit).Find(&list.Products).Error; err != nil {
		return list, fmt.Errorf("list products: %w", err)
	}
	return list, nil
}

func (h *ProductHandler) find(ctx context.Context, id uint64) (*models.Product, error) {
	var product models.Product
	if err := h.db.WithContext(ctx).First(&product, id).Error; err != nil {
		return nil, clientError(err, gorm.ErrRecordNotFound, fiber.StatusNotFound, "product not found")
	}
	return &product, nil
}

// findOwned loads the product named in the URL for a change that only its owner may make.
func (h *ProductHandler) findOwned(c fiber.Ctx) (*models.Product, error) {
	claims, err := middleware.Claims(c)
	if err != nil {
		return nil, err
	}

	id, err := productID(c)
	if err != nil {
		return nil, err
	}

	product, err := h.find(c.Context(), id)
	if err != nil {
		return nil, err
	}
	if product.UserID != claims.UserID {
		return nil, fiber.NewError(fiber.StatusForbidden, "not authorized to change this product")
	}
	return product, nil
}

// invalidate drops every cached product after a write. The write has already succeeded,
// so a failure is only logged; readers see old data for at most cacheTTL.
func (h *ProductHandler) invalidate(ctx context.Context) {
	if err := h.cache.InvalidatePattern(ctx, productCachePattern); err != nil {
		log.Printf("invalidate product cache: %v", err)
	}
}

// productID reads the :id parameter. PostgreSQL's bigint is signed, hence 63 bits.
func productID(c fiber.Ctx) (uint64, error) {
	id, err := strconv.ParseUint(c.Params("id"), 10, 63)
	if err != nil {
		return 0, fiber.NewError(fiber.StatusBadRequest, "invalid product ID")
	}
	return id, nil
}

func cachedMessage(message string, hit bool) string {
	if hit {
		return message + " (cached)"
	}
	return message
}
