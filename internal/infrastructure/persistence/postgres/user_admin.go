package postgres

import (
	"context"
	"database/sql"
	"errors"

	application "github.com/TheaCOLINOT/go-project/internal/application/user"
	domain "github.com/TheaCOLINOT/go-project/internal/domain/user"
	"github.com/jackc/pgx/v5/pgconn"
)

func lockedAccount(ctx context.Context, tx *sql.Tx, id string) (domain.User, error) {
	if _, err := tx.ExecContext(ctx, `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return domain.User{}, err
	}
	return scanUser(tx.QueryRowContext(ctx, `SELECT id,business_id,email,password_hash,role,is_confirmed,created_at FROM users WHERE id=$1 AND NOT is_deleted FOR UPDATE`, id))
}

func protectAdmin(ctx context.Context, tx *sql.Tx, actor string, account domain.User, removing bool) error {
	if !removing {
		return nil
	}
	if actor == account.ID {
		return domain.ErrProtectedAccount
	}
	if account.Role == domain.RoleAdmin && account.IsConfirmed {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE role='admin' AND is_confirmed AND NOT is_deleted`).Scan(&count); err != nil {
			return err
		}
		if count <= 1 {
			return domain.ErrProtectedAccount
		}
	}
	return nil
}

func (r *UserRepository) UpdateAccount(ctx context.Context, actor, id string, changes application.AccountChanges) (domain.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.User{}, err
	}
	defer tx.Rollback()
	account, err := lockedAccount(ctx, tx, id)
	if err != nil {
		return domain.User{}, err
	}
	removing := (changes.Role != nil && *changes.Role != domain.RoleAdmin) || (changes.IsConfirmed != nil && !*changes.IsConfirmed)
	if err := protectAdmin(ctx, tx, actor, account, removing); err != nil {
		return domain.User{}, err
	}
	account, err = scanUser(tx.QueryRowContext(ctx, `UPDATE users SET email=COALESCE($2,email),role=COALESCE($3,role),is_confirmed=COALESCE($4,is_confirmed) WHERE id=$1 RETURNING id,business_id,email,password_hash,role,is_confirmed,created_at`, id, changes.Email, changes.Role, changes.IsConfirmed))
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return domain.User{}, domain.ErrEmailAlreadyExists
		}
		return domain.User{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE auth_tokens SET used_at=now() WHERE user_id=$1 AND used_at IS NULL`, id); err != nil {
		return domain.User{}, err
	}
	return account, tx.Commit()
}

// DeleteAccount anonymizes credentials and removes the cart, preserving order references.
func (r *UserRepository) DeleteAccount(ctx context.Context, actor, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	account, err := lockedAccount(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := protectAdmin(ctx, tx, actor, account, true); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET email='deleted+'||id::text||'@invalid.example',password_hash='',role='customer',is_confirmed=false,is_deleted=true WHERE id=$1`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM auth_tokens WHERE user_id=$1`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM carts WHERE user_id=$1`, id); err != nil {
		return err
	}
	return tx.Commit()
}
