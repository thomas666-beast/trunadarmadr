package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func newMsg(uid int64, folder, subject string, at time.Time) *Message {
	return &Message{
		UserID: uid, Folder: folder, From: "bob@b.example", To: "alice@a.example",
		Subject: subject, Body: "body of " + subject, CreatedAt: at,
	}
}

func TestMessagesRoundTripAndOrder(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	alice, err := s.CreateUser(ctx, "alice", "h", "user")
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now().UTC().Truncate(time.Microsecond)
	for i, subj := range []string{"one", "two", "three"} {
		if _, err := s.InsertMessage(ctx, newMsg(alice.ID, "inbox", subj, t0.Add(time.Duration(i)*time.Second))); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.ListMessages(ctx, alice.ID, "inbox", 10, 0)
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %d items, err %v", len(list), err)
	}
	if list[0].Subject != "three" || list[2].Subject != "one" {
		t.Fatalf("wrong order: %v", []string{list[0].Subject, list[1].Subject, list[2].Subject})
	}
	page, _ := s.ListMessages(ctx, alice.ID, "inbox", 1, 1)
	if len(page) != 1 || page[0].Subject != "two" {
		t.Fatalf("bad page: %+v", page)
	}
	if n, _ := s.UnreadCount(ctx, alice.ID, "inbox"); n != 3 {
		t.Fatalf("unread = %d", n)
	}
	if err := s.MarkRead(ctx, alice.ID, list[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.UnreadCount(ctx, alice.ID, "inbox"); n != 2 {
		t.Fatalf("unread after read = %d", n)
	}
	full, err := s.GetMessage(ctx, alice.ID, list[0].ID)
	if err != nil || full == nil || full.Body != "body of three" || !full.IsRead {
		t.Fatalf("get: %+v err %v", full, err)
	}
}

func TestPreviewIsTruncated(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	u, _ := s.CreateUser(ctx, "alice", "h", "user")
	m := newMsg(u.ID, "inbox", "long", time.Now())
	m.Body = strings.Repeat("x", 500)
	s.InsertMessage(ctx, m)
	list, _ := s.ListMessages(ctx, u.ID, "inbox", 10, 0)
	if len(list) != 1 || len(list[0].Preview) != 140 {
		t.Fatalf("preview length wrong: %+v", list)
	}
}

func TestUsersCannotTouchEachOthersMail(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	alice, _ := s.CreateUser(ctx, "alice", "h", "user")
	bob, _ := s.CreateUser(ctx, "bob", "h", "user")
	id, err := s.InsertMessage(ctx, newMsg(alice.ID, "inbox", "secret", time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if m, err := s.GetMessage(ctx, bob.ID, id); m != nil || err != nil {
		t.Fatalf("bob read alice's message: %+v %v", m, err)
	}
	if err := s.MarkRead(ctx, bob.ID, id, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("MarkRead: %v", err)
	}
	if err := s.MoveMessage(ctx, bob.ID, id, "trash"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Move: %v", err)
	}
	if err := s.DeleteMessage(ctx, bob.ID, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete: %v", err)
	}
	if list, _ := s.ListMessages(ctx, bob.ID, "inbox", 10, 0); len(list) != 0 {
		t.Fatal("bob sees alice's inbox")
	}
}

func TestMoveAndDelete(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	u, _ := s.CreateUser(ctx, "alice", "h", "user")
	id, _ := s.InsertMessage(ctx, newMsg(u.ID, "inbox", "x", time.Now()))

	if err := s.MoveMessage(ctx, u.ID, id, "nowhere"); err == nil {
		t.Fatal("invalid folder accepted")
	}
	if err := s.DeleteMessage(ctx, u.ID, id); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListMessages(ctx, u.ID, "trash", 10, 0); len(list) != 1 {
		t.Fatal("message should be in trash")
	}
	if err := s.DeleteMessage(ctx, u.ID, id); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.GetMessage(ctx, u.ID, id); m != nil {
		t.Fatal("message should be gone")
	}
}

func TestInsertValidation(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	u, _ := s.CreateUser(ctx, "alice", "h", "user")

	bad := newMsg(u.ID, "bogus", "x", time.Now())
	if _, err := s.InsertMessage(ctx, bad); err == nil {
		t.Error("invalid folder accepted")
	}
	long := newMsg(u.ID, "inbox", strings.Repeat("s", MaxSubjectLen+1), time.Now())
	if _, err := s.InsertMessage(ctx, long); err == nil {
		t.Error("oversized subject accepted")
	}
	if m, err := s.GetMessage(ctx, u.ID, "not-a-uuid"); m != nil || err != nil {
		t.Errorf("bad id should give nil,nil: %v %v", m, err)
	}
	if err := s.MarkRead(ctx, u.ID, "not-a-uuid", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("bad id MarkRead: %v", err)
	}
}

func TestUsersStore(t *testing.T) {
	ctx := context.Background()
	s := freshStore(t)
	u, err := s.CreateUser(ctx, "alice", "h", "user")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, "alice", "h2", "admin"); !errors.Is(err, ErrUserExists) {
		t.Fatalf("duplicate: %v", err)
	}
	if err := s.SetUserActive(ctx, u.ID, false); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetUserByID(ctx, u.ID)
	if got == nil || got.IsActive {
		t.Fatalf("user should be inactive: %+v", got)
	}
	if err := s.SetUserActive(ctx, 99999, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing user: %v", err)
	}
	if none, err := s.GetUserByName(ctx, "nobody"); none != nil || err != nil {
		t.Fatalf("missing user should be nil,nil: %v %v", none, err)
	}
}
