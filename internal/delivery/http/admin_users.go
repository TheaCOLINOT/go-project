package http

import (
	"net/http"

	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
)

func listUsers(users userUseCases) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accounts, err := users.List(r.Context(), r.URL.Query().Get("role"))
		if err != nil {
			writeServiceError(w, err)
			return
		}
		result := make([]dto.User, 0, len(accounts))
		for _, account := range accounts {
			result = append(result, toUserResponse(account))
		}
		writeJSON(w, http.StatusOK, result)
	}
}
