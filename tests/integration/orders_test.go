package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	auth "github.com/TheaCOLINOT/go-project/internal/application/auth"
	orders "github.com/TheaCOLINOT/go-project/internal/application/order"
	payments "github.com/TheaCOLINOT/go-project/internal/application/payment"
	users "github.com/TheaCOLINOT/go-project/internal/application/user"
	api "github.com/TheaCOLINOT/go-project/internal/delivery/http"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/persistence/postgres"
)

type testHasher struct{}

func (testHasher) Hash(s string) (string, error) { return "hash:" + s, nil }
func (testHasher) Verify(hash, s string) bool    { return hash == "hash:"+s }

func testDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL absent")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	root, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	schema := fmt.Sprintf("orders_test_%d", time.Now().UnixNano())
	execSQL(t, root, "CREATE SCHEMA "+schema)
	t.Cleanup(func() { execSQL(t, root, "DROP SCHEMA "+schema+" CASCADE") })
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	migrations, err := filepath.Glob("../../migrations/*.sql")
	if err != nil || len(migrations) == 0 {
		t.Fatal("migrations", err)
	}
	for _, path := range migrations {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		execSQL(t, db, string(data))
	}
	return db
}

func execSQL(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatal(err)
	}
}

func TestOrders(t *testing.T) {
	db := testDatabase(t)
	customers := postgres.NewUserRepository(db)
	codes := make(inbox)
	accounts := auth.New(customers, postgres.NewAuthTokenRepository(db), testHasher{}, codes)
	repo := postgres.NewOrderRepository(db)
	pay := postgres.NewPaymentRepository(db)
	userService := users.New(customers)
	router := api.NewRouter(accounts, userService,
		api.OrderRoutes(orders.New(repo)), api.AdminOrderRoutes(orders.NewAdmin(repo), userService),
		api.PaymentRoutes(payments.New(pay)))
	ctx := context.Background()
	login := func(email string) string {
		if _, err := accounts.Register(ctx, email, "test-client"); err != nil {
			t.Fatal(err)
		}
		if _, err := accounts.Confirm(ctx, email, codes[email]); err != nil {
			t.Fatal(err)
		}
		_, token, err := accounts.Login(ctx, email, "test-client")
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	customer := login("lea@example.org")
	other := login("ines@example.org")
	if err := auth.InitAdmin(ctx, customers, testHasher{}.Hash, "admin@example.org", "admin-test"); err != nil {
		t.Fatal(err)
	}
	_, admin, err := accounts.Login(ctx, "admin@example.org", "admin-test")
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, db, `INSERT INTO categories(name) VALUES ('Bureau');
        INSERT INTO products(business_id,category_id,name,price_ht_cents,vat_rate_basis_points,stock)
            SELECT 'PDT-ABC123',id,'Clavier',1000,2000,9 FROM categories WHERE name='Bureau';
        INSERT INTO products(business_id,category_id,name,price_ht_cents,vat_rate_basis_points,stock)
            SELECT 'PDT-ABC124',id,'Carnet',100,550,5 FROM categories WHERE name='Bureau';
        INSERT INTO carts(business_id,user_id) SELECT 'BSK-ABC123',id FROM users WHERE email='lea@example.org';`)
	call := func(token, method, path string, body any) *httptest.ResponseRecorder {
		data, err := json.Marshal(body)
		if err != nil {
			panic(err)
		}
		r := httptest.NewRequest(method, "/api/"+path, bytes.NewReader(data))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	check := func(w *httptest.ResponseRecorder, status int, out any) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("HTTP %d, attendu %d: %s", w.Code, status, w.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	count := func(query string, want int) {
		t.Helper()
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil || n != want {
			t.Fatalf("%s: %d / %d (%v)", query, n, want, err)
		}
	}
	check(call(customer, "GET", "admin/orders", nil), 403, nil)
	check(call(customer, "GET", "admin/users", nil), 403, nil)
	check(call(admin, "GET", "admin/users?role=invalid", nil), 400, nil)
	var accountsList []dto.User
	check(call(admin, "GET", "admin/users", nil), 200, &accountsList)
	if len(accountsList) != 3 || accountsList[0].Role != "admin" {
		t.Fatal(accountsList)
	}
	check(call(admin, "GET", "admin/users?role=customer", nil), 200, &accountsList)
	if len(accountsList) != 2 || accountsList[0].Email != "ines@example.org" || accountsList[1].Email != "lea@example.org" {
		t.Fatal(accountsList)
	}
	check(call(customer, "GET", "payments/preview", nil), 409, nil)
	execSQL(t, db, `INSERT INTO cart_items(business_id,cart_id,product_id,quantity)
        SELECT 'ITM-ABC123',c.id,p.id,1 FROM carts c, products p WHERE p.name='Clavier'`)
	var preview dto.Preview
	check(call(customer, "GET", "payments/preview", nil), 200, &preview)
	req := dto.Payment{Number: "4242424242424242", CVC: "123", Expiry: time.Now().AddDate(1, 0, 0).Format("01/06"), Version: preview.Version}
	execSQL(t, db, "UPDATE cart_items SET quantity=2")
	check(call(customer, "POST", "payments", req), 409, nil)
	check(call(customer, "GET", "payments/preview", nil), 200, &preview)
	req.Version = preview.Version
	if preview.Total != 2400 {
		t.Fatal(preview.Total)
	}
	check(call(other, "POST", "payments", req), 409, nil)
	execSQL(t, db, "ALTER TABLE payments ADD CONSTRAINT force_failure CHECK (amount_cents=0)")
	check(call(customer, "POST", "payments", req), 500, nil)
	count("SELECT count(*) FROM orders", 0)
	count("SELECT stock FROM products WHERE name='Clavier'", 9)
	count("SELECT count(*) FROM cart_items", 1)
	execSQL(t, db, "ALTER TABLE payments DROP CONSTRAINT force_failure")

	var wg sync.WaitGroup
	responses := make([]*httptest.ResponseRecorder, 2)
	for i := range responses {
		wg.Add(1)
		go func() { defer wg.Done(); responses[i] = call(customer, http.MethodPost, "payments", req) }()
	}
	wg.Wait()
	if responses[0].Code != 201 {
		responses[0], responses[1] = responses[1], responses[0]
	}
	var paid dto.Order
	check(responses[0], 201, &paid)
	check(responses[1], 409, nil)
	count("SELECT count(*) FROM payments WHERE amount_cents=2400", 1)
	count("SELECT count(*) FROM cart_items", 0)
	count("SELECT stock FROM products WHERE name='Clavier'", 7)
	execSQL(t, db, "UPDATE products SET price_ht_cents=50 WHERE name='Clavier'")
	var detail dto.OrderDetails
	check(call(other, "GET", "orders/"+paid.Code, nil), 404, nil)
	check(call(customer, "GET", "orders/"+paid.Code, nil), 200, &detail)
	if detail.Status != "paid" || len(detail.Items) != 1 || detail.Items[0].PriceTTC != 1200 {
		t.Fatal(detail)
	}
	status := func(code, next, reason string, want int) {
		t.Helper()
		check(call(admin, "PATCH", "admin/orders/"+code+"/status", dto.StatusUpdate{Status: next, Reason: reason}), want, nil)
	}
	status(paid.Code, "delivered", "", 409)
	status(paid.Code, "shipping", "", 204)
	status(paid.Code, "delivered", "", 204)
	status(paid.Code, "cancelled", "Erreur", 409)
	var options dto.Options
	check(call(admin, "GET", "admin/orders/options", nil), 200, &options)
	if len(options.Customers) != 2 || len(options.Products) != 2 {
		t.Fatal(options)
	}
	check(call(admin, "GET", "admin/orders/options?products_only=true", nil), 200, &options)
	if len(options.Customers) != 0 || len(options.Products) != 2 {
		t.Fatal(options)
	}
	create := dto.CreateOrder{Email: accountsList[0].Email, Items: []dto.Selection{
		{Code: "PDT-ABC123", Quantity: 1}, {Code: "PDT-ABC124", Quantity: 2}}}
	var pending dto.Order
	check(call(customer, "POST", "admin/orders", create), 403, nil)
	wrongTarget := create
	wrongTarget.Email = "admin@example.org"
	check(call(admin, "POST", "admin/orders", wrongTarget), 404, nil)
	check(call(admin, "POST", "admin/orders", create), 201, &pending)
	if pending.Status != "pending" || pending.Total != 272 {
		t.Fatal(pending)
	}
	status(pending.Code, "cancelled", "", 422)
	status(pending.Code, "cancelled", "Erreur de saisie", 204)
	status(pending.Code, "cancelled", "Erreur", 409)
	count("SELECT stock FROM products WHERE name='Carnet'", 5)
	check(call(other, "GET", "orders/"+pending.Code, nil), 200, &detail)
	if detail.Reason == nil || *detail.Reason != "Erreur de saisie" || len(detail.History) != 2 {
		t.Fatal(detail)
	}
}
