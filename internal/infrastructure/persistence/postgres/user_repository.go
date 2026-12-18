package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	domainuser "github.com/TheaCOLINOT/go-project/internal/domain/user"
	"github.com/jackc/pgx/v5/pgconn"
)

// UserRepository persists users in PostgreSQL.
type UserRepository struct {
	db *sql.DB
}

// NewUserRepository creates a PostgreSQL-backed user repository.
func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// Create inserts a user and returns its database-generated fields.
func (r *UserRepository) Create(ctx context.Context, account domainuser.User) (domainuser.User, error) {
	return insertUser(ctx, r.db, account)
}

type userInserter interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func insertUser(ctx context.Context, db userInserter, account domainuser.User) (domainuser.User, error) {
	err := db.QueryRowContext(ctx, `
		INSERT INTO users (business_id, email, password_hash, role, is_confirmed)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, business_id, email, password_hash, role, is_confirmed, created_at`,
		account.BusinessID, account.Email, account.PasswordHash, account.Role, account.IsConfirmed,
	).Scan(
		&account.ID, &account.BusinessID, &account.Email, &account.PasswordHash,
		&account.Role, &account.IsConfirmed, &account.CreatedAt,
	)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) &&
			postgresError.Code == "23505" &&
			postgresError.ConstraintName == "users_email_lower_unique" {
			return domainuser.User{}, domainuser.ErrEmailAlreadyExists
		}
		return domainuser.User{}, fmt.Errorf("insert user: %w", err)
	}
	return account, nil
}

func (r *UserRepository) CreateFirstAdmin(ctx context.Context, account domainuser.User) error {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return fmt.Errorf("lock users: %w", err)
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE role=$1)", domainuser.RoleAdmin).Scan(&exists); err != nil {
		return fmt.Errorf("check first admin: %w", err)
	}
	if exists {
		return domainuser.ErrAdminExists
	}
	if _, err := insertUser(ctx, tx, account); err != nil {
		return err
	}
	return tx.Commit()
}

// FindByID returns the user with the given ID.
func (r *UserRepository) FindByID(ctx context.Context, id string) (domainuser.User, error) {
	account, err := scanUser(r.db.QueryRowContext(ctx, `
		SELECT id, business_id, email, password_hash, role, is_confirmed, created_at
		FROM users WHERE id = $1 AND NOT is_deleted`, id))
	if err != nil {
		return domainuser.User{}, fmt.Errorf("find user by ID: %w", err)
	}
	return account, nil
}

// FindByEmail returns the user with the given email address, ignoring case.
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (domainuser.User, error) {
	account, err := scanUser(r.db.QueryRowContext(ctx, `
		SELECT id, business_id, email, password_hash, role, is_confirmed, created_at
		FROM users WHERE lower(email) = lower($1) AND NOT is_deleted`, email))
	if err != nil {
		return domainuser.User{}, fmt.Errorf("find user by email: %w", err)
	}
	return account, nil
}

func (r *UserRepository) List(ctx context.Context, role string) ([]domainuser.User, error) {
	rows, err := r.db.QueryContext(ctx, `
        SELECT id, business_id, email, role, is_confirmed, created_at
        FROM users WHERE NOT is_deleted AND ($1::text = '' OR role = $1)
        ORDER BY lower(email), id`, role)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()
	var accounts []domainuser.User
	for rows.Next() {
		var u domainuser.User
		if err := rows.Scan(&u.ID, &u.BusinessID, &u.Email, &u.Role, &u.IsConfirmed, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		accounts = append(accounts, u)
	}
	return accounts, rows.Err()
}

// Confirm marks the specified account as confirmed.
func (r *UserRepository) Confirm(ctx context.Context, id string) (domainuser.User, error) {
	account, err := scanUser(r.db.QueryRowContext(ctx, `
		UPDATE users
		SET is_confirmed = true
		WHERE id = $1 AND NOT is_deleted
		RETURNING id, business_id, email, password_hash, role, is_confirmed, created_at`, id))
	if err != nil {
		return domainuser.User{}, fmt.Errorf("confirm user: %w", err)
	}
	return account, nil
}

// UpdatePassword replaces the password hash for the specified account.
func (r *UserRepository) UpdatePassword(ctx context.Context, id, passwordHash string) (domainuser.User, error) {
	account, err := scanUser(r.db.QueryRowContext(ctx, `
		UPDATE users
		SET password_hash = $2
		WHERE id = $1 AND NOT is_deleted
		RETURNING id, business_id, email, password_hash, role, is_confirmed, created_at`, id, passwordHash))
	if err != nil {
		return domainuser.User{}, fmt.Errorf("update user password: %w", err)
	}
	return account, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (domainuser.User, error) {
	var account domainuser.User
	err := row.Scan(
		&account.ID, &account.BusinessID, &account.Email, &account.PasswordHash,
		&account.Role, &account.IsConfirmed, &account.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domainuser.User{}, domainuser.ErrNotFound
	}
	if err != nil {
		return domainuser.User{}, err
	}
	return account, nil
}
