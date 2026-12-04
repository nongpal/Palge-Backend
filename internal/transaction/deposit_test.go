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

type depositFixture struct {
	ctx      context.Context
	db       *sql.DB
	accounts account.Model
	tx       transaction.Model
	userID   int64
}

func newDepositFixture(t *testing.T) depositFixture {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)

	db := testutil.NewTestDB(t)
	u := testutil.CreateTestUser(t, db, t.Name())

	return depositFixture{
		ctx:      ctx,
		db:       db,
		accounts: account.Model{DB: db},
		tx:       transaction.Model{DB: db},
		userID:   u.ID,
	}
}

func (f depositFixture) insertAccount(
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

func (f depositFixture) getAccount(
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

func TestDeposit(t *testing.T) {
	t.Run("updates balance and metadata", func(t *testing.T) {
		f := newDepositFixture(t)

		const amount int64 = 500

		acc := f.insertAccount(t, f.userID, 1_000)

		got, err := f.tx.Deposit(f.ctx, acc.ID, f.userID, amount)
		if err != nil {
			t.Fatalf("Deposit() err = %v", err)
		}

		if got == nil {
			t.Fatal("Deposit() account = nil, want non-nil")
		}

		if got.ID != acc.ID {
			t.Errorf("ID = %d, want %d", got.ID, acc.ID)
		}

		if got.UserID != f.userID {
			t.Errorf("UserID = %d, want %d", got.UserID, f.userID)
		}

		if got.Balance != acc.Balance+amount {
			t.Errorf(
				"Balance = %d, want %d",
				got.Balance,
				acc.Balance+amount,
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

		if after.Balance != acc.Balance+amount {
			t.Errorf(
				"persisted Balance = %d, want %d",
				after.Balance,
				acc.Balance+amount,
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

	t.Run("rejects zero amount", func(t *testing.T) {
		f := newDepositFixture(t)

		acc := f.insertAccount(t, f.userID, 1_000)

		got, err := f.tx.Deposit(f.ctx, acc.ID, f.userID, 0)
		if !apperr.Is(err, apperr.CodeValidationFailed) {
			t.Errorf(
				"Deposit() err = %v, want %v",
				err,
				apperr.CodeValidationFailed,
			)
		}

		if got != nil {
			t.Errorf("Deposit() account = %+v, want nil", got)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != acc.Balance {
			t.Errorf("Balance = %d, want %d", after.Balance, acc.Balance)
		}

		if after.Version != acc.Version {
			t.Errorf("Version = %d, want %d", after.Version, acc.Version)
		}

		if !after.UpdatedAt.Equal(acc.UpdatedAt) {
			t.Errorf(
				"UpdatedAt = %v, want %v",
				after.UpdatedAt,
				acc.UpdatedAt,
			)
		}
	})

	t.Run("rejects negative amount", func(t *testing.T) {
		f := newDepositFixture(t)

		acc := f.insertAccount(t, f.userID, 1_000)

		got, err := f.tx.Deposit(f.ctx, acc.ID, f.userID, -1_000)
		if !apperr.Is(err, apperr.CodeValidationFailed) {
			t.Errorf(
				"Deposit() err = %v, want %v",
				err,
				apperr.CodeValidationFailed,
			)
		}

		if got != nil {
			t.Errorf("Deposit() account = %+v, want nil", got)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != acc.Balance {
			t.Errorf("Balance = %d, want %d", after.Balance, acc.Balance)
		}

		if after.Version != acc.Version {
			t.Errorf("Version = %d, want %d", after.Version, acc.Version)
		}
	})

	t.Run("rejects missing account", func(t *testing.T) {
		f := newDepositFixture(t)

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
				got, err := f.tx.Deposit(
					f.ctx, tt.id, f.userID, 100,
				)
				if !apperr.Is(err, apperr.CodeRecordNotFound) {
					t.Errorf(
						"Deposit() err = %v, want %v",
						err,
						apperr.CodeRecordNotFound,
					)
				}

				if got != nil {
					t.Errorf("Deposit() account = %+v, want nil", got)
				}
			})
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != acc.Balance {
			t.Errorf("Balance = %d, want %d", after.Balance, acc.Balance)
		}

		if after.Version != acc.Version {
			t.Errorf("Version = %d, want %d", after.Version, acc.Version)
		}
	})

	t.Run("rejects other user's account", func(t *testing.T) {
		f := newDepositFixture(t)

		other := testutil.CreateTestUser(t, f.db, "deposit-other-user")

		acc := f.insertAccount(t, f.userID, 1_000)

		got, err := f.tx.Deposit(f.ctx, acc.ID, other.ID, 500)
		if !apperr.Is(err, apperr.CodeRecordNotFound) {
			t.Errorf(
				"Deposit() err = %v, want %v",
				err,
				apperr.CodeRecordNotFound,
			)
		}

		if got != nil {
			t.Errorf("Deposit() account = %+v, want nil", got)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != acc.Balance {
			t.Errorf("Balance = %d, want %d", after.Balance, acc.Balance)
		}

		if after.Version != acc.Version {
			t.Errorf("Version = %d, want %d", after.Version, acc.Version)
		}

		if !after.UpdatedAt.Equal(acc.UpdatedAt) {
			t.Errorf(
				"UpdatedAt = %v, want %v",
				after.UpdatedAt,
				acc.UpdatedAt,
			)
		}
	})

	t.Run("accumulates repeated deposits", func(t *testing.T) {
		f := newDepositFixture(t)

		acc := f.insertAccount(t, f.userID, 0)

		const firstAmount int64 = 100
		const secondAmount int64 = 200

		if _, err := f.tx.Deposit(
			f.ctx, acc.ID, f.userID, firstAmount,
		); err != nil {
			t.Fatalf("first Deposit() err = %v", err)
		}

		if _, err := f.tx.Deposit(
			f.ctx, acc.ID, f.userID, secondAmount,
		); err != nil {
			t.Fatalf("second Deposit() err = %v", err)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		wantBalance := firstAmount + secondAmount
		if after.Balance != wantBalance {
			t.Errorf("Balance = %d, want %d", after.Balance, wantBalance)
		}

		wantVersion := acc.Version + 2
		if after.Version != wantVersion {
			t.Errorf("Version = %d, want %d", after.Version, wantVersion)
		}
	})

	t.Run("handles concurrent deposits", func(t *testing.T) {
		f := newDepositFixture(t)

		acc := f.insertAccount(t, f.userID, 0)

		amounts := []int64{300, 700}

		start := make(chan struct{})
		results := make(chan depositResult, len(amounts))

		var wg sync.WaitGroup

		for _, amount := range amounts {
			wg.Add(1)

			go func(amount int64) {
				defer wg.Done()

				<-start

				got, err := f.tx.Deposit(f.ctx, acc.ID, f.userID, amount)
				results <- depositResult{account: got, err: err}
			}(amount)
		}

		close(start)
		wg.Wait()
		close(results)

		for res := range results {
			if res.err != nil {
				t.Errorf("Deposit() err = %v", res.err)
			}

			if res.account == nil {
				t.Errorf("Deposit() account = nil, want non-nil")
			}
		}

		after := f.getAccount(t, acc.ID, f.userID)

		var wantBalance int64
		for _, amount := range amounts {
			wantBalance += amount
		}

		if after.Balance != wantBalance {
			t.Errorf("Balance = %d, want %d", after.Balance, wantBalance)
		}

		wantVersion := acc.Version + len(amounts)
		if after.Version != wantVersion {
			t.Errorf("Version = %d, want %d", after.Version, wantVersion)
		}
	})
}

type depositResult struct {
	account *account.Account
	err     error
}
