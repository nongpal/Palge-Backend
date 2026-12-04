package account

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/nongpal/Palge-Backend/internal/apperr"
	"github.com/nongpal/Palge-Backend/internal/validator"
)

type Account struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Balance   int64     `json:"balance"`
	Status    string    `json:"-"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
	Version   int       `json:"-"`
}

type Model struct {
	DB *sql.DB
}

func ValidateAccount(v *validator.Validator, account *Account) {
	//v.Check(strings.TrimSpace(account.Owner) != "", "owner", "must be provided")
	v.Check(account.Balance >= 0, "balance", "must not be negative")
}

func ValidateAmount(v *validator.Validator, amount int64) {
	v.Check(amount > 0, "amount", "must be greater than 0")
}

func (m *Model) execInTx(ctx context.Context, fn func(tx *sql.Tx) error) (err error) {
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			err = errors.Join(err, rbErr)
		}
	}()

	if err = fn(tx); err != nil {
		return err
	}

	return tx.Commit()
}

func (m *Model) Insert(ctx context.Context, account *Account) error {
	query := `
	INSERT INTO accounts (user_id, balance)
	VALUES ($1, $2)
	RETURNING id, user_id, balance, status, created_at, updated_at, version
	`

	return m.DB.QueryRowContext(
		ctx,
		query,
		account.UserID,
		account.Balance,
	).Scan(
		&account.ID,
		&account.UserID,
		&account.Balance,
		&account.Status,
		&account.CreatedAt,
		&account.UpdatedAt,
		&account.Version,
	)
}

func (m *Model) Get(ctx context.Context, id, user_id int64) (*Account, error) {
	if id <= 0 || user_id <= 0 {
		return nil, apperr.New(apperr.CodeRecordNotFound)
	}
	query := `
		SELECT id, user_id, balance, status, created_at, updated_at, version
		FROM accounts
		WHERE id = $1 AND user_id = $2
	`

	account := &Account{}

	err := m.DB.QueryRowContext(ctx, query, id, user_id).Scan(
		&account.ID,
		&account.UserID,
		&account.Balance,
		&account.Status,
		&account.CreatedAt,
		&account.UpdatedAt,
		&account.Version,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.New(apperr.CodeRecordNotFound)
		}
		return nil, err
	}

	return account, nil
}

func (a *Model) GetAllByUserID(ctx context.Context, user_id int64) ([]*Account, error) {
	query := `
	SELECT id, user_id, balance
	FROM accounts
	WHERE user_id = $1
	ORDER BY id ASC
	`

	rows, err := a.DB.QueryContext(ctx, query, user_id)
	if err != nil {
		return nil, err
	}

	defer func() {
		if rows != nil {
			err = errors.Join(err, rows.Close())
		}
	}()

	var accounts []*Account

	for rows.Next() {
		var account Account

		err = rows.Scan(
			&account.ID, &account.UserID, &account.Balance,
		)

		if err != nil {
			return nil, err
		}

		accounts = append(accounts, &account)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return accounts, nil
}