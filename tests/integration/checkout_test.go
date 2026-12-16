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
	request(t, h, "POST", "/api/cart/items", alice, fmt.Sprintf(`{"product_id":%q,"quantity":2}`, p.ID), 200)
	w := request(t, h, "GET", "/api/payments/preview", alice, "", 200)
	var preview dto.Preview
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Total != 12000 || preview.Version == "" {
		t.Fatalf("wrong payment preview: %+v", preview)
	}
	body := fmt.Sprintf(`{"version":%q,"card_number":"4242424242424242","expiry":"12/39","cvc":"123"}`, preview.Version)
	w = request(t, h, "POST", "/api/payments", alice, body, 201)
	var paid dto.Order
	if err := json.Unmarshal(w.Body.Bytes(), &paid); err != nil {
		t.Fatal(err)
	}
	if paid.Total != 12000 || paid.Status != "paid" || !strings.HasPrefix(paid.Code, "CMD-") {
		t.Fatalf("wrong paid order: %+v", paid)
	}
	request(t, h, "POST", "/api/payments", alice, body, 409)
	request(t, h, "GET", "/api/orders/"+paid.Code, alice, "", 200)
	request(t, h, "GET", "/api/orders/"+paid.Code, bob, "", 404)
	w = request(t, h, "GET", "/api/cart", alice, "", 200)
	var cart dto.Cart
	if err := json.Unmarshal(w.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}
	if len(cart.Items) != 0 || cart.TotalTTCCents != 0 {
		t.Fatal("paid cart not cleared")
	}
	var stock int
	if err := db.QueryRow(`SELECT stock FROM products WHERE id=$1`, p.ID).Scan(&stock); err != nil {
		t.Fatal(err)
	}
	if stock != 8 {
		t.Fatalf("stock = %d, want 8", stock)
	}
	request(t, h, "PATCH", "/api/admin/orders/"+paid.Code+"/status", alice, `{"status":"shipping"}`, 403)
	request(t, h, "PATCH", "/api/admin/orders/"+paid.Code+"/status", admin, `{"status":"shipping"}`, 204)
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
