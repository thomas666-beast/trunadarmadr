package store

import (
	"context"
	"testing"
)

func TestPeerAwaitingConfirmAllowed(t *testing.T) {
	s := freshStore(t)
	_, err := s.Pool.Exec(context.Background(),
		"INSERT INTO peers (hostname, state) VALUES ('x.com','awaiting_confirm')")
	if err != nil {
		t.Fatal(err)
	}
}
