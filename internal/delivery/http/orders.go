package http

import (
	"errors"
	"net/http"

	orders "github.com/TheaCOLINOT/go-project/internal/application/order"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/middleware"
	"github.com/TheaCOLINOT/go-project/internal/domain/order"
	"github.com/TheaCOLINOT/go-project/internal/domain/payment"
	"github.com/TheaCOLINOT/go-project/internal/domain/user"
)

type orderRoutes struct{ service *orders.Service }

func OrderRoutes(service *orders.Service) Module {
	return orderRoutes{service}
}

type accountHandler func(http.ResponseWriter, *http.Request, user.User)

func authenticated(auth authUseCases, handle accountHandler) http.Handler {
	return middleware.RequireAuth(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		account, ok := middleware.UserFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		handle(w, r, account)
	}))
}

func (h orderRoutes) register(mux *http.ServeMux, auth authUseCases) {
	mux.Handle("GET /api/orders", authenticated(auth, h.list))
	mux.Handle("GET /api/orders/{code}", authenticated(auth, h.get))
}

func (h orderRoutes) list(w http.ResponseWriter, r *http.Request, account user.User) {
	result, err := h.service.List(r.Context(), account.ID)
	if err != nil {
		writeOrderError(w, err)
		return
	}
	writeOrders(w, result)
}

func (h orderRoutes) get(w http.ResponseWriter, r *http.Request, account user.User) {
	result, err := h.service.Get(r.Context(), account.ID, r.PathValue("code"))
	if err != nil {
		writeOrderError(w, err)
		return
	}
	writeDetails(w, result)
}

func writeOrderError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, order.ErrTransition):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, order.ErrReason):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, order.ErrCustomer):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, order.ErrSelection):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, order.ErrInvalidAmount), errors.Is(err, payment.ErrCard):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, order.ErrEmpty), errors.Is(err, order.ErrUnavailable), errors.Is(err, payment.ErrCartChanged):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, order.ErrNotFound):
		writeError(w, http.StatusNotFound, order.ErrNotFound.Error())
	default:
		writeServiceError(w, err)
	}
}

func summary(o order.Order) dto.Order {
	return dto.Order{Code: o.BusinessID, Email: o.CustomerEmail, Status: o.Status,
		Total: o.TotalTTCCents, CreatedAt: o.CreatedAt, Reason: o.CancellationReason}
}

func lines(items []order.OrderItem) []dto.Line {
	result := make([]dto.Line, 0, len(items))
	for _, i := range items {
		result = append(result, dto.Line{Name: i.ProductNameSnapshot, Quantity: i.Quantity,
			PriceHT: i.UnitPriceHTCents, VAT: i.VATRateBasisPoints, PriceTTC: i.UnitPriceTTCCents})
	}
	return result
}

func writeOrders(w http.ResponseWriter, orders []order.Order) {
	result := make([]dto.Order, 0, len(orders))
	for _, o := range orders {
		result = append(result, summary(o))
	}
	writeJSON(w, http.StatusOK, result)
}

func writeDetails(w http.ResponseWriter, d order.Details) {
	result := dto.OrderDetails{Order: summary(d.Order), Items: lines(d.Items), History: make([]dto.Change, 0, len(d.History))}
	for _, c := range d.History {
		result.History = append(result.History, dto.Change{Status: c.NewStatus, Reason: c.Reason, At: c.ChangedAt})
	}
	writeJSON(w, http.StatusOK, result)
}
