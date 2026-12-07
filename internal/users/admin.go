package users

import (
	"context"
	"fmt"

	"trunadarmadr/internal/store"
)

// SetPassword replaces a user's password and ends all of their sessions.
func SetPassword(ctx context.Context, st *store.Store, username, password string) error {
	name, err := NormalizeUsername(username)
	if err != nil {
		return err
	}
	if len(password) < MinPasswordLen || len(password) > MaxPasswordLen {
		return fmt.Errorf("password must be %d-%d characters", MinPasswordLen, MaxPasswordLen)
	}
	u, err := st.GetUserByName(ctx, name)
	if err != nil {
		return err
	}
	if u == nil {
		return store.ErrNotFound
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	if err := st.SetUserPassword(ctx, u.ID, hash); err != nil {
		return err
	}
	return st.DeleteUserSessions(ctx, u.ID)
}
