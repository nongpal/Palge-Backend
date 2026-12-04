package transaction

import (
	"context"
	"database/sql"
	"errors"

	"github.com/nongpal/Palge-Backend/internal/apperr"
)

func (m *Model) Deposit(ctx context.Context, id, user_id, amount int64) (*Account, error) {
	if amount <= 0 {
		return nil, apperr.Field(
			apperr.CodeValidationFailed,
			"amount", "must be greater than 0",
		)
	}

	query := `
	UPDATE accounts
	SET balance = balance + $1,
		updated_at = NOW(),
		version = version + 1
	WHERE id = $2 AND user_id = $3
	RETURNING id, user_id,  balance, updated_at, version
	`

	account := &Account{}

	err := m.DB.QueryRowContext(ctx, query, amount, id, user_id).Scan(
		&account.ID,
		&account.UserID,
		&account.Balance,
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
