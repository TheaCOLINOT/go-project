package dto

type User struct {
	ID          string `json:"id"`
	BusinessID  string `json:"business_id"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	IsConfirmed bool   `json:"is_confirmed"`
}
