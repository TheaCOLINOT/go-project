package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/middleware"
	"github.com/TheaCOLINOT/go-project/internal/domain/cart"
)

type cartUseCases interface {
	Get(context.Context, string) (cart.View, error)
	Add(context.Context, string, string, int) (cart.View, error)
	Set(context.Context, string, string, int) (cart.View, error)
	Delete(context.Context, string, string) error
}

func cartDTO(v cart.View) dto.Cart {
	result := dto.Cart{Items: []dto.CartLine{}, TotalTTCCents: v.TotalTTCCents}
	if v.ID != "" {
		result.ID = &v.ID
		result.BusinessID = &v.BusinessID
	}
	for _, l := range v.Items {
		result.Items = append(result.Items, dto.CartLine{ID: l.ID, ProductID: l.ProductID, ProductBusinessID: l.Product.BusinessID, Name: l.Product.Name, Quantity: l.Quantity, UnitPriceHTCents: l.Product.PriceHTCents, VATRateBasisPoints: l.Product.VATRateBasisPoints, UnitPriceTTCCents: l.UnitPriceTTCCents, SubtotalTTCCents: l.SubtotalTTCCents, IsActive: l.Product.IsActive, Stock: l.Product.Stock})
	}
	return result
}

func writeCartError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, cart.ErrInvalid), errors.Is(err, cart.ErrAmountOverflow):
		writeError(w, 400, err.Error())
	case errors.Is(err, cart.ErrNotFound):
		writeError(w, 404, "cart item not found")
	case errors.Is(err, cart.ErrUnavailable), errors.Is(err, cart.ErrStock):
		writeError(w, 409, err.Error())
	default:
		writeProductError(w, err)
	}
}

// WithCart registers owner-scoped cart routes using the existing auth middleware.
func WithCart(service cartUseCases) RouterOption {
	return func(mux *http.ServeMux, auth authUseCases) {
		protected := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, middleware.RequireAuth(auth, h)) }
		protected("GET /api/cart", func(w http.ResponseWriter, r *http.Request) {
			user, _ := middleware.UserFromContext(r.Context())
			v, err := service.Get(r.Context(), user.ID)
			if err != nil {
				writeCartError(w, err)
				return
			}
			writeJSON(w, 200, cartDTO(v))
		})
		protected("POST /api/cart/items", func(w http.ResponseWriter, r *http.Request) {
			var input struct {
				ProductID string `json:"product_id"`
				Quantity  int    `json:"quantity"`
			}
			if err := decodeJSON(w, r, &input); err != nil {
				writeError(w, 400, "invalid cart item body")
				return
			}
			user, _ := middleware.UserFromContext(r.Context())
			v, err := service.Add(r.Context(), user.ID, input.ProductID, input.Quantity)
			if err != nil {
				writeCartError(w, err)
				return
			}
			writeJSON(w, 200, cartDTO(v))
		})
		protected("PATCH /api/cart/items/{id}", func(w http.ResponseWriter, r *http.Request) {
			var input struct {
				Quantity int `json:"quantity"`
			}
			if err := decodeJSON(w, r, &input); err != nil {
				writeError(w, 400, "invalid quantity body")
				return
			}
			user, _ := middleware.UserFromContext(r.Context())
			v, err := service.Set(r.Context(), user.ID, r.PathValue("id"), input.Quantity)
			if err != nil {
				writeCartError(w, err)
				return
			}
			writeJSON(w, 200, cartDTO(v))
		})
		protected("DELETE /api/cart/items/{id}", func(w http.ResponseWriter, r *http.Request) {
			user, _ := middleware.UserFromContext(r.Context())
			if err := service.Delete(r.Context(), user.ID, r.PathValue("id")); err != nil {
				writeCartError(w, err)
				return
			}
			w.WriteHeader(204)
		})
	}
}
