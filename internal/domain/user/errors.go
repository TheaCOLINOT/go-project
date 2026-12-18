package user

import "errors"

var (
	ErrNotFound           = errors.New("user not found")
	ErrEmailAlreadyExists = errors.New("email already exists")
	ErrInvalidRole        = errors.New("invalid user role")
	ErrAdminExists        = errors.New("un administrateur existe déjà")
	ErrInvalidInput       = errors.New("invalid user input")
	ErrProtectedAccount   = errors.New("cannot delete your own account, demote yourself or remove the last administrator")
)
