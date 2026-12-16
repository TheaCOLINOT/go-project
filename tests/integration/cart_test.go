package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sync"
	"testing"

	applicationcart "github.com/TheaCOLINOT/go-project/internal/application/cart"
	delivery "github.com/TheaCOLINOT/go-project/internal/delivery/http"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	domaincart "github.com/TheaCOLINOT/go-project/internal/domain/cart"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/persistence/postgres"
)

func TestCart(t *testing.T) {
	db := database(t)
	repo := postgres.NewCartRepository(db)
	h := router(db, delivery.WithCart(applicationcart.New(repo)))
	admin := account(t, h, db, "admin@example.com", "admin")
	alice := account(t, h, db, "alice@example.com", "customer")
	bob := account(t, h, db, "bob@example.com", "customer")
	p := createProduct(t, h, admin, "Clavier", 5000, 2000, 100)
	request(t, h, "GET", "/api/cart", "", "", 401)
	w := request(t, h, "GET", "/api/cart", alice, "", 200)
	var view dto.Cart
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.ID != nil || len(view.Items) != 0 || view.TotalTTCCents != 0 {
		t.Fatal("expected virtual empty cart")
	}
	add := fmt.Sprintf(`{"product_id":%q,"quantity":2}`, p.ID)
	request(t, h, "POST", "/api/cart/items", alice, add, 200)
	w = request(t, h, "POST", "/api/cart/items", alice, add, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Items) != 1 || view.Items[0].Quantity != 4 || view.TotalTTCCents != 24000 {
		t.Fatalf("wrong cart: %s", w.Body.String())
	}
	line := view.Items[0].ID
	if view.BusinessID == nil || !regexp.MustCompile(`^BSK-[A-Z0-9]{6}$`).MatchString(*view.BusinessID) {
		t.Fatal("unexpected cart code")
	}
	request(t, h, "PATCH", "/api/cart/items/"+line, bob, `{"quantity":1}`, 404)
	request(t, h, "DELETE", "/api/cart/items/"+line, bob, "", 404)
	request(t, h, "POST", "/api/cart/items", alice, fmt.Sprintf(`{"product_id":%q,"quantity":0}`, p.ID), 400)
	request(t, h, "POST", "/api/cart/items", alice, fmt.Sprintf(`{"product_id":%q,"quantity":1,"user_id":"other"}`, p.ID), 400)
	request(t, h, "POST", "/api/cart/items", alice, fmt.Sprintf(`{"product_id":%q,"quantity":101}`, p.ID), 409)
	request(t, h, "PATCH", "/api/cart/items/"+line, alice, `{"quantity":-1}`, 400)
	w = request(t, h, "PATCH", "/api/cart/items/"+line, alice, `{"quantity":3}`, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Items[0].Quantity != 3 || view.TotalTTCCents != 18000 {
		t.Fatal(w.Body.String())
	}
	if _, err := db.Exec(`UPDATE products SET price_ht_cents=1000,is_active=false WHERE id=$1`, p.ID); err != nil {
		t.Fatal(err)
	}
	w = request(t, h, "GET", "/api/cart", alice, "", 200)
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.TotalTTCCents != 3600 || view.Items[0].IsActive {
		t.Fatal("prices/availability must be current")
	}
	request(t, h, "POST", "/api/cart/items", alice, add, 409)
	request(t, h, "DELETE", "/api/cart/items/"+line, alice, "", 204)
	request(t, h, "DELETE", "/api/cart/items/"+line, alice, "", 404)
	huge := createProduct(t, h, admin, "Huge", math.MaxInt64, 0, 10)
	request(t, h, "POST", "/api/cart/items", alice, fmt.Sprintf(`{"product_id":%q,"quantity":2}`, huge.ID), 400)
	w = request(t, h, "GET", "/api/cart", alice, "", 200)
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Items) != 0 {
		t.Fatal("failed addition must roll back")
	}

	concurrent := createProduct(t, h, admin, "Concurrent", 100, 0, 100)
	var owner string
	if err := db.QueryRow(`SELECT id FROM users WHERE email='alice@example.com'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := repo.Add(context.Background(), owner, concurrent.ID, 1)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	v, err := repo.Get(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) != 1 || v.Items[0].Quantity != 8 || v.TotalTTCCents != 800 {
		t.Fatalf("lost concurrent update: %+v", v)
	}

	// Verify P3's transaction hooks independently, without implementing payment.
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	locked, err := repo.LockForCheckout(context.Background(), tx, owner)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if locked.TotalTTCCents != 800 {
		tx.Rollback()
		t.Fatal("checkout total mismatch")
	}
	if err := repo.ClearInTransaction(context.Background(), tx, owner); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	v, err = repo.Get(context.Background(), owner)
	if err != nil || len(v.Items) != 1 {
		t.Fatalf("rollback lost cart: %+v %v", v, err)
	}
	if _, err := db.Exec(`UPDATE products SET stock=1 WHERE id=$1`, concurrent.ID); err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.LockForCheckout(context.Background(), tx, owner)
	tx.Rollback()
	if !errors.Is(err, domaincart.ErrStock) {
		t.Fatalf("checkout should revalidate stock: %v", err)
	}
}
