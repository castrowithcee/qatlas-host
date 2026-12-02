package backup

import "context"

type spareKey struct{}

// WithSpare returns a context under which Create keeps the backup id whatever its retention says. The caller
// passes the backup of an update under observation, which a rollback of that update needs.
func WithSpare(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, spareKey{}, id)
}

func spareFrom(ctx context.Context) string {
	id, _ := ctx.Value(spareKey{}).(string)
	return id
}
