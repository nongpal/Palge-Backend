package port

import (
	"context"

	"github.com/nongpal/Palge-Backend/internal/domain"
)

// AccountRepository adalah kontrak akses data account yang dibutuhkan use case.
type AccountRepository interface {
	// TODO: sesuaikan signature/kontrak dengan kebutuhan use case (slice account lifecycle).
	Create(ctx context.Context, account *domain.Account) error
	GetByIDForUser(ctx context.Context, id, userID int64) (*domain.Account, error)
	ListByUserID(ctx context.Context, userID int64) ([]*domain.Account, error)
	// DeactivateAccount(ctx context.Context, )
}
