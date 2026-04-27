package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sms-server/goip-sms/internal/config"
	"github.com/sms-server/goip-sms/internal/sender"
	"github.com/sms-server/goip-sms/internal/storage"
	"github.com/sms-server/goip-sms/internal/version"
)

// UDPBound reports whether the UDP socket is up (for /healthz). Implemented by *udp.Server.
type UDPBound interface{ Bound() bool }

// NewMux builds HTTP handlers. If apiKey is empty, /api/* is not registered.
func NewMux(log *slog.Logger, st *storage.Store, cfg *config.Config, udp UDPBound, snd *sender.Client) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		dbOK := st.Ping(ctx) == nil
		outReady := cfg.Outbound.Enabled && snd != nil
		enc := json.NewEncoder(w)
		_ = enc.Encode(struct {
			OK                 bool   `json:"ok"`
			Version            string `json:"version"`
			DB                 bool   `json:"db_connected"`
			UDPBound           bool   `json:"udp_bound"`
			OutboundConfigured bool   `json:"outbound_configured"`
		}{
			OK:                 dbOK && (udp == nil || udp.Bound()),
			Version:            version.Version,
			DB:                 dbOK,
			UDPBound:           udp != nil && udp.Bound(),
			OutboundConfigured: outReady,
		})
	})
	if strings.TrimSpace(cfg.APIKey) != "" {
		mux.Handle("GET /api/v1/messages", apiAuth(cfg.APIKey, log, listHandler(st)))
		mux.Handle("GET /api/v1/messages/{recvid}", apiAuth(cfg.APIKey, log, getHandler(st)))
		mux.Handle("POST /api/v1/sms", apiAuth(cfg.APIKey, log, postSMSHandler(log, st, cfg, snd)))
		mux.Handle("GET /api/v1/sms/sent", apiAuth(cfg.APIKey, log, listOutboundHandler(st)))
	} else {
		log.Info("http api disabled (set API_KEY to enable /api/v1)")
	}
	return loggingMiddleware(log, mux)
}

type postBody struct {
	To      string `json:"to"`
	Message string `json:"message"`
}

func postSMSHandler(log *slog.Logger, st *storage.Store, cfg *config.Config, snd *sender.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !cfg.Outbound.Enabled || snd == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"outbound not configured; set OUTBOUND_ENABLED and OUTBOUND_HOST"}`))
			return
		}
		var body postBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid json"}`))
			return
		}
		to := strings.TrimSpace(body.To)
		msg := body.Message
		if to == "" || strings.TrimSpace(msg) == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"to and message are required"}`))
			return
		}
		if utf8.RuneCountInString(msg) > 8000 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"message too long"}`))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		res, err := snd.Send(ctx, to, msg)
		olog := storage.OutboundLog{Dest: to, Body: msg}
		if res != nil {
			olog.SessionID = res.SessionID
			olog.Transcript = storage.JoinTranscript(res.RawLines)
		}
		if err != nil {
			olog.Success = false
			et := err.Error()
			olog.Error = &et
			if e := st.InsertOutboundLog(ctx, olog); e != nil {
				log.Error("outbound log", "err", e)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(struct {
				Error   string `json:"error"`
				Details string `json:"details"`
			}{Error: "send failed", Details: err.Error()})
			return
		}
		olog.Success = true
		s1, s2, s3 := res.SendID, res.TelID, res.SMSNo
		olog.SendID, olog.TelID, olog.SMSNo = &s1, &s2, &s3
		if e := st.InsertOutboundLog(ctx, olog); e != nil {
			log.Error("outbound log", "err", e)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			OK     bool   `json:"ok"`
			SendID string `json:"send_id"`
			TelID  string `json:"tel_id"`
			SMSNo  string `json:"sms_no"`
			Raw    string `json:"raw_line"`
		}{
			OK:     true,
			SendID: res.SendID,
			TelID:  res.TelID,
			SMSNo:  res.SMSNo,
			Raw:    res.RawOKLine,
		})
	})
}

func listOutboundHandler(st *storage.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		rows, err := st.ListOutbound(r.Context(), limit, off)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"db"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Items []storage.OutboundRow `json:"items"`
		}{Items: rows})
	})
}

func apiAuth(key string, log *slog.Logger, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !checkAPIKey(r, key) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		h.ServeHTTP(w, r)
	})
}

func checkAPIKey(r *http.Request, want string) bool {
	if t := r.Header.Get("Authorization"); strings.HasPrefix(t, "Bearer ") {
		if subtleEq(strings.TrimSpace(strings.TrimPrefix(t, "Bearer ")), want) {
			return true
		}
	}
	if t := r.Header.Get("X-API-Key"); t != "" {
		return subtleEq(strings.TrimSpace(t), want)
	}
	return false
}

func subtleEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

func listHandler(st *storage.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		off, _ := strconv.Atoi(q.Get("offset"))
		var since *time.Time
		if s := q.Get("since"); s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				since = &t
			}
		}
		clientID := q.Get("client_id")
		rows, err := st.ListInbound(r.Context(), storage.InboundListParams{
			Limit: limit, Offset: off, Since: since, ClientID: clientID,
		})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"db"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		out := make([]messageSummary, 0, len(rows))
		for _, row := range rows {
			out = append(out, messageSummary{
				Recvid:       row.Recvid,
				ClientID:     row.ClientID,
				GSMChannelID: row.GSMChannelID,
				Srcnum:       row.Srcnum,
				Msg:          row.Msg,
				ReceivedAt:   row.ReceivedAt,
			})
		}
		_ = json.NewEncoder(w).Encode(struct {
			Messages []messageSummary `json:"messages"`
		}{Messages: out})
	})
}

type messageSummary struct {
	Recvid       string    `json:"recvid"`
	ClientID     *string   `json:"client_id"`
	GSMChannelID *int      `json:"gsm_channel_id"`
	Srcnum       *string   `json:"srcnum"`
	Msg          *string   `json:"msg"`
	ReceivedAt   time.Time `json:"received_at"`
}

func getHandler(st *storage.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.PathValue("recvid"))
		if id == "" {
			http.NotFound(w, r)
			return
		}
		row, err := st.GetInbound(r.Context(), id)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if row == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(row)
	})
}

func loggingMiddleware(log *slog.Logger, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			log.Info("http", "method", r.Method, "path", r.URL.Path, "remote", r.RemoteAddr)
		}
		h.ServeHTTP(w, r)
	})
}
