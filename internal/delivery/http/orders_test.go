package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orders "github.com/TheaCOLINOT/go-project/internal/application/order"
	"github.com/TheaCOLINOT/go-project/internal/domain/order"
	"github.com/TheaCOLINOT/go-project/internal/domain/user"
)

type customerOrders struct{}

func (customerOrders) List(_ context.Context, id string) ([]order.Order, error) {
	if id != "client" {
		return nil, order.ErrNotFound
	}
	return nil, nil
}

func (customerOrders) Get(_ context.Context, id, code string) (order.Details, error) {
	if id != "client" || code != "CMD-ABC123" {
		return order.Details{}, order.ErrNotFound
	}
	return order.Details{Order: order.Order{BusinessID: code, Status: "paid"},
		Items: []order.OrderItem{{ProductNameSnapshot: "Clavier", Quantity: 2}}}, nil
}

func TestCustomerOrders(t *testing.T) {
	auth := &routeAuthStub{account: user.User{ID: "client"}}
	router := NewRouter(auth, nil, OrderRoutes(orders.New(customerOrders{})))
	for _, tc := range []struct {
		path, token string
		status      int
		want        string
	}{
		{"/api/orders", "", 401, ""},
		{"/api/orders?user_id=other", "valid-token", 200, "[]"},
		{"/api/orders/CMD-ABC123", "valid-token", 200, "Clavier"},
		{"/api/orders/CMD-OTHER1", "valid-token", 404, ""},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
}
