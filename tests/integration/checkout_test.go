package integration

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	carts "github.com/TheaCOLINOT/go-project/internal/application/cart"
	orders "github.com/TheaCOLINOT/go-project/internal/application/order"
	payments "github.com/TheaCOLINOT/go-project/internal/application/payment"
	users "github.com/TheaCOLINOT/go-project/internal/application/user"
	delivery "github.com/TheaCOLINOT/go-project/internal/delivery/http"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/persistence/postgres"
)

func TestCatalogueCartCheckout(t *testing.T) {
	db := database(t)
	orderRepo := postgres.NewOrderRepository(db)
	userService := users.New(postgres.NewUserRepository(db))
	h := router(db,
		delivery.WithCart(carts.New(postgres.NewCartRepository(db))),
		delivery.OrderRoutes(orders.New(orderRepo)),
		delivery.PaymentRoutes(payments.New(postgres.NewPaymentRepository(db))),
		delivery.AdminOrderRoutes(orders.NewAdmin(orderRepo), userService),
	)
	admin := account(t, h, db, "admin@example.com", "admin")
	alice := account(t, h, db, "alice@example.com", "customer")
	bob := account(t, h, db, "bob@example.com", "customer")
	p := createProduct(t, h, admin, "Clavier commun", 5000, 2000, 10)
	book := createProduct(t, h, admin, "Livre", 1000, 550, 4)
	w := request(t, h, "POST", "/api/cart/items", alice, fmt.Sprintf(`{"product_id":%q,"quantity":1}`, p.ID), 200)
	var cart dto.Cart
	if err := json.Unmarshal(w.Body.Bytes(), &cart); err != nil || len(cart.Items) != 1 || cart.BusinessID == nil {
		t.Fatalf("premier article absent : %v", err)
	}
	code := *cart.BusinessID
	request(t, h, "POST", "/api/cart/items", alice, fmt.Sprintf(`{"product_id":%q,"quantity":1}`, book.ID), 200)
	request(t, h, "PATCH", "/api/cart/items/"+cart.Items[0].ID, alice, `{"quantity":2}`, 200)
	request(t, h, "POST", "/api/auth/logout", alice, "", 204)
	request(t, h, "GET", "/api/cart", alice, "", 401)
	alice = loginAccount(t, h, "alice@example.com")
	w = request(t, h, "GET", "/api/cart", alice, "", 200)
	var saved dto.Cart
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	const total = 13055
	if saved.BusinessID == nil || *saved.BusinessID != code || len(saved.Items) != 2 || saved.TotalTTCCents != total {
		t.Fatalf("panier après reconnexion : %+v", saved)
	}
	w = request(t, h, "GET", "/api/payments/preview", alice, "", 200)
	var preview dto.Preview
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.CartCode != code || preview.Total != total || preview.Version == "" {
		t.Fatalf("wrong payment preview: %+v", preview)
	}
	body := fmt.Sprintf(`{"version":%q,"card_number":"4242424242424242","expiry":"12/39","cvc":"123"}`, preview.Version)
	w = request(t, h, "POST", "/api/payments", alice, body, 201)
	var paid dto.Order
	if err := json.Unmarshal(w.Body.Bytes(), &paid); err != nil {
		t.Fatal(err)
	}
	if paid.Total != total || paid.Status != "paid" || !strings.HasPrefix(paid.Code, "CMD-") {
		t.Fatalf("wrong paid order: %+v", paid)
	}
	request(t, h, "POST", "/api/payments", alice, body, 409)
	request(t, h, "GET", "/api/orders/"+paid.Code, alice, "", 200)
	request(t, h, "GET", "/api/orders/"+paid.Code, bob, "", 404)
	w = request(t, h, "GET", "/api/cart", alice, "", 200)
	var empty dto.Cart
	if err := json.Unmarshal(w.Body.Bytes(), &empty); err != nil {
		t.Fatal(err)
	}
	if len(empty.Items) != 0 || empty.TotalTTCCents != 0 {
		t.Fatal("paid cart not cleared")
	}
	for id, expected := range map[string]int{p.ID: 8, book.ID: 3} {
		var stock int
		if err := db.QueryRow(`SELECT stock FROM products WHERE id=$1`, id).Scan(&stock); err != nil {
			t.Fatal(err)
		}
		if stock != expected {
			t.Fatalf("stock du produit %s = %d, attendu %d", id, stock, expected)
		}
	}
	request(t, h, "PATCH", "/api/admin/orders/"+paid.Code+"/status", alice, `{"status":"shipping"}`, 403)
	request(t, h, "PATCH", "/api/admin/orders/"+paid.Code+"/status", admin, `{"status":"shipping"}`, 204)
	w = request(t, h, "GET", "/api/orders", alice, "", 200)
	var history []dto.Order
	if err := json.Unmarshal(w.Body.Bytes(), &history); err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].Code != paid.Code || history[0].Status != "shipping" || history[0].Total != total {
		t.Fatalf("historique après expédition : %+v", history)
	}
	request(t, h, "GET", "/api/admin/users?role=customer", admin, "", 200)
	w = request(t, h, "POST", "/api/admin/orders", admin, fmt.Sprintf(`{"customer_email":"bob@example.com","items":[{"product_code":%q,"quantity":1}]}`, p.BusinessID), 201)
	var manual dto.Order
	if err := json.Unmarshal(w.Body.Bytes(), &manual); err != nil {
		t.Fatal(err)
	}
	if manual.Total != 6000 || manual.Status != "pending" {
		t.Fatalf("wrong admin order: %+v", manual)
	}
}
