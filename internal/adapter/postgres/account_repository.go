package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/nongpal/Palge-Backend/internal/apperr"
	"github.com/nongpal/Palge-Backend/internal/domain"
)

// AccountRepository adalah implementasi Postgres untuk port.AccountRepository.
type AccountRepository struct {
	db *sql.DB
}

func NewAccountRepository(db *sql.DB) *AccountRepository {
	// TODO: validasi dependency jika diperlukan.
	if db == nil {
		panic("nil Database")
	}
	return &AccountRepository{db: db}
}

func (r *AccountRepository) Create(ctx context.Context, account *domain.Account) error {
	// TODO: INSERT account ke tabel accounts lalu isi field hasil RETURNING ke domain.Account.
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO accounts (user_id, balance, status)
		VALUES ($1,$2,$3)
		RETURNING id, user_id, balance, status, created_at, updated_at, version
		`, account.UserID, account.Balance, account.Status).Scan(
		&account.ID,
		&account.UserID,
		&account.Balance,
		&account.Status,
		&account.CreatedAt,
		&account.UpdatedAt,
		&account.Version,
	)
	if err != nil {
		return err
	}
	return nil
}

func (r *AccountRepository) GetByIDForUser(ctx context.Context, id, userID int64) (*domain.Account, error) {
	// TODO: SELECT account berdasarkan id + user_id (ownership check) dan map ke domain.Account.
	// TODO: kembalikan error domain yang sesuai saat record tidak ditemukan.
	var newAccount domain.Account
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, balance, status, created_at, updated_at, version FROM accounts
		WHERE id = $1 AND user_id = $2
		`, id, userID).Scan(
		&newAccount.ID,
		&newAccount.UserID,
		&newAccount.Balance,
		&newAccount.Status,
		&newAccount.CreatedAt,
		&newAccount.UpdatedAt,
		&newAccount.Version,
	)

	if err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, apperr.New(apperr.CodeRecordNotFound)
		default:
			return nil, err
		}
	}
	return &newAccount, nil
}

func (r *AccountRepository) ListByUserID(ctx context.Context, userID int64) (newListAccounts []*domain.Account, err error) {
	// TODO: SELECT semua account milik user dan map ke slice domain.Account.
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, balance, status, created_at, updated_at, version
		FROM accounts
		WHERE user_id = $1
		ORDER BY id ASC
		LIMIT 10
		`, userID)
	if err != nil {
		return nil, err
	}

	defer func() {
		if rows != nil {
			err = errors.Join(err, rows.Close())
		}
	}()

	for rows.Next() {
		var newAcc domain.Account

		err = rows.Scan(
			&newAcc.ID,
			&newAcc.UserID,
			&newAcc.Balance,
			&newAcc.Status,
			&newAcc.CreatedAt,
			&newAcc.UpdatedAt,
			&newAcc.Version,
		)

		if err != nil {
			return nil, err
		}

		newListAccounts = append(newListAccounts, &newAcc)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return newListAccounts, nil
}

func (r *AccountRepository) UpdateBalance(ctx context.Context, accountID, userID int64, amount int64) (*domain.Account, error) {
	return nil, nil
}