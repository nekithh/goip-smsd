package storage

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store is PostgreSQL + spool path.
type Store struct {
	Pool  *pgxpool.Pool
	Spool string
}

// InsertInbound runs INSERT ... ON CONFLICT DO NOTHING. Returns true if a row was inserted.
func (s *Store) InsertInbound(ctx context.Context, sms *InboundSMS) (inserted bool, err error) {
	if sms.Recvid == "" {
		return false, errors.New("empty recvid")
	}
	rt, err := parseReceivedAt(sms.ReceivedAt)
	if err != nil {
		return false, fmt.Errorf("received_at: %w", err)
	}
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO inbound_sms (recvid, client_id, gsm_channel_id, srcnum, msg, received_at, raw)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (recvid) DO NOTHING
	`, sms.Recvid, nullIfEmpty(sms.ClientID), sms.GSMChannelID, sms.Srcnum, sms.Msg, rt, sms.Raw)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// FlushSpool loads all .json from spool, inserts in one transaction, then removes files in order (legacy behavior).
func (s *Store) FlushSpool(ctx context.Context) (n int, err error) {
	paths, err := SpoolList(s.Spool)
	if err != nil {
		return 0, err
	}
	if len(paths) == 0 {
		return 0, nil
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, p := range paths {
		sms, err := SpoolLoad(p)
		if err != nil {
			return n, err
		}
		ins, err := insertInboundTx(ctx, tx, sms)
		if err != nil {
			return n, err
		}
		if ins {
			n++
		}
		SpoolRemove(p)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return n, nil
}

func parseReceivedAt(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, s)
}

func insertInboundTx(ctx context.Context, tx pgx.Tx, sms *InboundSMS) (bool, error) {
	rt, err := parseReceivedAt(sms.ReceivedAt)
	if err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO inbound_sms (recvid, client_id, gsm_channel_id, srcnum, msg, received_at, raw)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (recvid) DO NOTHING
	`, sms.Recvid, nullIfEmpty(sms.ClientID), sms.GSMChannelID, sms.Srcnum, sms.Msg, rt, sms.Raw)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// InboundListParams filters list queries.
type InboundListParams struct {
	Limit    int
	Offset   int
	Since    *time.Time
	ClientID string
}

// ListInbound returns recent rows, newest first.
func (s *Store) ListInbound(ctx context.Context, p InboundListParams) ([]InboundRow, error) {
	if p.Limit <= 0 {
		p.Limit = 50
	}
	if p.Limit > 500 {
		p.Limit = 500
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	n := 1
	q := `SELECT recvid, client_id, gsm_channel_id, srcnum, msg, received_at, raw FROM inbound_sms WHERE 1=1`
	var args []any
	if p.Since != nil {
		q += " AND received_at >= $" + strconv.Itoa(n)
		n++
		args = append(args, *p.Since)
	}
	if p.ClientID != "" {
		q += " AND client_id = $" + strconv.Itoa(n)
		n++
		args = append(args, p.ClientID)
	}
	q += " ORDER BY received_at DESC"
	q += " LIMIT $" + strconv.Itoa(n)
	args = append(args, p.Limit)
	n++
	q += " OFFSET $" + strconv.Itoa(n)
	args = append(args, p.Offset)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []InboundRow
	for rows.Next() {
		var r InboundRow
		if err := rows.Scan(&r.Recvid, &r.ClientID, &r.GSMChannelID, &r.Srcnum, &r.Msg, &r.ReceivedAt, &r.Raw); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// InboundRow is a DB row for API output.
type InboundRow struct {
	Recvid       string    `json:"recvid"`
	ClientID     *string   `json:"client_id"`
	GSMChannelID *int      `json:"gsm_channel_id"`
	Srcnum       *string   `json:"srcnum"`
	Msg          *string   `json:"msg"`
	ReceivedAt   time.Time `json:"received_at"`
	Raw          string    `json:"raw,omitempty"`
}

// GetInbound returns one message by recvid.
func (s *Store) GetInbound(ctx context.Context, recvid string) (*InboundRow, error) {
	var r InboundRow
	err := s.Pool.QueryRow(ctx, `
		SELECT recvid, client_id, gsm_channel_id, srcnum, msg, received_at, raw
		FROM inbound_sms WHERE recvid = $1
	`, recvid).Scan(&r.Recvid, &r.ClientID, &r.GSMChannelID, &r.Srcnum, &r.Msg, &r.ReceivedAt, &r.Raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &r, nil
}

// Ping returns nil if the pool can reach the server.
func (s *Store) Ping(ctx context.Context) error {
	return s.Pool.Ping(ctx)
}
