package transaction_test

import (
	"context"
	"database/sql"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/nongpal/Palge-Backend/internal/account"
	"github.com/nongpal/Palge-Backend/internal/apperr"
	"github.com/nongpal/Palge-Backend/internal/testutil"
	"github.com/nongpal/Palge-Backend/internal/transaction"
)

type transferFixture struct {
	ctx      context.Context
	db       *sql.DB
	accounts account.Model
	tx       transaction.Model
	userID   int64
}

func newTransferFixture(t *testing.T) transferFixture {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)

	db := testutil.NewTestDB(t)
	u := testutil.CreateTestUser(t, db, t.Name())

	return transferFixture{
		ctx:      ctx,
		db:       db,
		accounts: account.Model{DB: db},
		tx:       transaction.Model{DB: db},
		userID:   u.ID,
	}
}

func (f transferFixture) insertAccount(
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

func (f transferFixture) getAccount(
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

func (f transferFixture) setAccountStatus(
	t *testing.T,
	id int64,
	status string,
) {
	t.Helper()

	if _, err := f.db.ExecContext(
		f.ctx,
		"UPDATE accounts SET status = $1 WHERE id = $2",
		status,
		id,
	); err != nil {
		t.Fatalf("set account %d status to %s: %v", id, status, err)
	}
}

func TestTransfer(t *testing.T) {
	t.Run("updates balances and metadata", func(t *testing.T) {
		f := newTransferFixture(t)

		const amount int64 = 200

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, f.userID, 500)

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, f.userID, sender.ID, receiver.ID, amount,
		)
		if err != nil {
			t.Fatalf("Transfer() err = %v", err)
		}

		if gotSender.ID != sender.ID {
			t.Errorf("sender ID = %d, want %d", gotSender.ID, sender.ID)
		}

		if gotSender.UserID != f.userID {
			t.Errorf(
				"sender UserID = %d, want %d",
				gotSender.UserID,
				f.userID,
			)
		}

		if gotSender.Balance != sender.Balance-amount {
			t.Errorf(
				"returned sender Balance = %d, want %d",
				gotSender.Balance,
				sender.Balance-amount,
			)
		}

		if gotSender.Version != sender.Version+1 {
			t.Errorf(
				"returned sender Version = %d, want %d",
				gotSender.Version,
				sender.Version+1,
			)
		}

		if !gotSender.UpdatedAt.After(sender.UpdatedAt) {
			t.Errorf(
				"returned sender UpdatedAt = %v, want after %v",
				gotSender.UpdatedAt,
				sender.UpdatedAt,
			)
		}

		if gotReceiver.ID != receiver.ID {
			t.Errorf(
				"receiver ID = %d, want %d",
				gotReceiver.ID,
				receiver.ID,
			)
		}

		if gotReceiver.UserID != f.userID {
			t.Errorf(
				"receiver UserID = %d, want %d",
				gotReceiver.UserID,
				f.userID,
			)
		}

		if gotReceiver.Balance != receiver.Balance+amount {
			t.Errorf(
				"returned receiver Balance = %d, want %d",
				gotReceiver.Balance,
				receiver.Balance+amount,
			)
		}

		if gotReceiver.Version != receiver.Version+1 {
			t.Errorf(
				"returned receiver Version = %d, want %d",
				gotReceiver.Version,
				receiver.Version+1,
			)
		}

		if !gotReceiver.UpdatedAt.After(receiver.UpdatedAt) {
			t.Errorf(
				"returned receiver UpdatedAt = %v, want after %v",
				gotReceiver.UpdatedAt,
				receiver.UpdatedAt,
			)
		}

		afterSender := f.getAccount(t, sender.ID, f.userID)

		if afterSender.Balance != sender.Balance-amount {
			t.Errorf(
				"persisted sender Balance = %d, want %d",
				afterSender.Balance,
				sender.Balance-amount,
			)
		}

		if afterSender.Version != sender.Version+1 {
			t.Errorf(
				"persisted sender Version = %d, want %d",
				afterSender.Version,
				sender.Version+1,
			)
		}

		if !afterSender.UpdatedAt.After(sender.UpdatedAt) {
			t.Errorf(
				"persisted sender UpdatedAt = %v, want after %v",
				afterSender.UpdatedAt,
				sender.UpdatedAt,
			)
		}

		if !afterSender.CreatedAt.Equal(sender.CreatedAt) {
			t.Errorf(
				"persisted sender CreatedAt = %v, want %v",
				afterSender.CreatedAt,
				sender.CreatedAt,
			)
		}

		afterReceiver := f.getAccount(t, receiver.ID, f.userID)

		if afterReceiver.Balance != receiver.Balance+amount {
			t.Errorf(
				"persisted receiver Balance = %d, want %d",
				afterReceiver.Balance,
				receiver.Balance+amount,
			)
		}

		if afterReceiver.Version != receiver.Version+1 {
			t.Errorf(
				"persisted receiver Version = %d, want %d",
				afterReceiver.Version,
				receiver.Version+1,
			)
		}

		if !afterReceiver.UpdatedAt.After(receiver.UpdatedAt) {
			t.Errorf(
				"persisted receiver UpdatedAt = %v, want after %v",
				afterReceiver.UpdatedAt,
				receiver.UpdatedAt,
			)
		}

		if !afterReceiver.CreatedAt.Equal(receiver.CreatedAt) {
			t.Errorf(
				"persisted receiver CreatedAt = %v, want %v",
				afterReceiver.CreatedAt,
				receiver.CreatedAt,
			)
		}
	})

	t.Run("transfers to another user's account", func(t *testing.T) {
		f := newTransferFixture(t)

		receiverOwner := testutil.CreateTestUser(
			t, f.db, "receiver-owner",
		)

		const amount int64 = 200

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, receiverOwner.ID, 500)

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, f.userID, sender.ID, receiver.ID, amount,
		)
		if err != nil {
			t.Fatalf("Transfer() err = %v", err)
		}

		if gotSender.UserID != f.userID {
			t.Errorf(
				"returned sender UserID = %d, want %d",
				gotSender.UserID,
				f.userID,
			)
		}

		if gotReceiver.UserID != receiverOwner.ID {
			t.Errorf(
				"returned receiver UserID = %d, want %d",
				gotReceiver.UserID,
				receiverOwner.ID,
			)
		}

		afterSender := f.getAccount(t, sender.ID, f.userID)
		if afterSender.Balance != sender.Balance-amount {
			t.Errorf(
				"sender Balance = %d, want %d",
				afterSender.Balance,
				sender.Balance-amount,
			)
		}

		afterReceiver := f.getAccount(
			t, receiver.ID, receiverOwner.ID,
		)
		if afterReceiver.Balance != receiver.Balance+amount {
			t.Errorf(
				"receiver Balance = %d, want %d",
				afterReceiver.Balance,
				receiver.Balance+amount,
			)
		}
	})

	t.Run("transfers exact balance", func(t *testing.T) {
		f := newTransferFixture(t)

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, f.userID, 0)

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, f.userID, sender.ID, receiver.ID, sender.Balance,
		)
		if err != nil {
			t.Fatalf("Transfer() err = %v", err)
		}

		if gotSender.Balance != 0 {
			t.Errorf(
				"returned sender Balance = %d, want 0",
				gotSender.Balance,
			)
		}

		if gotReceiver.Balance != sender.Balance {
			t.Errorf(
				"returned receiver Balance = %d, want %d",
				gotReceiver.Balance,
				sender.Balance,
			)
		}

		afterSender := f.getAccount(t, sender.ID, f.userID)
		if afterSender.Balance != 0 {
			t.Errorf(
				"persisted sender Balance = %d, want 0",
				afterSender.Balance,
			)
		}

		afterReceiver := f.getAccount(t, receiver.ID, f.userID)
		if afterReceiver.Balance != sender.Balance {
			t.Errorf(
				"persisted receiver Balance = %d, want %d",
				afterReceiver.Balance,
				sender.Balance,
			)
		}
	})

	t.Run("rejects same account transfer", func(t *testing.T) {
		f := newTransferFixture(t)

		acc := f.insertAccount(t, f.userID, 1_000)

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, f.userID, acc.ID, acc.ID, 100,
		)
		if !apperr.Is(err, apperr.CodeSameAccountTransfer) {
			t.Errorf(
				"Transfer() err = %v, want %v",
				err,
				apperr.CodeSameAccountTransfer,
			)
		}

		if gotSender != nil {
			t.Errorf("Transfer() sender = %+v, want nil", gotSender)
		}

		if gotReceiver != nil {
			t.Errorf("Transfer() receiver = %+v, want nil", gotReceiver)
		}

		after := f.getAccount(t, acc.ID, f.userID)

		if after.Balance != acc.Balance {
			t.Errorf("Balance = %d, want %d", after.Balance, acc.Balance)
		}

		if after.Version != acc.Version {
			t.Errorf("Version = %d, want %d", after.Version, acc.Version)
		}
	})

	t.Run("rejects invalid ids", func(t *testing.T) {
		f := newTransferFixture(t)

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, f.userID, 500)

		tests := []struct {
			name string
			from int64
			to   int64
		}{
			{name: "invalid from", from: 0, to: receiver.ID},
			{name: "invalid to", from: sender.ID, to: 0},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				gotSender, gotReceiver, err := f.tx.Transfer(
					f.ctx, f.userID, tt.from, tt.to, 100,
				)
				if !apperr.Is(err, apperr.CodeRecordNotFound) {
					t.Errorf(
						"Transfer() err = %v, want %v",
						err,
						apperr.CodeRecordNotFound,
					)
				}

				if gotSender != nil {
					t.Errorf("Transfer() sender = %+v, want nil", gotSender)
				}

				if gotReceiver != nil {
					t.Errorf(
						"Transfer() receiver = %+v, want nil",
						gotReceiver,
					)
				}
			})
		}

		afterSender := f.getAccount(t, sender.ID, f.userID)
		if afterSender.Balance != sender.Balance {
			t.Errorf(
				"sender Balance = %d, want %d",
				afterSender.Balance,
				sender.Balance,
			)
		}

		afterReceiver := f.getAccount(t, receiver.ID, f.userID)
		if afterReceiver.Balance != receiver.Balance {
			t.Errorf(
				"receiver Balance = %d, want %d",
				afterReceiver.Balance,
				receiver.Balance,
			)
		}
	})

	t.Run("rejects missing sender", func(t *testing.T) {
		f := newTransferFixture(t)

		receiver := f.insertAccount(t, f.userID, 1_000)
		missingID := receiver.ID + 1_000_000

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, f.userID, missingID, receiver.ID, 100,
		)
		if !apperr.Is(err, apperr.CodeRecordNotFound) {
			t.Errorf(
				"Transfer() err = %v, want %v",
				err,
				apperr.CodeRecordNotFound,
			)
		}

		if gotSender != nil {
			t.Errorf("Transfer() sender = %+v, want nil", gotSender)
		}

		if gotReceiver != nil {
			t.Errorf("Transfer() receiver = %+v, want nil", gotReceiver)
		}

		after := f.getAccount(t, receiver.ID, f.userID)

		if after.Balance != receiver.Balance {
			t.Errorf(
				"receiver Balance = %d, want %d",
				after.Balance,
				receiver.Balance,
			)
		}

		if after.Version != receiver.Version {
			t.Errorf(
				"receiver Version = %d, want %d",
				after.Version,
				receiver.Version,
			)
		}
	})

	t.Run("rejects missing receiver", func(t *testing.T) {
		f := newTransferFixture(t)

		sender := f.insertAccount(t, f.userID, 1_000)
		missingID := sender.ID + 1_000_000

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, f.userID, sender.ID, missingID, 100,
		)
		if !apperr.Is(err, apperr.CodeRecordNotFound) {
			t.Errorf(
				"Transfer() err = %v, want %v",
				err,
				apperr.CodeRecordNotFound,
			)
		}

		if gotSender != nil {
			t.Errorf("Transfer() sender = %+v, want nil", gotSender)
		}

		if gotReceiver != nil {
			t.Errorf("Transfer() receiver = %+v, want nil", gotReceiver)
		}

		after := f.getAccount(t, sender.ID, f.userID)

		if after.Balance != sender.Balance {
			t.Errorf(
				"sender Balance = %d, want %d",
				after.Balance,
				sender.Balance,
			)
		}

		if after.Version != sender.Version {
			t.Errorf(
				"sender Version = %d, want %d",
				after.Version,
				sender.Version,
			)
		}
	})

	t.Run("rejects sender not owned by user", func(t *testing.T) {
		f := newTransferFixture(t)

		other := testutil.CreateTestUser(t, f.db, "not-the-sender-owner")

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, other.ID, 500)

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, other.ID, sender.ID, receiver.ID, 100,
		)
		if !apperr.Is(err, apperr.CodePermissionDenied) {
			t.Errorf(
				"Transfer() err = %v, want %v",
				err,
				apperr.CodePermissionDenied,
			)
		}

		if gotSender != nil {
			t.Errorf("Transfer() sender = %+v, want nil", gotSender)
		}

		if gotReceiver != nil {
			t.Errorf("Transfer() receiver = %+v, want nil", gotReceiver)
		}

		afterSender := f.getAccount(t, sender.ID, f.userID)
		if afterSender.Balance != sender.Balance {
			t.Errorf(
				"sender Balance = %d, want %d",
				afterSender.Balance,
				sender.Balance,
			)
		}

		afterReceiver := f.getAccount(t, receiver.ID, other.ID)
		if afterReceiver.Balance != receiver.Balance {
			t.Errorf(
				"receiver Balance = %d, want %d",
				afterReceiver.Balance,
				receiver.Balance,
			)
		}
	})

	t.Run("rejects insufficient balance", func(t *testing.T) {
		f := newTransferFixture(t)

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, f.userID, 500)

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, f.userID, sender.ID, receiver.ID, 2_000,
		)
		if !apperr.Is(err, apperr.CodeInsufficientBalance) {
			t.Errorf(
				"Transfer() err = %v, want %v",
				err,
				apperr.CodeInsufficientBalance,
			)
		}

		if gotSender != nil {
			t.Errorf("Transfer() sender = %+v, want nil", gotSender)
		}

		if gotReceiver != nil {
			t.Errorf("Transfer() receiver = %+v, want nil", gotReceiver)
		}

		afterSender := f.getAccount(t, sender.ID, f.userID)
		if afterSender.Balance != sender.Balance {
			t.Errorf(
				"sender Balance = %d, want %d",
				afterSender.Balance,
				sender.Balance,
			)
		}

		if afterSender.Version != sender.Version {
			t.Errorf(
				"sender Version = %d, want %d",
				afterSender.Version,
				sender.Version,
			)
		}

		afterReceiver := f.getAccount(t, receiver.ID, f.userID)
		if afterReceiver.Balance != receiver.Balance {
			t.Errorf(
				"receiver Balance = %d, want %d",
				afterReceiver.Balance,
				receiver.Balance,
			)
		}

		if afterReceiver.Version != receiver.Version {
			t.Errorf(
				"receiver Version = %d, want %d",
				afterReceiver.Version,
				receiver.Version,
			)
		}
	})

	t.Run("rejects non-positive amount", func(t *testing.T) {
		f := newTransferFixture(t)

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, f.userID, 500)

		tests := []struct {
			name   string
			amount int64
		}{
			{name: "zero", amount: 0},
			{name: "negative", amount: -500},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				gotSender, gotReceiver, err := f.tx.Transfer(
					f.ctx, f.userID, sender.ID, receiver.ID, tt.amount,
				)
				if !apperr.Is(err, apperr.CodeValidationFailed) {
					t.Errorf(
						"Transfer() err = %v, want %v",
						err,
						apperr.CodeValidationFailed,
					)
				}

				if gotSender != nil {
					t.Errorf("Transfer() sender = %+v, want nil", gotSender)
				}

				if gotReceiver != nil {
					t.Errorf(
						"Transfer() receiver = %+v, want nil",
						gotReceiver,
					)
				}
			})
		}

		afterSender := f.getAccount(t, sender.ID, f.userID)
		if afterSender.Balance != sender.Balance {
			t.Errorf(
				"sender Balance = %d, want %d",
				afterSender.Balance,
				sender.Balance,
			)
		}

		if afterSender.Version != sender.Version {
			t.Errorf(
				"sender Version = %d, want %d",
				afterSender.Version,
				sender.Version,
			)
		}

		afterReceiver := f.getAccount(t, receiver.ID, f.userID)
		if afterReceiver.Balance != receiver.Balance {
			t.Errorf(
				"receiver Balance = %d, want %d",
				afterReceiver.Balance,
				receiver.Balance,
			)
		}
	})

	t.Run("rejects inactive sender", func(t *testing.T) {
		f := newTransferFixture(t)

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, f.userID, 500)

		tests := []struct {
			name   string
			status string
		}{
			{name: "frozen", status: "FROZEN"},
			{name: "closed", status: "CLOSED"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				f.setAccountStatus(t, sender.ID, tt.status)

				gotSender, gotReceiver, err := f.tx.Transfer(
					f.ctx, f.userID, sender.ID, receiver.ID, 100,
				)
				if !apperr.Is(err, apperr.CodeAccountInactive) {
					t.Errorf(
						"Transfer() err = %v, want %v",
						err,
						apperr.CodeAccountInactive,
					)
				}

				if gotSender != nil {
					t.Errorf("Transfer() sender = %+v, want nil", gotSender)
				}

				if gotReceiver != nil {
					t.Errorf(
						"Transfer() receiver = %+v, want nil",
						gotReceiver,
					)
				}

				afterSender := f.getAccount(t, sender.ID, f.userID)
				if afterSender.Balance != sender.Balance {
					t.Errorf(
						"sender Balance = %d, want %d",
						afterSender.Balance,
						sender.Balance,
					)
				}

				if afterSender.Version != sender.Version {
					t.Errorf(
						"sender Version = %d, want %d",
						afterSender.Version,
						sender.Version,
					)
				}

				afterReceiver := f.getAccount(t, receiver.ID, f.userID)
				if afterReceiver.Balance != receiver.Balance {
					t.Errorf(
						"receiver Balance = %d, want %d",
						afterReceiver.Balance,
						receiver.Balance,
					)
				}
			})
		}
	})

	t.Run("rejects inactive receiver", func(t *testing.T) {
		f := newTransferFixture(t)

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, f.userID, 500)

		f.setAccountStatus(t, receiver.ID, "CLOSED")

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, f.userID, sender.ID, receiver.ID, 100,
		)
		if !apperr.Is(err, apperr.CodeAccountInactive) {
			t.Errorf(
				"Transfer() err = %v, want %v",
				err,
				apperr.CodeAccountInactive,
			)
		}

		if gotSender != nil {
			t.Errorf("Transfer() sender = %+v, want nil", gotSender)
		}

		if gotReceiver != nil {
			t.Errorf("Transfer() receiver = %+v, want nil", gotReceiver)
		}

		afterSender := f.getAccount(t, sender.ID, f.userID)
		if afterSender.Balance != sender.Balance {
			t.Errorf(
				"sender Balance = %d, want %d",
				afterSender.Balance,
				sender.Balance,
			)
		}

		afterReceiver := f.getAccount(t, receiver.ID, f.userID)
		if afterReceiver.Balance != receiver.Balance {
			t.Errorf(
				"receiver Balance = %d, want %d",
				afterReceiver.Balance,
				receiver.Balance,
			)
		}
	})

	t.Run("rolls back on overflow", func(t *testing.T) {
		f := newTransferFixture(t)

		sender := f.insertAccount(t, f.userID, 1_000)
		receiver := f.insertAccount(t, f.userID, math.MaxInt64)

		gotSender, gotReceiver, err := f.tx.Transfer(
			f.ctx, f.userID, sender.ID, receiver.ID, 1_000,
		)
		if err == nil {
			t.Fatal("Transfer() err = nil, want error")
		}

		if gotSender != nil {
			t.Errorf("Transfer() sender = %+v, want nil", gotSender)
		}

		if gotReceiver != nil {
			t.Errorf("Transfer() receiver = %+v, want nil", gotReceiver)
		}

		afterSender := f.getAccount(t, sender.ID, f.userID)
		if afterSender.Balance != sender.Balance {
			t.Errorf(
				"sender Balance = %d, want %d",
				afterSender.Balance,
				sender.Balance,
			)
		}

		if afterSender.Version != sender.Version {
			t.Errorf(
				"sender Version = %d, want %d",
				afterSender.Version,
				sender.Version,
			)
		}

		afterReceiver := f.getAccount(t, receiver.ID, f.userID)
		if afterReceiver.Balance != receiver.Balance {
			t.Errorf(
				"receiver Balance = %d, want %d",
				afterReceiver.Balance,
				receiver.Balance,
			)
		}

		if afterReceiver.Version != receiver.Version {
			t.Errorf(
				"receiver Version = %d, want %d",
				afterReceiver.Version,
				receiver.Version,
			)
		}
	})

	t.Run("handles concurrent transfer with insufficient balance", func(t *testing.T) {
		f := newTransferFixture(t)

		const initialSenderBalance int64 = 1_000
		const initialReceiverBalance int64 = 500
		const amount int64 = 800

		sender := f.insertAccount(t, f.userID, initialSenderBalance)
		receiver := f.insertAccount(t, f.userID, initialReceiverBalance)

		start := make(chan struct{})
		results := make(chan transferResult, 2)

		var wg sync.WaitGroup

		for i := 0; i < 2; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				<-start

				gotSender, gotReceiver, err := f.tx.Transfer(
					f.ctx, f.userID, sender.ID, receiver.ID, amount,
				)
				results <- transferResult{
					sender:   gotSender,
					receiver: gotReceiver,
					err:      err,
				}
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

				if res.sender == nil || res.receiver == nil {
					t.Errorf(
						"Transfer() = (%+v, %+v), want both non-nil",
						res.sender,
						res.receiver,
					)
				}
			case apperr.Is(res.err, apperr.CodeInsufficientBalance):
				insufficient++

				if res.sender != nil || res.receiver != nil {
					t.Errorf(
						"Transfer() = (%+v, %+v), want both nil",
						res.sender,
						res.receiver,
					)
				}
			default:
				t.Errorf(
					"Transfer() err = %v, want nil or %v",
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

		afterSender := f.getAccount(t, sender.ID, f.userID)
		if afterSender.Balance != initialSenderBalance-amount {
			t.Errorf(
				"sender Balance = %d, want %d",
				afterSender.Balance,
				initialSenderBalance-amount,
			)
		}

		afterReceiver := f.getAccount(t, receiver.ID, f.userID)
		if afterReceiver.Balance != initialReceiverBalance+amount {
			t.Errorf(
				"receiver Balance = %d, want %d",
				afterReceiver.Balance,
				initialReceiverBalance+amount,
			)
		}
	})

	t.Run("handles concurrent transfers in opposite directions", func(t *testing.T) {
		f := newTransferFixture(t)

		const initialBalance int64 = 1_000

		accountA := f.insertAccount(t, f.userID, initialBalance)
		accountB := f.insertAccount(t, f.userID, initialBalance)

		transfers := []struct {
			from   int64
			to     int64
			amount int64
		}{
			{from: accountA.ID, to: accountB.ID, amount: 100},
			{from: accountB.ID, to: accountA.ID, amount: 50},
		}

		start := make(chan struct{})
		results := make(chan transferResult, len(transfers))

		var wg sync.WaitGroup

		for _, tr := range transfers {
			wg.Add(1)

			go func(from, to, amount int64) {
				defer wg.Done()

				<-start

				gotSender, gotReceiver, err := f.tx.Transfer(
					f.ctx, f.userID, from, to, amount,
				)
				results <- transferResult{
					sender:   gotSender,
					receiver: gotReceiver,
					err:      err,
				}
			}(tr.from, tr.to, tr.amount)
		}

		close(start)
		wg.Wait()
		close(results)

		for res := range results {
			if res.err != nil {
				t.Errorf("Transfer() err = %v", res.err)
			}

			if res.sender == nil || res.receiver == nil {
				t.Errorf(
					"Transfer() = (%+v, %+v), want both non-nil",
					res.sender,
					res.receiver,
				)
			}
		}

		afterA := f.getAccount(t, accountA.ID, f.userID)
		wantA := initialBalance - 100 + 50

		if afterA.Balance != wantA {
			t.Errorf(
				"account A Balance = %d, want %d",
				afterA.Balance,
				wantA,
			)
		}

		afterB := f.getAccount(t, accountB.ID, f.userID)
		wantB := initialBalance + 100 - 50

		if afterB.Balance != wantB {
			t.Errorf(
				"account B Balance = %d, want %d",
				afterB.Balance,
				wantB,
			)
		}

		if afterA.Version != accountA.Version+2 {
			t.Errorf(
				"account A Version = %d, want %d",
				afterA.Version,
				accountA.Version+2,
			)
		}

		if afterB.Version != accountB.Version+2 {
			t.Errorf(
				"account B Version = %d, want %d",
				afterB.Version,
				accountB.Version+2,
			)
		}
	})
}

type transferResult struct {
	sender   *account.Account
	receiver *account.Account
	err      error
}
