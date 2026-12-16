package port

import "context"

// Transactor runs a function inside an atomic database transaction.
// The transaction handle travels through ctx so repository adapters share it
// without leaking driver types into the application layer.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
