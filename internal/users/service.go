package users

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"trunadarmadr/internal/store"
)

var ErrInvalidCredentials = errors.New("invalid username or password")

var (
	dummyOnce sync.Once
	dummyHash string
)

// dummy lets unknown usernames cost the same time as wrong passwords.
func dummy() string {
	dummyOnce.Do(func() { dummyHash, _ = HashPassword("dummy-password-for-timing") })
	return dummyHash
}

func Create(ctx context.Context, st *store.Store, username, password, role string) (*store.User, error) {
	name, err := NormalizeUsername(username)
	if err != nil {
		return nil, err
	}
	if len(password) < MinPasswordLen || len(password) > MaxPasswordLen {
		return nil, fmt.Errorf("password must be %d-%d characters", MinPasswordLen, MaxPasswordLen)
	}
	if role != "user" && role != "admin" {
		return nil, errors.New(`role must be "user" or "admin"`)
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	return st.CreateUser(ctx, name, hash, role)
}

func Authenticate(ctx context.Context, st *store.Store, username, password string) (*store.User, error) {
	var u *store.User
	if name, err := NormalizeUsername(username); err == nil {
		found, err := st.GetUserByName(ctx, name)
		if err != nil {
			return nil, err
		}
		u = found
	}
	hash := dummy()
	if u != nil {
		hash = u.PassHash
	}
	ok := VerifyPassword(hash, password)
	if u == nil || !ok || !u.IsActive {
		return nil, ErrInvalidCredentials
	}
	return u, nil
}
