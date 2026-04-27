package storage

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// OutboundRow is a stored outgoing SMS attempt.
type OutboundRow struct {
	ID        int64     `json:"id"`
	SessionID int       `json:"session_id"`
	Dest      string    `json:"dest"`
	Body      string    `json:"body"`
	Success   bool      `json:"success"`
	ErrorText *string   `json:"error,omitempty"`
	SendID    *string   `json:"send_id,omitempty"`
	TelID     *string   `json:"tel_id,omitempty"`
	SMSNo     *string   `json:"sms_no,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// InsertOutboundLog records an API-initiated send (success or failure).
func (s *Store) InsertOutboundLog(ctx context.Context, o OutboundLog) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO outbound_sms (session_id, dest, body, success, error_text, send_id, tel_id, sms_no, raw_transcript)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, o.SessionID, o.Dest, o.Body, o.Success, o.Error, o.SendID, o.TelID, o.SMSNo, o.Transcript)
	return err
}

// OutboundLog is input for InsertOutbound.
type OutboundLog struct {
	SessionID            int
	Dest, Body           string
	Success              bool
	Error                *string
	SendID, TelID, SMSNo *string
	Transcript           string
}

// ListOutbound returns recent outgoing rows.
func (s *Store) ListOutbound(ctx context.Context, limit, offset int) ([]OutboundRow, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, session_id, dest, body, success, error_text, send_id, tel_id, sms_no, created_at
		FROM outbound_sms
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OutboundRow
	for rows.Next() {
		var r OutboundRow
		var errN sql.NullString
		var s1, s2, s3 sql.NullString
		if err := rows.Scan(&r.ID, &r.SessionID, &r.Dest, &r.Body, &r.Success, &errN, &s1, &s2, &s3, &r.CreatedAt); err != nil {
			return nil, err
		}
		if errN.Valid {
			s := errN.String
			r.ErrorText = &s
		}
		if s1.Valid {
			s := s1.String
			r.SendID = &s
		}
		if s2.Valid {
			s := s2.String
			r.TelID = &s
		}
		if s3.Valid {
			s := s3.String
			r.SMSNo = &s
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// JoinTranscript is a small helper for logging.
func JoinTranscript(lines []string) string {
	return strings.Join(lines, "\n")
}
