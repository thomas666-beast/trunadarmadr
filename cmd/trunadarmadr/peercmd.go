package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"trunadarmadr/internal/config"
	"trunadarmadr/internal/crypto"
	"trunadarmadr/internal/peerapi"
	"trunadarmadr/internal/store"
)

func peerCmd(ctx context.Context, cfg config.Config, st *store.Store, args []string) {
	if len(args) == 0 {
		fmt.Println(usage)
		os.Exit(2)
	}

	if args[0] == "list" {
		peers, err := st.ListPeers(ctx)
		if err != nil {
			fail(err)
		}
		if len(peers) == 0 {
			fmt.Println("no peers")
		}
		for _, p := range peers {
			fmt.Printf("%-28s %-18s %s\n", p.Hostname, p.State, p.Fingerprint)
			if p.State == "incoming_pending" {
				fmt.Println("    verify this fingerprint with that company's admin, then: peer accept", p.Hostname)
			}
		}
		return
	}

	node, err := newNode(ctx, cfg, st)
	if err != nil {
		fail(err)
	}
	need := func(n int, usage string) {
		if len(args) != n {
			fail(errors.New("usage: " + usage))
		}
	}

	switch args[0] {
	case "request":
		if len(args) != 2 && len(args) != 3 {
			fail(errors.New("usage: peer request <host> [expected-fingerprint]"))
		}
		fp := ""
		if len(args) == 3 {
			fp = args[2]
		}
		if err := node.RequestPeering(ctx, args[1], fp); err != nil {
			fail(err)
		}
		fmt.Println("request delivered to", args[1])
		fmt.Println("our fingerprint (tell their admin):", crypto.Fingerprint(node.Keys.SignPub, node.Keys.EncPub))
		fmt.Println("their admin must run: peer accept", node.Host)
	case "accept":
		need(2, "peer accept <host>")
		if err := node.AdminAccept(ctx, args[1]); err != nil {
			fail(err)
		}
		fmt.Println("peering with", args[1], "is active")
	case "resend":
		need(2, "peer resend <host>")
		if err := node.ResendAccept(ctx, args[1]); err != nil {
			fail(err)
		}
		fmt.Println("peering with", args[1], "is active")
	case "reject":
		need(2, "peer reject <host>")
		if err := node.AdminReject(ctx, args[1]); err != nil {
			fail(err)
		}
		fmt.Println("rejected", args[1])
	case "revoke":
		need(2, "peer revoke <host>")
		err := node.Revoke(ctx, args[1])
		if errors.Is(err, peerapi.ErrNotNotified) {
			fmt.Println("revoked locally, but the other node could not be told:", err)
			return
		}
		if err != nil {
			fail(err)
		}
		fmt.Println("revoked", args[1])
	default:
		fmt.Println(usage)
		os.Exit(2)
	}
}
