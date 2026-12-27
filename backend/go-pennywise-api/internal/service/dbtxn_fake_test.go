package service

import "context"

// fakeDBTxn runs fn directly: unit tests have no database, so there is no
// transaction to open or join.
type fakeDBTxn struct{}

func (fakeDBTxn) Do(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }
