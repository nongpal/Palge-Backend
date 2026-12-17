package domain

import (
	"errors"
	"time"
)

type AccountStatus string

var (
	StatusActive AccountStatus = "ACTIVE"
	StatusFrozen AccountStatus = "FROZEN"
	StatusClosed AccountStatus = "CLOSED"
)

// Account merepresentasikan entitas akun (lifecycle).
type Account struct {
	// TODO: finalisasi field domain yang dibutuhkan untuk slice account lifecycle.
	ID        int64
	UserID    int64
	Balance   int64
	Status    AccountStatus
	CreatedAt time.Time
	UpdatedAt time.Time
	Version   int
}

// TODO: tambahkan rule bisnis murni di sini (tanpa import net/http, database/sql, atau adapter).
func (d *Account) isAccountActive() bool {
	return d.Status == StatusActive
}

func (d *Account) CanDeposit(amount int64) error {
	if !d.isAccountActive() {
		return errors.New("could not deposit, more likely this account is Frozen or Closed")
	}

	return nil
}