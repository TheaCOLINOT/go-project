package integration

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	applicationorder "github.com/TheaCOLINOT/go-project/internal/application/order"
	application "github.com/TheaCOLINOT/go-project/internal/application/user"
	delivery "github.com/TheaCOLINOT/go-project/internal/delivery/http"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/persistence/postgres"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/security"
)

func TestUserAdministration(t *testing.T) {
	db := database(t)
	repo := postgres.NewUserRepository(db)
	h := router(db, delivery.UserAdminRoutes(application.NewAdmin(repo, security.HashPassword)), delivery.AdminOrderRoutes(applicationorder.NewAdmin(postgres.NewOrderRepository(db)), application.New(repo)))
	admin := account(t, h, db, "admin@example.com", "admin")
	customer := account(t, h, db, "customer@example.com", "customer")
	w := request(t, h, "GET", "/api/users/me", admin, "", 200)
	var actor dto.User
	if err := json.Unmarshal(w.Body.Bytes(), &actor); err != nil {
		t.Fatal(err)
	}
	path := "/api/admin/users/" + actor.ID
	for _, route := range []struct{ method, path, body string }{
		{"GET", "/api/admin/users", ""}, {"GET", path, ""},
		{"POST", "/api/admin/users", "{}"}, {"PATCH", path, "{}"},
		{"POST", path + "/confirm", ""}, {"DELETE", path, ""},
	} {
		request(t, h, route.method, route.path, "", route.body, 401)
		request(t, h, route.method, route.path, customer, route.body, 403)
	}
	for _, body := range []string{
		`{"email":"invalid","password":"integration-password"}`,
		`{"email":"new@example.com","password":"short"}`,
		`{"email":"new@example.com","password":"integration-password","role":"root"}`,
	} {
		request(t, h, "POST", "/api/admin/users", admin, body, 400)
	}
	w = request(t, h, "POST", "/api/admin/users", admin, `{"email":" NEW@example.com ","password":"integration-password"}`, 201)
	if strings.Contains(w.Body.String(), "password") {
		t.Fatal("password exposed")
	}
	var created dto.User
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Email != "new@example.com" || created.IsConfirmed || created.Role != "customer" {
		t.Fatalf("unexpected user: %+v", created)
	}
	path = "/api/admin/users/" + created.ID
	request(t, h, "GET", path, admin, "", 200)
	request(t, h, "POST", "/api/auth/login", "", `{"email":"new@example.com","password":"integration-password"}`, 403)
	request(t, h, "POST", "/api/admin/users", admin, `{"email":"new@example.com","password":"integration-password"}`, 409)
	request(t, h, "POST", path+"/confirm", admin, "", 200)
	token := loginAccount(t, h, created.Email)
	request(t, h, "PATCH", path, admin, `{}`, 400)
	request(t, h, "PATCH", path, admin, `{"role":"root"}`, 400)
	request(t, h, "PATCH", path, admin, `{"email":"admin@example.com"}`, 409)
	request(t, h, "PATCH", path, admin, `{"email":"updated@example.com","role":"admin"}`, 200)
	request(t, h, "GET", "/api/users/me", token, "", 401)
	token = loginAccount(t, h, "updated@example.com")
	request(t, h, "GET", "/api/admin/users", token, "", 200)
	request(t, h, "DELETE", "/api/admin/users/"+actor.ID, admin, "", 409)
	request(t, h, "PATCH", "/api/admin/users/"+actor.ID, admin, `{"role":"customer"}`, 409)
	request(t, h, "PATCH", "/api/admin/users/"+actor.ID, admin, `{"is_confirmed":false}`, 409)
	if _, err := db.Exec(`INSERT INTO orders (business_id,user_id,total_ttc_cents) VALUES ('CMD-ABC123',$1,1055)`, created.ID); err != nil {
		t.Fatal(err)
	}
	product := createProduct(t, h, admin, "Livre conservé", 1000, 550, 5)
	if _, err := db.Exec(`INSERT INTO order_items (order_id,product_id,product_name_snapshot,quantity,unit_price_ht_cents,vat_rate_basis_points,unit_price_ttc_cents) SELECT id,$2,'Livre conservé',1,1000,550,1055 FROM orders WHERE user_id=$1`, created.ID, product.ID); err != nil {
		t.Fatal(err)
	}
	request(t, h, "DELETE", path, admin, "", 204)
	request(t, h, "GET", path, admin, "", 404)
	request(t, h, "GET", "/api/users/me", token, "", 401)
	request(t, h, "POST", "/api/auth/login", "", `{"email":"updated@example.com","password":"integration-password"}`, 401)
	w = request(t, h, "GET", "/api/admin/users", admin, "", 200)
	if strings.Contains(w.Body.String(), created.ID) {
		t.Fatal("deleted user still listed")
	}
	var total int64
	if err := db.QueryRow(`SELECT total_ttc_cents FROM orders WHERE user_id=$1`, created.ID).Scan(&total); err != nil || total != 1055 {
		t.Fatalf("order lost: %d %v", total, err)
	}
	w = request(t, h, "GET", "/api/admin/orders/CMD-ABC123", admin, "", 200)
	if !strings.Contains(w.Body.String(), "Livre conservé") || strings.Contains(w.Body.String(), "updated@example.com") {
		t.Fatal("order details not preserved or account not anonymized", w.Body.String())
	}
	var email, hash string
	if err := db.QueryRow(`SELECT email,password_hash FROM users WHERE id=$1 AND is_deleted`, created.ID).Scan(&email, &hash); err != nil || hash != "" || email == "updated@example.com" {
		t.Fatal("account not anonymized", err)
	}
	for _, address := range []string{"updated@example.com", email} {
		body := fmt.Sprintf(`{"customer_email":%q,"items":[{"product_code":%q,"quantity":1}]}`, address, product.BusinessID)
		request(t, h, "POST", "/api/admin/orders", admin, body, 404)
	}
	var count, stock int
	if err := db.QueryRow(`SELECT count(*) FROM orders WHERE user_id=$1`, created.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("commandes après suppression du compte : %d (%v)", count, err)
	}
	if err := db.QueryRow(`SELECT stock FROM products WHERE id=$1`, product.ID).Scan(&stock); err != nil || stock != 5 {
		t.Fatalf("stock après refus de la commande : %d (%v)", stock, err)
	}
	request(t, h, "GET", "/api/admin/users/not-a-uuid", admin, "", 400)
	request(t, h, "GET", "/api/admin/users/00000000-0000-4000-8000-000000000001", admin, "", 404)
}
