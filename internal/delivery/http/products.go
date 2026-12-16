package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/middleware"
	"github.com/TheaCOLINOT/go-project/internal/domain/product"
)

// RouterOption registers an independently assembled application module.
type RouterOption func(*http.ServeMux, authUseCases)

type productUseCases interface {
	Create(context.Context, product.Product) (product.Product, error)
	FindByID(context.Context, string) (product.Product, error)
	List(context.Context, product.Filter) ([]product.Product, error)
	Categories(context.Context) ([]product.Category, error)
}

func requireAdmin(auth authUseCases, next http.HandlerFunc) http.Handler {
	return middleware.RequireAuth(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		account, ok := middleware.UserFromContext(r.Context())
		if !ok || account.Role != "admin" {
			writeError(w, http.StatusForbidden, "administrator role required")
			return
		}
		next(w, r)
	}))
}

func productDTO(p product.Product) (dto.Product, error) {
	ttc, err := p.PriceTTC()
	return dto.Product{ID: p.ID, BusinessID: p.BusinessID, CategoryID: p.CategoryID, Name: p.Name, Description: p.Description, PriceHTCents: p.PriceHTCents, VATRateBasisPoints: p.VATRateBasisPoints, PriceTTCCents: ttc, Stock: p.Stock, IsActive: p.IsActive}, err
}

func writeProductError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, product.ErrInvalidProduct), errors.Is(err, product.ErrPriceOverflow):
		writeError(w, 400, err.Error())
	case errors.Is(err, product.ErrNotFound):
		writeError(w, 404, "product not found")
	case errors.Is(err, product.ErrCategoryNotFound):
		writeError(w, 404, "category not found")
	default:
		writeError(w, 500, "internal server error")
	}
}

// WithProducts registers public catalogue and authenticated product creation.
func WithProducts(service productUseCases) RouterOption {
	return func(mux *http.ServeMux, auth authUseCases) {
		mux.Handle("POST /api/admin/products", requireAdmin(auth, func(w http.ResponseWriter, r *http.Request) {
			var input dto.CreateProduct
			if err := decodeJSON(w, r, &input); err != nil || input.PriceHTCents == nil || input.VATRateBasisPoints == nil || input.Stock == nil {
				writeError(w, 400, "invalid product body: name, category_id, price_ht_cents, vat_rate_basis_points and stock are required")
				return
			}
			p, err := service.Create(r.Context(), product.Product{CategoryID: input.CategoryID, Name: input.Name, Description: input.Description, PriceHTCents: *input.PriceHTCents, VATRateBasisPoints: *input.VATRateBasisPoints, Stock: *input.Stock})
			if err != nil {
				writeProductError(w, err)
				return
			}
			result, err := productDTO(p)
			if err != nil {
				writeProductError(w, err)
				return
			}
			writeJSON(w, 201, result)
		}))
		mux.HandleFunc("GET /api/products", func(w http.ResponseWriter, r *http.Request) {
			filter, err := parseProductFilter(r)
			if err != nil {
				writeProductError(w, err)
				return
			}
			products, err := service.List(r.Context(), filter)
			if err != nil {
				writeProductError(w, err)
				return
			}
			items := []dto.Product{}
			for _, p := range products {
				item, err := productDTO(p)
				if err != nil {
					writeProductError(w, err)
					return
				}
				items = append(items, item)
			}
			writeJSON(w, 200, struct {
				Items []dto.Product `json:"items"`
			}{items})
		})
		mux.HandleFunc("GET /api/products/{id}", func(w http.ResponseWriter, r *http.Request) {
			p, err := service.FindByID(r.Context(), r.PathValue("id"))
			if err != nil {
				writeProductError(w, err)
				return
			}
			result, err := productDTO(p)
			if err != nil {
				writeProductError(w, err)
				return
			}
			writeJSON(w, 200, result)
		})
		mux.HandleFunc("GET /api/categories", func(w http.ResponseWriter, r *http.Request) {
			categories, err := service.Categories(r.Context())
			if err != nil {
				writeProductError(w, err)
				return
			}
			items := []dto.Category{}
			for _, c := range categories {
				items = append(items, dto.Category{ID: c.ID, Name: c.Name, Description: c.Description})
			}
			writeJSON(w, 200, struct {
				Items []dto.Category `json:"items"`
			}{items})
		})
	}
}

func parseProductFilter(r *http.Request) (product.Filter, error) {
	q := r.URL.Query()
	f := product.Filter{Name: q.Get("name"), Description: q.Get("description"), CategoryID: q.Get("category_id")}
	fields := map[string]**int64{"min_price_ht_cents": &f.MinHT, "max_price_ht_cents": &f.MaxHT, "min_price_ttc_cents": &f.MinTTC, "max_price_ttc_cents": &f.MaxTTC}
	for key, values := range q {
		if len(values) != 1 {
			return f, product.ErrInvalidProduct
		}
		if destination, ok := fields[key]; ok {
			n, err := strconv.ParseInt(values[0], 10, 64)
			if err != nil {
				return f, product.ErrInvalidProduct
			}
			*destination = &n
		} else if key != "name" && key != "description" && key != "category_id" {
			return f, product.ErrInvalidProduct
		}
	}
	return f, f.Validate()
}
