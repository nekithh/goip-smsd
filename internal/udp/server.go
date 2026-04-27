package udp

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sync/atomic"
	"time"

	"github.com/sms-server/goip-sms/internal/authgoip"
	"github.com/sms-server/goip-sms/internal/config"
	"github.com/sms-server/goip-sms/internal/protocol"
	"github.com/sms-server/goip-sms/internal/storage"
)

// Server wraps the UDP read loop and handlers.
type Server struct {
	Addr  *net.UDPAddr
	Store *storage.Store
	Cfg   *config.Config
	Log   *slog.Logger
	up    atomic.Bool
}

// Bound returns true while the UDP socket is open and listening.
func (s *Server) Bound() bool { return s.up.Load() }

// ListenAndServe blocks until the context is cancelled. It is safe to run in a goroutine.
func (s *Server) ListenAndServe(ctx context.Context) error {
	c, err := net.ListenUDP("udp", s.Addr)
	if err != nil {
		return err
	}
	s.up.Store(true)
	defer c.Close()
	defer s.up.Store(false)
	go func() {
		<-ctx.Done()
		_ = c.Close()
	}()

	buf := make([]byte, 65535)
	s.Log.Info("udp listening", "addr", s.Addr.String())

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, raddr, err := c.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.Log.Warn("udp read", "err", err)
			continue
		}
		payload := buf[:n]
		text := protocol.ParseDatagram(payload)
		if s.Log.Enabled(ctx, slog.LevelDebug) {
			s.Log.Debug("udp recv", "from", raddr.String(), "bytes", n, "preview", protocol.MaskSecrets(truncate(text, 300)))
		}
		p := protocol.Handle(text)
		switch p.Kind {
		case protocol.KindReq:
			reply := []byte(protocol.RegReply(p.ReqNum))
			if _, err := c.WriteToUDP(reply, raddr); err != nil {
				s.Log.Warn("udp write reg", "err", err)
			} else {
				s.Log.Debug("req handled", "from", raddr, "req", p.ReqNum)
			}
			if p.ShouldFlush {
				_, _ = s.Store.FlushSpool(ctx)
			}
		case protocol.KindReceive:
			if err := s.handleReceive(ctx, c, raddr, p); err != nil {
				s.Log.Error("receive", "err", err, "recvid", p.Recvid)
			}
		default:
			s.Log.Warn("unknown datagram", "from", raddr, "preview", protocol.MaskSecrets(truncate(text, 200)))
		}
	}
}

func (s *Server) handleReceive(ctx context.Context, c *net.UDPConn, raddr *net.UDPAddr, p *protocol.ParseResult) error {
	r := p.Receive
	if !authgoip.OK(s.Cfg, r.GoipID, r.Pass) {
		s.Log.Warn("auth failed", "from", raddr, "recvid", r.Recvid, "id", r.GoipID)
		return nil
	}
	clientID := r.GoipID
	var ch *int
	if clientID != "" {
		ch = protocol.GSMChannelID(clientID)
	}
	now := time.Now().UTC()
	sms := &storage.InboundSMS{
		Recvid:       r.Recvid,
		GoipID:       r.GoipID,
		ClientID:     clientID,
		GSMChannelID: ch,
		Srcnum:       strPtrOrNil(r.Srcnum),
		Msg:          strPtrOrNil(r.Msg),
		ReceivedAt:   now.Format(time.RFC3339Nano),
		Raw:          r.Raw,
	}

	spath, err := storage.SpoolWrite(s.Store.Spool, ".", sms)
	if err != nil {
		return fmt.Errorf("spool: %w", err)
	}
	_, err = s.Store.InsertInbound(ctx, sms)
	if err != nil {
		s.Log.Error("db insert", "err", err, "recvid", sms.Recvid)
		return err
	}
	storage.SpoolRemove(spath)

	ack := []byte(protocol.ReceiveACK(sms.Recvid))
	if _, err := c.WriteToUDP(ack, raddr); err != nil {
		return err
	}
	if s.Log.Enabled(ctx, slog.LevelDebug) {
		s.Log.Debug("ack", "to", raddr, "recvid", sms.Recvid)
	}
	return nil
}

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
