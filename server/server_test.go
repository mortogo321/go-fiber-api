package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/mortogo321/go-fiber-api/config"
	"github.com/mortogo321/go-fiber-api/database"
	"github.com/mortogo321/go-fiber-api/models"
	"github.com/mortogo321/go-fiber-api/services"
	"github.com/mortogo321/go-fiber-api/utils"
)

const testSecret = "server-test-secret"

var errNoTestStores = errors.New("set TEST_DB_NAME and TEST_REDIS_URL to run the integration tests")

type stores struct {
	cfg *config.Config
	db  *gorm.DB
	rdb *redis.Client
}

// openStores connects once for the whole package. The integration tests empty the tables they
// use, so they only run on stores named for testing, never on DB_NAME or REDIS_URL.
var openStores = sync.OnceValues(func() (*stores, error) {
	dbName, redisURL := os.Getenv("TEST_DB_NAME"), os.Getenv("TEST_REDIS_URL")
	if dbName == "" || redisURL == "" {
		return nil, errNoTestStores
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	cfg.DBName, cfg.RedisURL, cfg.JWTSecret = dbName, redisURL, testSecret

	db, err := database.ConnectPostgres(cfg)
	if err != nil {
		return nil, err
	}
	rdb, err := database.ConnectRedis(context.Background(), cfg)
	if err != nil {
		return nil, err
	}
	return &stores{cfg: cfg, db: db, rdb: rdb}, nil
})

type api struct {
	*testing.T
	app *fiber.App
	db  *gorm.DB
}

// newAPI returns the real application on empty stores.
func newAPI(t *testing.T) *api {
	t.Helper()
	s, err := openStores()
	if errors.Is(err, errNoTestStores) && os.Getenv("CI") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}

	for _, table := range []any{&models.Product{}, &models.User{}} {
		if err := s.db.Where("1 = 1").Delete(table).Error; err != nil {
			t.Fatalf("empty tables: %v", err)
		}
	}
	cache := services.NewCacheService(s.rdb)
	if err := cache.InvalidatePattern(t.Context(), "products:*"); err != nil {
		t.Fatalf("empty cache: %v", err)
	}
	return &api{T: t, app: newApp(t, s.cfg, s.db, cache), db: s.db}
}

func newApp(t *testing.T, cfg *config.Config, db *gorm.DB, cache *services.CacheService) *fiber.App {
	t.Helper()
	app, err := New(cfg, db, cache, io.Discard)
	if err != nil {
		t.Fatalf("build app: %v", err)
	}
	return app
}

type reply struct {
	Code    int                     `json:"-"`
	Message string                  `json:"message"`
	Error   string                  `json:"error"`
	Errors  []utils.ValidationError `json:"errors"`
	Data    json.RawMessage         `json:"data"`
	Meta    struct {
		Page, Limit, Total int
		TotalPages         int `json:"total_pages"`
	} `json:"meta"`
}

// call sends body, a string as it is and anything else as JSON, and decodes the reply.
func (a *api) call(method, path, token string, body any) reply {
	a.Helper()
	payload, isRaw := body.(string)
	if body != nil && !isRaw {
		encoded, err := json.Marshal(body)
		if err != nil {
			a.Fatalf("encode body: %v", err)
		}
		payload = string(encoded)
	}

	req := httptest.NewRequestWithContext(a.Context(), method, path, strings.NewReader(payload))
	req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	if token != "" {
		req.Header.Set(fiber.HeaderAuthorization, "Bearer "+token)
	}

	// Hashing a password under the race detector takes longer than Test's default second.
	resp, err := a.app.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	if err != nil {
		a.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	got := reply{Code: resp.StatusCode}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		a.Fatalf("%s %s: decode reply: %v", method, path, err)
	}
	return got
}

// expect is call for requests whose status is all that matters, or that later steps rely on.
func (a *api) expect(status int, method, path, token string, body any) reply {
	a.Helper()
	got := a.call(method, path, token, body)
	if got.Code != status {
		a.Fatalf("%s %s: status = %d (%s), want %d", method, path, got.Code, got.Error, status)
	}
	return got
}

// signIn adds a user straight to the database and returns a token for it.
func (a *api) signIn(email string) string {
	a.Helper()
	user := models.User{Email: email, Password: "not-a-hash", Name: "Tester", Role: "user"}
	if err := a.db.Create(&user).Error; err != nil {
		a.Fatalf("create user: %v", err)
	}
	token, err := utils.GenerateToken(user.ID, user.Role, testSecret, time.Hour)
	if err != nil {
		a.Fatalf("sign token: %v", err)
	}
	return token
}

func (a *api) createProduct(token, sku string) models.Product {
	a.Helper()
	got := a.expect(http.StatusCreated, http.MethodPost, "/api/products", token, fiber.Map{"name": "Item " + sku, "price": 9.99, "sku": sku})
	return decode[models.Product](a.T, got.Data)
}

func decode[T any](t *testing.T, data json.RawMessage) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return value
}

func TestRoutes_WithoutStores(t *testing.T) {
	a := &api{T: t, app: newApp(t, &config.Config{JWTSecret: testSecret}, nil, nil)}

	a.expect(http.StatusOK, http.MethodGet, "/api/health", "", nil)
	a.expect(http.StatusNotFound, http.MethodGet, "/api/nope", "", nil)
	a.expect(http.StatusUnauthorized, http.MethodGet, "/api/auth/profile", "", nil)
	a.expect(http.StatusUnauthorized, http.MethodGet, "/api/products", "", nil)
	a.expect(http.StatusUnauthorized, http.MethodDelete, "/api/products/1", "", nil)
}

func TestRateLimit_SparesHealthChecks(t *testing.T) {
	a := &api{T: t, app: newApp(t, &config.Config{JWTSecret: testSecret}, nil, nil)}

	for range 100 {
		a.expect(http.StatusNotFound, http.MethodGet, "/api/nope", "", nil)
	}
	a.expect(http.StatusTooManyRequests, http.MethodGet, "/api/nope", "", nil)
	a.expect(http.StatusOK, http.MethodGet, "/api/health", "", nil)
}

func TestRequestLog_ShowsFinalStatus(t *testing.T) {
	var out bytes.Buffer
	app, err := New(&config.Config{JWTSecret: testSecret}, nil, nil, &out)
	if err != nil {
		t.Fatalf("build app: %v", err)
	}
	// The product list panics on its nil database once the caller is let in.
	token, err := utils.GenerateToken(1, "user", testSecret, time.Hour)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	a := &api{T: t, app: app}
	a.expect(http.StatusUnauthorized, http.MethodGet, "/api/products", "", nil)
	a.expect(http.StatusInternalServerError, http.MethodGet, "/api/products", token, nil)

	for _, want := range []string{"GET /api/products -> 401", "GET /api/products -> 500"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("request log lacks %q:\n%s", want, out.String())
		}
	}
}

func TestAuth_RegisterLoginProfile(t *testing.T) {
	a := newAPI(t)
	account := fiber.Map{"email": "mia@example.com", "password": "password123", "name": "Mia"}

	created := a.expect(http.StatusCreated, http.MethodPost, "/api/auth/register", "", account)
	if strings.Contains(string(created.Data), "password") {
		t.Errorf("register reply exposes the password field: %s", created.Data)
	}
	a.expect(http.StatusConflict, http.MethodPost, "/api/auth/register", "", account)

	login := a.expect(http.StatusOK, http.MethodPost, "/api/auth/login", "", account)
	token := decode[struct{ Token string }](t, login.Data).Token

	profile := a.expect(http.StatusOK, http.MethodGet, "/api/auth/profile", token, nil)
	if email := decode[models.UserResponse](t, profile.Data).Email; email != "mia@example.com" {
		t.Errorf("profile email = %q, want mia@example.com", email)
	}

	wrong := a.expect(http.StatusUnauthorized, http.MethodPost, "/api/auth/login", "", fiber.Map{"email": "mia@example.com", "password": "password124"})
	unknown := a.expect(http.StatusUnauthorized, http.MethodPost, "/api/auth/login", "", fiber.Map{"email": "who@example.com", "password": "password123"})
	if wrong.Error != unknown.Error {
		t.Errorf("login tells a wrong password (%q) from an unknown e-mail (%q)", wrong.Error, unknown.Error)
	}
}

func TestRequestValidation(t *testing.T) {
	a := newAPI(t)
	token := a.signIn("mia@example.com")
	product := a.createProduct(token, "SKU-1")
	productPath := fmt.Sprintf("/api/products/%d", product.ID)

	register := func(email, password, name string) fiber.Map {
		return fiber.Map{"email": email, "password": password, "name": name}
	}
	create := func(name string, price float64, sku string) fiber.Map {
		return fiber.Map{"name": name, "price": price, "sku": sku}
	}

	tests := []struct {
		name, method, path string
		body               any
		want               int
		wantTag            string
	}{
		{"broken JSON", http.MethodPost, "/api/auth/register", "{", http.StatusBadRequest, ""},
		{"invalid e-mail", http.MethodPost, "/api/auth/register", register("mia", "password123", "Mia"), http.StatusUnprocessableEntity, "email"},
		{"short password", http.MethodPost, "/api/auth/register", register("a@example.com", "short", "Mia"), http.StatusUnprocessableEntity, "min"},
		{"password over 72 bytes", http.MethodPost, "/api/auth/register", register("a@example.com", strings.Repeat("ก", 25), "Mia"), http.StatusUnprocessableEntity, "maxbytes"},
		{"name longer than its column", http.MethodPost, "/api/auth/register", register("a@example.com", "password123", strings.Repeat("n", 256)), http.StatusUnprocessableEntity, "max"},
		{"missing product name", http.MethodPost, "/api/products", create("", 1, "SKU-2"), http.StatusUnprocessableEntity, "required"},
		{"negative price", http.MethodPost, "/api/products", create("Item", -1, "SKU-2"), http.StatusUnprocessableEntity, "gt"},
		{"price larger than its column", http.MethodPost, "/api/products", create("Item", 1e8, "SKU-2"), http.StatusUnprocessableEntity, "lte"},
		{"SKU longer than its column", http.MethodPost, "/api/products", create("Item", 1, strings.Repeat("s", 101)), http.StatusUnprocessableEntity, "max"},
		{"SKU in use", http.MethodPost, "/api/products", create("Item", 1, "SKU-1"), http.StatusConflict, ""},
		{"update to an empty name", http.MethodPut, productPath, fiber.Map{"name": ""}, http.StatusUnprocessableEntity, "min"},
		{"ID that is not a number", http.MethodGet, "/api/products/one", nil, http.StatusBadRequest, ""},
		{"ID beyond bigint", http.MethodGet, "/api/products/9223372036854775808", nil, http.StatusBadRequest, ""},
		{"unknown ID", http.MethodGet, "/api/products/9223372036854775807", nil, http.StatusNotFound, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := (&api{T: t, app: a.app}).call(tt.method, tt.path, token, tt.body)
			if got.Code != tt.want {
				t.Fatalf("status = %d (%s), want %d", got.Code, got.Error, tt.want)
			}
			if tt.wantTag != "" && (len(got.Errors) != 1 || got.Errors[0].Tag != tt.wantTag) {
				t.Errorf("errors = %+v, want one %q", got.Errors, tt.wantTag)
			}
		})
	}
}

func TestProducts_CachedPages(t *testing.T) {
	a := newAPI(t)
	token := a.signIn("mia@example.com")
	for _, sku := range []string{"SKU-1", "SKU-2", "SKU-3"} {
		a.createProduct(token, sku)
	}

	// Each page is asked for twice: the second reply comes from the cache and must match the first.
	for page, wantSKUs := range map[int][]string{1: {"SKU-3", "SKU-2"}, 2: {"SKU-1"}, 3: {}} {
		for _, wantMessage := range []string{"products retrieved", "products retrieved (cached)"} {
			got := a.expect(http.StatusOK, http.MethodGet, fmt.Sprintf("/api/products?page=%d&limit=2", page), token, nil)
			if got.Message != wantMessage {
				t.Errorf("page %d: message = %q, want %q", page, got.Message, wantMessage)
			}

			skus := []string{}
			for _, product := range decode[[]models.Product](t, got.Data) {
				skus = append(skus, product.SKU)
			}
			if fmt.Sprint(skus) != fmt.Sprint(wantSKUs) {
				t.Errorf("page %d: products = %v, want %v", page, skus, wantSKUs)
			}
			if got.Meta.Page != page || got.Meta.Limit != 2 || got.Meta.Total != 3 || got.Meta.TotalPages != 2 {
				t.Errorf("page %d: meta = %+v", page, got.Meta)
			}
		}
	}

	got := a.expect(http.StatusOK, http.MethodGet, "/api/products?page=9223372036854775807&limit=1000", token, nil)
	if got.Meta.Page != 1 || got.Meta.Limit != 20 {
		t.Errorf("unusable page and limit: meta = %+v, want page 1 and limit 20", got.Meta)
	}
}

func TestProducts_WritesRefreshCachedReads(t *testing.T) {
	a := newAPI(t)
	token := a.signIn("mia@example.com")
	path := fmt.Sprintf("/api/products/%d", a.createProduct(token, "SKU-1").ID)

	// read fills the cache, so each check below would see old data if the write before it left it there.
	read := func() (models.Product, int) {
		product := a.expect(http.StatusOK, http.MethodGet, path, token, nil)
		list := a.expect(http.StatusOK, http.MethodGet, "/api/products", token, nil)
		return decode[models.Product](t, product.Data), list.Meta.Total
	}
	read()

	a.expect(http.StatusOK, http.MethodPut, path, token, fiber.Map{"description": "", "price": 12.5})
	if product, _ := read(); product.Price != 12.5 || product.Name != "Item SKU-1" {
		t.Errorf("after update: product = %+v, want price 12.5 and the name unchanged", product)
	}

	a.createProduct(token, "SKU-2")
	if _, total := read(); total != 2 {
		t.Errorf("after create: total = %d, want 2", total)
	}
	a.expect(http.StatusConflict, http.MethodPut, path, token, fiber.Map{"sku": "SKU-2"})

	a.expect(http.StatusOK, http.MethodDelete, path, token, nil)
	a.expect(http.StatusNotFound, http.MethodGet, path, token, nil)
}

func TestProducts_OnlyOwnerMayChange(t *testing.T) {
	a := newAPI(t)
	path := fmt.Sprintf("/api/products/%d", a.createProduct(a.signIn("owner@example.com"), "SKU-1").ID)
	other := a.signIn("other@example.com")

	a.expect(http.StatusOK, http.MethodGet, path, other, nil)
	a.expect(http.StatusForbidden, http.MethodPut, path, other, fiber.Map{"price": 1})
	a.expect(http.StatusForbidden, http.MethodDelete, path, other, nil)
}

func TestProducts_SurviveCacheOutage(t *testing.T) {
	a := newAPI(t)
	token := a.signIn("mia@example.com")

	closed := redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
	if err := closed.Close(); err != nil {
		t.Fatalf("close redis client: %v", err)
	}
	a.app = newApp(t, &config.Config{JWTSecret: testSecret}, a.db, services.NewCacheService(closed))

	a.createProduct(token, "SKU-1")
	if got := a.expect(http.StatusOK, http.MethodGet, "/api/products", token, nil); got.Meta.Total != 1 {
		t.Errorf("total = %d, want 1", got.Meta.Total)
	}
}
