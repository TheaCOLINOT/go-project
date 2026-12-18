package http

import (
	"net/http"

	application "github.com/TheaCOLINOT/go-project/internal/application/user"
	domain "github.com/TheaCOLINOT/go-project/internal/domain/user"
)

type userAdminRoutes struct{ service *application.AdminService }

// UserAdminRoutes exposes account management behind the shared administrator guard.
func UserAdminRoutes(service *application.AdminService) Module { return userAdminRoutes{service} }
func (h userAdminRoutes) register(mux *http.ServeMux, auth authUseCases) {
	mux.Handle("GET /api/admin/users/{id}", adminOnly(auth, func(w http.ResponseWriter, r *http.Request, _ domain.User) {
		u, err := h.service.Get(r.Context(), r.PathValue("id"))
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, 200, toUserResponse(u))
	}))
	mux.Handle("POST /api/admin/users", adminOnly(auth, func(w http.ResponseWriter, r *http.Request, _ domain.User) {
		var input struct {
			Email     string `json:"email"`
			Password  string `json:"password"`
			Role      string `json:"role"`
			Confirmed bool   `json:"is_confirmed"`
		}
		if decodeJSON(w, r, &input) != nil {
			writeError(w, 400, "invalid user body")
			return
		}
		u, err := h.service.Create(r.Context(), input.Email, input.Password, input.Role, input.Confirmed)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, 201, toUserResponse(u))
	}))
	mux.Handle("PATCH /api/admin/users/{id}", adminOnly(auth, func(w http.ResponseWriter, r *http.Request, actor domain.User) {
		var input struct {
			Email     *string `json:"email"`
			Role      *string `json:"role"`
			Confirmed *bool   `json:"is_confirmed"`
		}
		if decodeJSON(w, r, &input) != nil {
			writeError(w, 400, "invalid user body")
			return
		}
		u, err := h.service.Update(r.Context(), actor.ID, r.PathValue("id"), application.AccountChanges{Email: input.Email, Role: input.Role, IsConfirmed: input.Confirmed})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, 200, toUserResponse(u))
	}))
	mux.Handle("POST /api/admin/users/{id}/confirm", adminOnly(auth, func(w http.ResponseWriter, r *http.Request, actor domain.User) {
		yes := true
		u, err := h.service.Update(r.Context(), actor.ID, r.PathValue("id"), application.AccountChanges{IsConfirmed: &yes})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, 200, toUserResponse(u))
	}))
	mux.Handle("DELETE /api/admin/users/{id}", adminOnly(auth, func(w http.ResponseWriter, r *http.Request, actor domain.User) {
		if err := h.service.Delete(r.Context(), actor.ID, r.PathValue("id")); err != nil {
			writeServiceError(w, err)
			return
		}
		w.WriteHeader(204)
	}))
}
