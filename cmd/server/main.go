package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	applicationauth "github.com/TheaCOLINOT/go-project/internal/application/auth"
	applicationcart "github.com/TheaCOLINOT/go-project/internal/application/cart"
	applicationorder "github.com/TheaCOLINOT/go-project/internal/application/order"
	applicationpayment "github.com/TheaCOLINOT/go-project/internal/application/payment"
	applicationproduct "github.com/TheaCOLINOT/go-project/internal/application/product"
	applicationuser "github.com/TheaCOLINOT/go-project/internal/application/user"
	"github.com/TheaCOLINOT/go-project/internal/config"
	deliveryhttp "github.com/TheaCOLINOT/go-project/internal/delivery/http"
	infrastructureemail "github.com/TheaCOLINOT/go-project/internal/infrastructure/email"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/persistence/postgres"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/security"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	settings, err := config.LoadDatabase()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	db, err := postgres.Connect(ctx, settings)
	cancel()
	if err != nil {
		return err
	}
	defer db.Close()

	users := postgres.NewUserRepository(db)
	tokens := postgres.NewAuthTokenRepository(db)
	emailSettings, err := config.LoadEmail()
	if err != nil {
		return err
	}
	confirmationSender := infrastructureemail.NewSMTPSender(
		emailSettings.Host,
		emailSettings.Port,
		emailSettings.Username,
		emailSettings.Password,
		emailSettings.From,
	)
	authService := applicationauth.New(users, tokens, passwordHasher{}, confirmationSender)
	userService := applicationuser.New(users)
	orders := postgres.NewOrderRepository(db)
	orderService := applicationorder.New(orders)
	paymentService := applicationpayment.New(postgres.NewPaymentRepository(db))

	server := &http.Server{
		Addr: config.HTTPAddress(),
		Handler: deliveryhttp.NewRouter(authService, userService,
			deliveryhttp.WithProducts(applicationproduct.New(postgres.NewProductRepository(db))),
			deliveryhttp.WithCart(applicationcart.New(postgres.NewCartRepository(db))),
			deliveryhttp.UserAdminRoutes(applicationuser.NewAdmin(users, security.HashPassword)),
			deliveryhttp.OrderRoutes(orderService),
			deliveryhttp.PaymentRoutes(paymentService),
			deliveryhttp.AdminOrderRoutes(applicationorder.NewAdmin(orders), userService),
		),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	log.Printf("HTTP server listening on %s", server.Addr)
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("HTTP server: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return fmt.Errorf("shut down HTTP server: %w", err)
	}
	if err := <-serverErrors; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("HTTP server: %w", err)
	}

	return nil
}

type passwordHasher struct{}

func (passwordHasher) Hash(password string) (string, error) {
	return security.HashPassword(password)
}

func (passwordHasher) Verify(encoded, password string) bool {
	return security.VerifyPassword(encoded, password)
}
