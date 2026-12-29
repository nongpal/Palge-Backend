package port

import "context"

type TxManager interface {
	WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error
}
