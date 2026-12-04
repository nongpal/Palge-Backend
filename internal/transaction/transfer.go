package transaction

import (
	"context"
	"database/sql"
	"errors"

	"github.com/nongpal/Palge-Backend/internal/apperr"
)

func (m *Model) Transfer(ctx context.Context, userID, from, to, amount int64) (*Account, *Account, error) {
	if amount <= 0 {
		return nil, nil, apperr.Field(
			apperr.CodeValidationFailed,
			"amount", "must be greater than 0",
		)
	}

	if from == to {
		return nil, nil, apperr.New(apperr.CodeSameAccountTransfer)
	}
	var sender, receiver Account
	err := m.execInTx(ctx, func(tx *sql.Tx) (err error) {
		firstID, secondID := from, to
		if from > to {
			firstID, secondID = to, from
		}

		queryLock := `
		SELECT id, user_id, balance
		FROM accounts
		WHERE id in ($1, $2)
		ORDER BY id
		FOR UPDATE
		`
		rows, err := tx.QueryContext(ctx, queryLock, firstID, secondID)
		if err != nil {
			return err
		}

		defer func() {
			if rows != nil {
				err = errors.Join(
					err,
					rows.Close(),
				)
			}
		}()

		accounts := make(map[int64]*Account)
		for rows.Next() {
			var acc Account
			if err := rows.Scan(
				&acc.ID,
				&acc.UserID,
				&acc.Balance,
			); err != nil {
				return err
			}
			accounts[acc.ID] = &acc
		}

		if err := rows.Err(); err != nil {
			return err
		}

		if err := rows.Close(); err != nil {
			return err
		}

		accFrom, existFrom := accounts[from]
		_, existTo := accounts[to]

		if !existFrom || !existTo {
			return apperr.New(apperr.CodeRecordNotFound)
		}

		if accFrom.UserID != userID {
			return apperr.New(apperr.CodePermissionDenied)
		}

		if accFrom.Balance < amount {
			return apperr.New(apperr.CodeInsufficientBalance)
		}

		debitQuery := `
			UPDATE accounts
			SET balance = balance - $1,
				updated_at = NOW(),
				version = version + 1
			WHERE id = $2
			RETURNING id,  user_id, balance, updated_at, version
		`
		if err := tx.QueryRowContext(ctx, debitQuery, amount, from).Scan(
			&sender.ID,
			&sender.UserID,
			&sender.Balance,
			&sender.UpdatedAt,
			&sender.Version,
		); err != nil {
			return err
		}

		creditQuery := `
			UPDATE accounts
			SET balance = balance + $1,
				updated_at = NOW(),
				version = version + 1
			WHERE id = $2
			RETURNING id, user_id, balance, updated_at, version

		`
		if err := tx.QueryRowContext(ctx, creditQuery, amount, to).Scan(
			&receiver.ID,
			&receiver.UserID,
			&receiver.Balance,
			&receiver.UpdatedAt,
			&receiver.Version,
		); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		return nil, nil, err
	}

	return &sender, &receiver, nil
}
