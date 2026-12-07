package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrStateConflict = errors.New("peer row missing, already exists, or in unexpected state")

type Peer struct {
	ID                  int64
	Hostname            string
	State               string
	Role                string
	PeerSignPub         []byte
	PeerEncPub          []byte
	Fingerprint         string
	ExpectedFingerprint string
	RecordJSON          []byte
	RecordHash          []byte
	LocalSig            []byte
	PeerSig             []byte
	CreatedAt           time.Time
	UpdatedAt           time.Time
	QuotaPerHour        int // 0 = node default
}

const peerCols = `id, hostname, state, COALESCE(role,''), peer_sign_pub, peer_enc_pub,
	COALESCE(fingerprint,''), COALESCE(expected_fingerprint,''), record_json, record_hash,
	local_sig, peer_sig, created_at, updated_at, COALESCE(quota_per_hour,0)`

func scanPeer(row pgx.Row) (*Peer, error) {
	var p Peer
	err := row.Scan(&p.ID, &p.Hostname, &p.State, &p.Role, &p.PeerSignPub, &p.PeerEncPub,
		&p.Fingerprint, &p.ExpectedFingerprint, &p.RecordJSON, &p.RecordHash,
		&p.LocalSig, &p.PeerSig, &p.CreatedAt, &p.UpdatedAt, &p.QuotaPerHour)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// GetPeerByHost returns (nil, nil) when there is no such peer.
func (s *Store) GetPeerByHost(ctx context.Context, host string) (*Peer, error) {
	return scanPeer(s.Pool.QueryRow(ctx, `SELECT `+peerCols+` FROM peers WHERE hostname=$1`, host))
}

func (s *Store) GetPeerByRecordHash(ctx context.Context, hash []byte) (*Peer, error) {
	return scanPeer(s.Pool.QueryRow(ctx, `SELECT `+peerCols+` FROM peers WHERE record_hash=$1`, hash))
}

func (s *Store) ListPeers(ctx context.Context) ([]*Peer, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+peerCols+` FROM peers ORDER BY hostname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Peer
	for rows.Next() {
		p, err := scanPeer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PutPeer inserts (expect == "") or updates a peer only if it is still in state expect.
func (s *Store) PutPeer(ctx context.Context, p *Peer, expect string) error {
	var affected int64
	if expect == "" {
		tag, err := s.Pool.Exec(ctx, `
			INSERT INTO peers (hostname, state, role, peer_sign_pub, peer_enc_pub, fingerprint,
				expected_fingerprint, record_json, record_hash, local_sig, peer_sig)
			VALUES ($1, $2, NULLIF($3::text,''), $4, $5, NULLIF($6::text,''), NULLIF($7::text,''), $8, $9, $10, $11)
			ON CONFLICT (hostname) DO NOTHING`,
			p.Hostname, p.State, p.Role, p.PeerSignPub, p.PeerEncPub, p.Fingerprint,
			p.ExpectedFingerprint, p.RecordJSON, p.RecordHash, p.LocalSig, p.PeerSig)
		if err != nil {
			return err
		}
		affected = tag.RowsAffected()
	} else {
		tag, err := s.Pool.Exec(ctx, `
			UPDATE peers SET state=$2, role=NULLIF($3::text,''), peer_sign_pub=$4, peer_enc_pub=$5,
				fingerprint=NULLIF($6::text,''), expected_fingerprint=NULLIF($7::text,''),
				record_json=$8, record_hash=$9, local_sig=$10, peer_sig=$11, updated_at=now()
			WHERE hostname=$1 AND state=$12`,
			p.Hostname, p.State, p.Role, p.PeerSignPub, p.PeerEncPub, p.Fingerprint,
			p.ExpectedFingerprint, p.RecordJSON, p.RecordHash, p.LocalSig, p.PeerSig, expect)
		if err != nil {
			return err
		}
		affected = tag.RowsAffected()
	}
	if affected != 1 {
		return ErrStateConflict
	}
	return nil
}
