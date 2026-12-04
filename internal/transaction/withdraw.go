package transaction

import (
	"context"
	"database/sql"
	"errors"

	"github.com/nongpal/Palge-Backend/internal/apperr"
)

func (m *Model) Withdraw(ctx context.Context, id, userID, amount int64) (*Account, error) {
	if amount <= 0 {
		return nil, apperr.Field(
			apperr.CodeValidationFailed,
			"amount", "must be greater than 0",
		)
	}

	query := `
	UPDATE accounts
	SET balance = balance - $1,
		updated_at = NOW(),
		version = version + 1
	WHERE id = $2 AND user_id = $3
	RETURNING id, user_id,  balance, updated_at, version
	`

	var account Account
	err := m.execInTx(ctx, func(tx *sql.Tx) error {
		var balance int64

		err := tx.QueryRowContext(ctx, `
			SELECT balance
			FROM accounts
			WHERE id = $1 AND user_id = $2
			FOR UPDATE
		`, id, userID).Scan(&balance)

		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return apperr.New(apperr.CodeRecordNotFound)
			}

			return err
		}

		if balance < amount {
			return apperr.New(apperr.CodeInsufficientBalance)
		}

		return tx.QueryRowContext(ctx, query, amount, id, userID).Scan(
			&account.ID,
			&account.UserID,
			&account.Balance,
			&account.UpdatedAt,
			&account.Version,
		)

	})

	if err != nil {
		return nil, err
	}

	return &account, nil
}
