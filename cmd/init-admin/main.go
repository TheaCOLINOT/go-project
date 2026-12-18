package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"charm.land/huh/v2"
	"github.com/TheaCOLINOT/go-project/internal/application/auth"
	"github.com/TheaCOLINOT/go-project/internal/config"
	"github.com/TheaCOLINOT/go-project/internal/domain/user"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/persistence/postgres"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/security"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Compte administrateur créé.")
}

func run() error {
	settings, err := config.LoadDatabase()
	if err != nil {
		return err
	}
	var email, password, confirmation string
	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Adresse e-mail du premier administrateur").Value(&email),
		huh.NewInput().Title("Mot de passe (8 à 256 octets)").Value(&password).EchoMode(huh.EchoModePassword),
		huh.NewInput().Title("Confirmer le mot de passe").Value(&confirmation).EchoMode(huh.EchoModePassword),
	))
	if err := form.Run(); err != nil {
		return err
	}
	if password != confirmation {
		return errors.New("les mots de passe ne correspondent pas")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := postgres.Connect(ctx, settings)
	if err != nil {
		return err
	}
	defer db.Close()
	err = auth.InitAdmin(ctx, postgres.NewUserRepository(db), security.HashPassword, email, password)
	switch {
	case errors.Is(err, user.ErrEmailAlreadyExists):
		return errors.New("cette adresse appartient déjà à un compte")
	case errors.Is(err, auth.ErrInvalidEmail):
		return errors.New("adresse e-mail invalide")
	case errors.Is(err, auth.ErrInvalidPassword):
		return errors.New("le mot de passe doit contenir entre 8 et 256 octets")
	default:
		return err
	}
}
