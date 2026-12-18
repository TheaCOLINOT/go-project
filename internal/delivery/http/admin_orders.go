package http

import (
	"net/http"

	orders "github.com/TheaCOLINOT/go-project/internal/application/order"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/domain/order"
	"github.com/TheaCOLINOT/go-project/internal/domain/user"
)

type adminRoutes struct {
	service *orders.AdminService
	users   userUseCases
}

func AdminOrderRoutes(service *orders.AdminService, users userUseCases) Module {
	return adminRoutes{service: service, users: users}
}

func (h adminRoutes) register(mux *http.ServeMux, auth authUseCases) {
	mux.Handle("GET /api/admin/orders", adminOnly(auth, h.list))
	mux.Handle("GET /api/admin/orders/{code}", adminOnly(auth, h.get))
	mux.Handle("GET /api/admin/orders/options", adminOnly(auth, h.options))
	mux.Handle("POST /api/admin/orders", adminOnly(auth, h.create))
	mux.Handle("PATCH /api/admin/orders/{code}/status", adminOnly(auth, h.changeStatus))
}

func (h adminRoutes) changeStatus(w http.ResponseWriter, r *http.Request, admin user.User) {
	var req dto.StatusUpdate
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "statut invalide")
		return
	}
	err := h.service.ChangeStatus(r.Context(), admin.ID, r.PathValue("code"), req.Status, req.Reason)
	if err != nil {
		writeOrderError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h adminRoutes) list(w http.ResponseWriter, r *http.Request, _ user.User) {
	result, err := h.service.List(r.Context())
	if err != nil {
		writeOrderError(w, err)
		return
	}
	writeOrders(w, result)
}

func (h adminRoutes) get(w http.ResponseWriter, r *http.Request, _ user.User) {
	result, err := h.service.Get(r.Context(), r.PathValue("code"))
	if err != nil {
		writeOrderError(w, err)
		return
	}
	writeDetails(w, result)
}

func (h adminRoutes) options(w http.ResponseWriter, r *http.Request, _ user.User) {
	products, err := h.service.AvailableProducts(r.Context())
	if err != nil {
		writeOrderError(w, err)
		return
	}
	result := dto.Options{Customers: []string{}, Products: make([]dto.ProductChoice, 0, len(products))}
	if r.URL.Query().Get("products_only") != "true" {
		customers, err := h.users.List(r.Context(), user.RoleCustomer)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		for _, customer := range customers {
			result.Customers = append(result.Customers, customer.Email)
		}
	}
	for _, p := range products {
		result.Products = append(result.Products, dto.ProductChoice{Code: p.Code, Name: p.Name, Price: p.PriceTTC, Stock: p.Stock})
	}
	writeJSON(w, http.StatusOK, result)
}

func (h adminRoutes) create(w http.ResponseWriter, r *http.Request, admin user.User) {
	var req dto.CreateOrder
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, 400, "commande invalide")
		return
	}
	items := make([]order.Selection, len(req.Items))
	for i, item := range req.Items {
		items[i] = order.Selection{Code: item.Code, Quantity: item.Quantity}
	}
	o, err := h.service.Create(r.Context(), admin.ID, req.Email, items)
	if err != nil {
		writeOrderError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, summary(o))
}
