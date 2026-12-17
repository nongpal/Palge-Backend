package usecase

import (
	"context"
	"testing"

	"github.com/nongpal/Palge-Backend/internal/domain"
)

type fakeAccountRepo struct {
	accountInput *domain.Account
	idInput      int64
	userIDInput  int64

	errReturn         error
	accountReturn     *domain.Account
	accountListReturn []*domain.Account

	createCount int
	getCount    int
	listCount   int
}

func (f *fakeAccountRepo) Create(ctx context.Context, account *domain.Account) error {
	f.createCount++
	f.accountInput = account
	return nil
}

func (f *fakeAccountRepo) GetByIDForUser(ctx context.Context, id, userID int64) (*domain.Account, error) {
	f.getCount++
	f.accountReturn = f.accountInput
	return f.accountReturn, nil
}

func (f *fakeAccountRepo) ListByUserID(ctx context.Context, userID int64) ([]*domain.Account, error) {
	f.listCount++
	return nil, nil
}

func TestAccountUsecase(t *testing.T) {
	t.Run("account creation", validAccountCreation)
}

func validAccountCreation(t *testing.T) {
	var uID int64 = 1
	ctx := context.Background()
	repo := &fakeAccountRepo{}
	uc := NewAccountUsecase(repo)

	acc, err := uc.Create(ctx, uID)
	if err != nil {
		t.Errorf("Expected `succeed`, got err = %v", err)
	}

	if acc == nil {
		t.Error("Expected `accounts`, not nil")
	}

	if uID != acc.UserID {
		t.Errorf("Expected = %d, got %d", uID, acc.UserID)
	}

	if acc.Balance != 0 {
		t.Errorf("[balance] Expected: %d, got %d", 0, acc.Balance)
	}

	if acc.Status != domain.StatusActive {
		t.Errorf("[status] Expected: %v, got %v", domain.StatusActive, acc.Status)
	}

	if repo.createCount != 1 {
		t.Errorf("[repo.createCount] Expected: %d, got %d", 1, repo.createCount)
	}
}
