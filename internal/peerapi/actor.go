package peerapi

import "context"

type actorKey struct{}

// WithActor makes audit entries written under "admin" carry the real admin's name.
func WithActor(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, actorKey{}, name)
}
