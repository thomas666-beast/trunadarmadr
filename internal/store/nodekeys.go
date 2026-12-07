package store

import (
	"bytes"
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"trunadarmadr/internal/crypto"
)

func (s *Store) loadActiveKeys(ctx context.Context, passphrase string) (*crypto.NodeKeys, error) {
	var signPub, signPrivEnc, encPub, encPrivEnc []byte
	err := s.Pool.QueryRow(ctx,
		`SELECT sign_pub, sign_priv, enc_pub, enc_priv FROM node_keys WHERE is_active`).
		Scan(&signPub, &signPrivEnc, &encPub, &encPrivEnc)
	if err != nil {
		return nil, err
	}
	signPriv, err := crypto.Unprotect(passphrase, signPrivEnc)
	if err != nil {
		return nil, err
	}
	encPriv, err := crypto.Unprotect(passphrase, encPrivEnc)
	if err != nil {
		return nil, err
	}
	k, err := crypto.FromPrivateBytes(signPriv, encPriv)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(k.SignPub, signPub) || !bytes.Equal(k.EncPub.Bytes(), encPub) {
		return nil, errors.New("stored public keys do not match private keys")
	}
	return k, nil
}

// LoadOrCreateNodeKeys returns the active keys, creating them on first run.
func (s *Store) LoadOrCreateNodeKeys(ctx context.Context, passphrase string) (*crypto.NodeKeys, bool, error) {
	k, err := s.loadActiveKeys(ctx, passphrase)
	if err == nil {
		return k, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}

	nk, err := crypto.Generate()
	if err != nil {
		return nil, false, err
	}
	signPriv, encPriv := nk.PrivateBytes()
	signEnc, err := crypto.Protect(passphrase, signPriv)
	if err != nil {
		return nil, false, err
	}
	encEnc, err := crypto.Protect(passphrase, encPriv)
	if err != nil {
		return nil, false, err
	}

	tag, err := s.Pool.Exec(ctx,
		`INSERT INTO node_keys (sign_pub, sign_priv, enc_pub, enc_priv)
		 VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`,
		[]byte(nk.SignPub), signEnc, nk.EncPub.Bytes(), encEnc)
	if err != nil {
		return nil, false, err
	}
	created := tag.RowsAffected() == 1

	k, err = s.loadActiveKeys(ctx, passphrase)
	if err != nil {
		return nil, false, err
	}
	return k, created, nil
}
