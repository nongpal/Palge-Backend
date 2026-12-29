package port

import (
	"context"

	"github.com/nongpal/Palge-Backend/internal/domain"
)

// AccountRepository adalah kontrak akses data account yang dibutuhkan use case.
type AccountRepository interface {
	// TODO: sesuaikan signature/kontrak dengan kebutuhan use case (slice account lifecycle).
	Create(ctx context.Context, account *domain.Account) error
	GetByIDForUser(ctx context.Context, accountID, userID int64) (*domain.Account, error)
	ListByUserID(ctx context.Context, userID int64) ([]*domain.Account, error)
	// DeactivateAccount(ctx context.Context, )

	// intentional migration Deposit -> UpdateBalance, 
	// to be more Account spesific operation rather than using
	// "Deposit" that could be confused.
	// 
	// UpdateBalance has to be like "Deposit" in older API or Account
	// Method. if any needs to be update, this will be modify.
	// Keep this behavior like old "Deposit" but this is 
	// act as a usecase for easy short-term maintainence and understand.
	UpdateBalance(ctx context.Context, accountID, userID int64, amount int64)  (*domain.Account, error)
}
