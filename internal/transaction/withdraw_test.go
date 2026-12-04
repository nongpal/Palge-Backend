package transaction_test

import (
	"context"
	"database/sql"
	"sync"
	"testing"
	"time"

	"github.com/nongpal/Palge-Backend/internal/account"
	"github.com/nongpal/Palge-Backend/internal/apperr"
	"github.com/nongpal/Palge-Backend/internal/testutil"
	"github.com/nongpal/Palge-Backend/internal/transaction"
)

type withdrawFixture struct {
	ctx      context.Context
	db       *sql.DB
	accounts account.Model
	tx       transaction.Model
	userID   int64
}

func newWithdrawFixture(t *testing.T) withdrawFixture {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)

	db := testutil.NewTestDB(t)
	u := testutil.CreateTestUser(t, db, t.Name())

	return withdrawFixture{
		ctx:      ctx,
		db:       db,
		accounts: account.Model{DB: db},
		tx:       transaction.Model{DB: db},
		userID:   u.ID,
	}
}

func (f withdrawFixture) insertAccount(
	t *testing.T,
	userID, balance int64,
) *account.Account {
	t.Helper()

	acc := &account.Account{
		UserID:  userID,
		Balance: balance,
	}

	if err := f.accounts.Insert(f.ctx, acc); err != nil {
		t.Fatalf("insert account: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if _, err := f.db.ExecContext(
			cleanupCtx,
			"DELETE FROM accounts WHERE id = $1",
			acc.ID,
		); err != nil {
			t.Errorf("cleanup account %d: %v", acc.ID, err)
		}
	})

	return acc
}

func (f withdrawFixture) getAccount(
	t *testing.T,
	id, userID int64,
) *account.Account {
	t.Helper()

	acc, err := f.accounts.Get(f.ctx, id, userID)
	if err != nil {
		t.Fatalf("Get(%d) err = %v", id, err)
	}

	return acc
}

func TestWithdraw(t *testing.T) {
	t.Run("updates balance and metadata", func(t *testing.T) {
		f := newWithdrawFixture(t)

		const amount int64 = 1_000

		acc := f.insertAccount(t, f.userID, 1_000_000)

		got, err := f.tx.Withdraw(f.ctx, acc.ID, f.userID, amount)
		if err != nil {
			t.Fatalf("Withdraw() err = %v", err)
		}

		if got == nil {
			t.Fatal("Withdraw() account = nil, want non-nil")
		}

		if got.ID != acc.ID {
			t.Errorf("ID = %d, want %d", got.ID, acc.ID)
		}

		if got.UserID != f.userID {
			t.Errorf("UserID = %d, want %d", got.UserID, f.userID)
		}

		if got.Balance != acc.Balance-amount {
			t.Errorf(
				"Balance = %d, want %d",
				got.Balance,
				acc.Balance-amount,
			)
		}

		if got.Version != acc.Version+1 {
			t.Errorf("Version = %d, want %d", got.Version, acc.Version+1)
		}

		if !got.UpdatedAt.After(acc.UpdatedAt) {
			t.Errorf(
				"UpdatedAt = %v, want after %v",
				got.UpdatedAt,
				acc.UpdatedAt,
			)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != acc.Balance-amount {
			t.Errorf(
				"persisted Balance = %d, want %d",
				after.Balance,
				acc.Balance-amount,
			)
		}

		if after.Version != acc.Version+1 {
			t.Errorf(
				"persisted Version = %d, want %d",
				after.Version,
				acc.Version+1,
			)
		}

		if !after.UpdatedAt.After(acc.UpdatedAt) {
			t.Errorf(
				"persisted UpdatedAt = %v, want after %v",
				after.UpdatedAt,
				acc.UpdatedAt,
			)
		}

		if !after.CreatedAt.Equal(acc.CreatedAt) {
			t.Errorf(
				"persisted CreatedAt = %v, want %v",
				after.CreatedAt,
				acc.CreatedAt,
			)
		}
	})

	t.Run("withdraws exact balance", func(t *testing.T) {
		f := newWithdrawFixture(t)

		const initialBalance int64 = 1_000

		acc := f.insertAccount(t, f.userID, initialBalance)

		got, err := f.tx.Withdraw(
			f.ctx, acc.ID, f.userID, initialBalance,
		)
		if err != nil {
			t.Fatalf("Withdraw() err = %v", err)
		}

		if got.Balance != 0 {
			t.Errorf("Balance = %d, want 0", got.Balance)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != 0 {
			t.Errorf("persisted Balance = %d, want 0", after.Balance)
		}

		if after.Version != acc.Version+1 {
			t.Errorf(
				"persisted Version = %d, want %d",
				after.Version,
				acc.Version+1,
			)
		}

		if !after.UpdatedAt.After(acc.UpdatedAt) {
			t.Errorf(
				"persisted UpdatedAt = %v, want after %v",
				after.UpdatedAt,
				acc.UpdatedAt,
			)
		}
	})

	t.Run("rejects insufficient balance", func(t *testing.T) {
		f := newWithdrawFixture(t)

		const initialBalance int64 = 1_000
		const amount int64 = 2_000

		acc := f.insertAccount(t, f.userID, initialBalance)

		got, err := f.tx.Withdraw(f.ctx, acc.ID, f.userID, amount)
		if !apperr.Is(err, apperr.CodeInsufficientBalance) {
			t.Errorf(
				"Withdraw() err = %v, want %v",
				err,
				apperr.CodeInsufficientBalance,
			)
		}

		if got != nil {
			t.Errorf("Withdraw() account = %+v, want nil", got)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != initialBalance {
			t.Errorf(
				"Balance = %d, want %d",
				after.Balance,
				initialBalance,
			)
		}

		if after.Version != acc.Version {
			t.Errorf(
				"Version = %d, want %d",
				after.Version,
				acc.Version,
			)
		}
	})

	t.Run("rejects other user's account", func(t *testing.T) {
		f := newWithdrawFixture(t)

		other := testutil.CreateTestUser(t, f.db, "other-user")

		const initialBalance int64 = 1_000_000
		const amount int64 = 1_000

		acc := f.insertAccount(t, f.userID, initialBalance)

		got, err := f.tx.Withdraw(f.ctx, acc.ID, other.ID, amount)
		if !apperr.Is(err, apperr.CodeRecordNotFound) {
			t.Errorf(
				"Withdraw() err = %v, want %v",
				err,
				apperr.CodeRecordNotFound,
			)
		}

		if got != nil {
			t.Errorf("Withdraw() account = %+v, want nil", got)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != initialBalance {
			t.Errorf(
				"Balance = %d, want %d",
				after.Balance,
				initialBalance,
			)
		}

		if after.Version != acc.Version {
			t.Errorf(
				"Version = %d, want %d",
				after.Version,
				acc.Version,
			)
		}
	})

	t.Run("rejects missing account", func(t *testing.T) {
		f := newWithdrawFixture(t)

		acc := f.insertAccount(t, f.userID, 1_000)

		tests := []struct {
			name string
			id   int64
		}{
			{name: "invalid id", id: 0},
			{name: "unknown id", id: acc.ID + 1_000_000},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := f.tx.Withdraw(
					f.ctx, tt.id, f.userID, 1_000,
				)
				if !apperr.Is(err, apperr.CodeRecordNotFound) {
					t.Errorf(
						"Withdraw() err = %v, want %v",
						err,
						apperr.CodeRecordNotFound,
					)
				}

				if got != nil {
					t.Errorf("Withdraw() account = %+v, want nil", got)
				}
			})
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != acc.Balance {
			t.Errorf("Balance = %d, want %d", after.Balance, acc.Balance)
		}
	})

	t.Run("rejects non-positive amount", func(t *testing.T) {
		f := newWithdrawFixture(t)

		const initialBalance int64 = 1_000

		acc := f.insertAccount(t, f.userID, initialBalance)

		tests := []struct {
			name   string
			amount int64
		}{
			{name: "zero", amount: 0},
			{name: "negative", amount: -1_000},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := f.tx.Withdraw(
					f.ctx, acc.ID, f.userID, tt.amount,
				)
				if !apperr.Is(err, apperr.CodeValidationFailed) {
					t.Errorf(
						"Withdraw() err = %v, want %v",
						err,
						apperr.CodeValidationFailed,
					)
				}

				if got != nil {
					t.Errorf("Withdraw() account = %+v, want nil", got)
				}
			})
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != initialBalance {
			t.Errorf(
				"Balance = %d, want %d",
				after.Balance,
				initialBalance,
			)
		}

		if after.Version != acc.Version {
			t.Errorf(
				"Version = %d, want %d",
				after.Version,
				acc.Version,
			)
		}
	})

	t.Run("handles concurrent withdrawal with insufficient balance", func(t *testing.T) {
		f := newWithdrawFixture(t)

		const initialBalance int64 = 1_000
		const amount int64 = 800

		acc := f.insertAccount(t, f.userID, initialBalance)

		start := make(chan struct{})
		results := make(chan withdrawResult, 2)

		var wg sync.WaitGroup

		for i := 0; i < 2; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				<-start

				got, err := f.tx.Withdraw(
					f.ctx, acc.ID, f.userID, amount,
				)
				results <- withdrawResult{account: got, err: err}
			}()
		}

		close(start)
		wg.Wait()
		close(results)

		var success, insufficient int

		for res := range results {
			switch {
			case res.err == nil:
				success++

				if res.account == nil {
					t.Errorf("Withdraw() account = nil, want non-nil")
				}
			case apperr.Is(res.err, apperr.CodeInsufficientBalance):
				insufficient++

				if res.account != nil {
					t.Errorf(
						"Withdraw() account = %+v, want nil",
						res.account,
					)
				}
			default:
				t.Errorf(
					"Withdraw() err = %v, want nil or %v",
					res.err,
					apperr.CodeInsufficientBalance,
				)
			}
		}

		if success != 1 {
			t.Errorf("success count = %d, want 1", success)
		}

		if insufficient != 1 {
			t.Errorf("insufficient count = %d, want 1", insufficient)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != initialBalance-amount {
			t.Errorf(
				"Balance = %d, want %d",
				after.Balance,
				initialBalance-amount,
			)
		}

		if after.Version != acc.Version+1 {
			t.Errorf(
				"Version = %d, want %d",
				after.Version,
				acc.Version+1,
			)
		}
	})
}

type withdrawResult struct {
	account *account.Account
	err     error
}
