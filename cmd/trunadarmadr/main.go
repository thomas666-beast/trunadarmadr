package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"

	"trunadarmadr/internal/config"
	"trunadarmadr/internal/crypto"
	"trunadarmadr/internal/store"
	"trunadarmadr/internal/users"
)

const usage = `usage:
  trunadarmadr migrate
  trunadarmadr keys
  trunadarmadr serve
  trunadarmadr user create <username> <user|admin>
  trunadarmadr user list
  trunadarmadr user disable <username>
  trunadarmadr peer list
  trunadarmadr peer request <host> [expected-fingerprint]
  trunadarmadr peer accept|reject|resend|revoke <host>`

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func main() {
	cfg := config.Load()
	ctx := context.Background()
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Println(usage)
		os.Exit(2)
	}

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fail(fmt.Errorf("db: %w", err))
	}
	defer st.Close()

	switch args[0] {
	case "migrate":
		if err := st.Migrate(ctx); err != nil {
			fail(err)
		}
		fmt.Println("migrations applied")
	case "keys":
		k, created, err := st.LoadOrCreateNodeKeys(ctx, cfg.KeyPassphrase)
		if err != nil {
			fail(err)
		}
		fmt.Println("node:       ", cfg.NodeHostname)
		fmt.Println("new keys:   ", created)
		fmt.Println("fingerprint:", crypto.Fingerprint(k.SignPub, k.EncPub))
	case "serve":
		if err := serve(ctx, cfg, st); err != nil {
			fail(err)
		}
	case "user":
		userCmd(ctx, st, args[1:])
	case "peer":
		peerCmd(ctx, cfg, st, args[1:])
	default:
		fmt.Println(usage)
		os.Exit(2)
	}
}

func userCmd(ctx context.Context, s *store.Store, args []string) {
	if len(args) == 0 {
		fmt.Println(usage)
		os.Exit(2)
	}
	switch args[0] {
	case "create":
		if len(args) != 3 {
			fail(errors.New("usage: user create <username> <user|admin>"))
		}
		pw := os.Getenv("TRUNA_NEW_PASSWORD")
		if pw == "" {
			pw = promptPassword()
		}
		u, err := users.Create(ctx, s, args[1], pw, args[2])
		if err != nil {
			fail(err)
		}
		fmt.Printf("created %s (%s) id=%d\n", u.Username, u.Role, u.ID)
	case "list":
		all, err := s.ListUsers(ctx)
		if err != nil {
			fail(err)
		}
		for _, u := range all {
			fmt.Printf("%-4d %-24s %-6s active=%v\n", u.ID, u.Username, u.Role, u.IsActive)
		}
	case "disable":
		if len(args) != 2 {
			fail(errors.New("usage: user disable <username>"))
		}
		name, err := users.NormalizeUsername(args[1])
		if err != nil {
			fail(err)
		}
		u, err := s.GetUserByName(ctx, name)
		if err != nil {
			fail(err)
		}
		if u == nil {
			fail(fmt.Errorf("no such user %q", name))
		}
		if err := s.SetUserActive(ctx, u.ID, false); err != nil {
			fail(err)
		}
		fmt.Println("disabled", name)
	default:
		fmt.Println(usage)
		os.Exit(2)
	}
}

func promptPassword() string {
	read := func(label string) string {
		fmt.Fprint(os.Stderr, label)
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			fail(err)
		}
		return string(b)
	}
	a := read("Password: ")
	if a != read("Repeat:   ") {
		fail(errors.New("passwords do not match"))
	}
	return a
}
