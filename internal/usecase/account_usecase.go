package usecase

import (
	"context"

	"github.com/nongpal/Palge-Backend/internal/domain"
	"github.com/nongpal/Palge-Backend/internal/port"
)

type AccountUsecase struct {
	accounts port.AccountRepository
}

func NewAccountUsecase(accounts port.AccountRepository) *AccountUsecase {
	if accounts == nil {
		panic("nil AccountRepository")
	}
	return &AccountUsecase{accounts: accounts}
}

func (u *AccountUsecase) Create(ctx context.Context, userID int64) (*domain.Account, error) {
	if userID <= 0 {
		return nil, domain.ErrInvalidID
	}
	
	account := &domain.Account{
		UserID:  userID,
		Balance: 0,
		Status:  domain.StatusActive,
	}

	if err := u.accounts.Create(ctx, account); err != nil {
		return nil, err
	}
	return account, nil
}

func (u *AccountUsecase) Get(ctx context.Context, accountID, userID int64) (*domain.Account, error) {
	account, err := u.accounts.GetByIDForUser(ctx, accountID, userID)
	if err != nil {
		return nil, err
	}
	return account, nil
}

func (u *AccountUsecase) List(ctx context.Context, userID int64) ([]*domain.Account, error) {
	accounts, err := u.accounts.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	return accounts, nil
}
