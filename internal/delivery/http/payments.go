package http

import (
	"net/http"

	payments "github.com/TheaCOLINOT/go-project/internal/application/payment"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/domain/payment"
	"github.com/TheaCOLINOT/go-project/internal/domain/user"
)

type paymentRoutes struct{ service *payments.Service }

func PaymentRoutes(service *payments.Service) Module { return paymentRoutes{service} }

func (h paymentRoutes) register(mux *http.ServeMux, auth authUseCases) {
	mux.Handle("GET /api/payments/preview", authenticated(auth, h.preview))
	mux.Handle("POST /api/payments", authenticated(auth, h.pay))
}

func (h paymentRoutes) preview(w http.ResponseWriter, r *http.Request, account user.User) {
	p, err := h.service.Preview(r.Context(), account.ID)
	if err != nil {
		writeOrderError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dto.Preview{CartCode: p.CartCode, Items: lines(p.Items), Total: p.Total, Version: p.Version})
}

func (h paymentRoutes) pay(w http.ResponseWriter, r *http.Request, account user.User) {
	var req dto.Payment
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "paiement invalide")
		return
	}
	o, err := h.service.Pay(r.Context(), account.ID, req.Version, payment.Card{Number: req.Number, Expiry: req.Expiry, CVC: req.CVC})
	if err != nil {
		writeOrderError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, summary(o))
}
