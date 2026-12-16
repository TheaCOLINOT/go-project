package integration

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	applicationauth "github.com/TheaCOLINOT/go-project/internal/application/auth"
	applicationproduct "github.com/TheaCOLINOT/go-project/internal/application/product"
	applicationuser "github.com/TheaCOLINOT/go-project/internal/application/user"
	delivery "github.com/TheaCOLINOT/go-project/internal/delivery/http"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/persistence/postgres"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/security"
)

type hasher struct{}

func (hasher) Hash(value string) (string, error) { return security.HashPassword(value) }
func (hasher) Verify(encoded, value string) bool { return security.VerifyPassword(encoded, value) }

// Every test owns a fresh schema; existing tables and users are untouched.
func database(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run isolated PostgreSQL integration tests")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid test database URL")
	}
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "p2_test_" + hex.EncodeToString(random[:])
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema+",public")
	u.RawQuery = q.Encode()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		if _, err := admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); err != nil {
			t.Error(err)
		}
		admin.Close()
	})
	files, err := filepath.Glob("../../migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("migrations not found")
	}
	for _, file := range files {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(file), err)
		}
	}
	return db
}

type inbox map[string]string

func (i inbox) Send(_ context.Context, email, code string) error {
	i[email] = code
	return nil
}

type testRouter struct {
	http.Handler
	codes inbox
}

func router(db *sql.DB, options ...delivery.Module) *testRouter {
	users := postgres.NewUserRepository(db)
	codes := make(inbox)
	auth := applicationauth.New(users, postgres.NewAuthTokenRepository(db), hasher{}, codes)
	options = append([]delivery.Module{delivery.WithProducts(applicationproduct.New(postgres.NewProductRepository(db)))}, options...)
	return &testRouter{Handler: delivery.NewRouter(auth, applicationuser.New(users), options...), codes: codes}
}

func request(t *testing.T, h http.Handler, method, path, token, body string, want int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: %d %s, want %d", method, path, w.Code, w.Body.String(), want)
	}
	return w
}

func account(t *testing.T, h *testRouter, db *sql.DB, email, role string) string {
	t.Helper()
	if role == "admin" {
		users := postgres.NewUserRepository(db)
		if err := applicationauth.InitAdmin(t.Context(), users, security.HashPassword, email, "integration-password"); err != nil {
			t.Fatal(err)
		}
	} else {
		body := fmt.Sprintf(`{"email":%q,"password":"integration-password"}`, email)
		request(t, h, "POST", "/api/auth/register", "", body, 201)
		confirmation := fmt.Sprintf(`{"email":%q,"code":%q}`, email, h.codes[email])
		request(t, h, "POST", "/api/auth/confirm", "", confirmation, 200)
	}
	return loginAccount(t, h, email)
}

func loginAccount(t *testing.T, h http.Handler, email string) string {
	t.Helper()
	body := fmt.Sprintf(`{"email":%q,"password":"integration-password"}`, email)
	w := request(t, h, "POST", "/api/auth/login", "", body, 200)
	var login struct {
		Token string `json:"access_token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	return login.Token
}

func createProduct(t *testing.T, h http.Handler, token, name string, price int64, vat, stock int) dto.Product {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"category_id":"550e8400-e29b-41d4-a716-446655440000","description":"Clavier 100%% _ test","price_ht_cents":%d,"vat_rate_basis_points":%d,"stock":%d}`, name, price, vat, stock)
	w := request(t, h, "POST", "/api/admin/products", token, body, 201)
	var p dto.Product
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCatalogue(t *testing.T) {
	db := database(t)
	h := router(db)
	admin := account(t, h, db, "admin@example.com", "admin")
	client := account(t, h, db, "client@example.com", "customer")
	request(t, h, "POST", "/api/admin/products", "", "{}", 401)
	request(t, h, "POST", "/api/admin/products", client, "{}", 403)
	request(t, h, "POST", "/api/admin/products", admin, `{"name":"bad"}`, 400)
	p := createProduct(t, h, admin, " Clavier AZERTY ", 5000, 2000, 12)
	if !regexp.MustCompile(`^PDT-[A-Z0-9]{6}$`).MatchString(p.BusinessID) {
		t.Fatalf("unexpected product code: %s", p.BusinessID)
	}
	if p.PriceTTCCents != 6000 || p.Name != "Clavier AZERTY" || !strings.HasPrefix(p.BusinessID, "PDT-") {
		t.Fatalf("invalid product: %+v", p)
	}
	request(t, h, "GET", "/api/products/"+p.ID, "", "", 200)
	request(t, h, "GET", "/api/products/not-a-uuid", "", "", 400)
	request(t, h, "GET", "/api/products/550e8400-e29b-41d4-a716-446655440099", "", "", 404)
	createProduct(t, h, admin, "Autre", 10000, 550, 2)
	for _, path := range []string{
		"/api/products?name=azerty&category_id=" + p.CategoryID + "&min_price_ht_cents=5000&max_price_ht_cents=5000&min_price_ttc_cents=6000&max_price_ttc_cents=6000",
		"/api/products?name=clavier&description=" + url.QueryEscape("100% _"),
	} {
		w := request(t, h, "GET", path, "", "", 200)
		var result struct {
			Items []dto.Product `json:"items"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Items) != 1 || result.Items[0].ID != p.ID {
			t.Fatalf("wrong filter result: %s", w.Body.String())
		}
	}
	for _, query := range []string{"min_price_ht_cents=-1", "min_price_ht_cents=10&max_price_ht_cents=2", "min_price_ttc_cents=no", "category_id=bad", "name=a&name=b", "unknown=x"} {
		request(t, h, "GET", "/api/products?"+query, "", "", 400)
	}
	request(t, h, "POST", "/api/admin/products", admin, `{"name":"X","category_id":"550e8400-e29b-41d4-a716-446655440099","price_ht_cents":1,"vat_rate_basis_points":0,"stock":1}`, 404)
	if _, err := db.ExecContext(context.Background(), `UPDATE products SET is_active=false WHERE id=$1`, p.ID); err != nil {
		t.Fatal(err)
	}
	request(t, h, "GET", "/api/products/"+p.ID, "", "", 404)
	w := request(t, h, "GET", "/api/products?name=clavier", "", "", 200)
	if strings.TrimSpace(w.Body.String()) != `{"items":[]}` {
		t.Fatal(w.Body.String())
	}
}

func TestInitialCategories(t *testing.T) {
	db := database(t)
	h := router(db)
	check := func() {
		t.Helper()
		w := request(t, h, "GET", "/api/categories", "", "", 200)
		var result struct {
			Items []dto.Category `json:"items"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		count := make(map[string]int)
		for _, category := range result.Items {
			count[category.Name]++
		}
		if count["Informatique"] != 1 || count["Livres"] != 1 {
			t.Fatalf("catégories initiales incorrectes : %v", count)
		}
	}
	check()
	migration, err := os.ReadFile("../../migrations/006_seed_categories.sql")
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, db, string(migration))
	check()
}
