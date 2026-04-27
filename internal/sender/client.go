// Package sender implements the UDP client handshake to a GoIP gateway to submit an outbound SMS.
// Wire format: github.com/styryl/node-goip (lib/sms/socket-sms.js).
package sender

import (
	"context"
	crand "crypto/rand"
	"fmt"
	"math/big"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/sms-server/goip-sms/internal/protocol"
)

// Client sends SMS to a GoIP device listening on UDP (often port 9991; configure on the device).
type Client struct {
	Addr    *net.UDPAddr
	Pass    string
	Timeout time.Duration
	mu      sync.Mutex
}

// Result is the parsed device response to the SEND step.
type Result struct {
	SessionID int
	SendID    string
	TelID     string
	SMSNo     string
	RawOKLine string
	RawLines  []string
}

// Send runs the 4-step handshake. The method is serialized per Client (mutex).
func (c *Client) Send(ctx context.Context, destNumber, text string) (*Result, error) {
	if c == nil || c.Addr == nil {
		return nil, fmt.Errorf("sender: not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.Timeout <= 0 {
		c.Timeout = 8 * time.Second
	}

	sid, err := randomSessionID()
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, c.Addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	lines, err := c.handshake(ctx, conn, sid, destNumber, text)
	if err != nil {
		return nil, err
	}

	res := &Result{SessionID: sid, RawLines: lines}
	for _, l := range lines {
		if protocol.ResponseHasPrefix(l, "OK", sid) {
			res.RawOKLine = l
			parts := strings.Fields(strings.TrimSpace(l))
			if len(parts) >= 4 {
				res.SendID, res.TelID, res.SMSNo = parts[1], parts[2], parts[3]
			}
			break
		}
	}
	if res.RawOKLine == "" {
		return nil, fmt.Errorf("goip: no OK %d line in %q", sid, lines)
	}
	return res, nil
}

func randomSessionID() (int, error) {
	n, err := crand.Int(crand.Reader, big.NewInt(90000))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()) + 10000, nil
}

func (c *Client) handshake(ctx context.Context, conn *net.UDPConn, sid int, phone, text string) ([]string, error) {
	dl := c.Timeout
	var lines []string
	send := func(s string) error {
		_, err := conn.Write([]byte(s + "\n"))
		return err
	}
	read := func() (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		_ = conn.SetReadDeadline(time.Now().Add(dl))
		buf := make([]byte, 65536)
		n, err := conn.Read(buf)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(buf[:n])), nil
	}

	// 1) MSG
	if err := send(protocol.BuildSendMSG(sid, text)); err != nil {
		return nil, err
	}
	s, err := read()
	if err != nil {
		return nil, err
	}
	lines = append(lines, s)
	if protocol.IsErrorResponse(s, sid) {
		return lines, fmt.Errorf("goip: %s", s)
	}
	if !protocol.ResponseHasPrefix(s, "PASSWORD", sid) {
		return lines, fmt.Errorf("goip: want PASSWORD %d, got %q", sid, s)
	}

	// 2) PASSWORD
	if err := send(protocol.BuildSendPassword(sid, c.Pass)); err != nil {
		return nil, err
	}
	s, err = read()
	if err != nil {
		return nil, err
	}
	lines = append(lines, s)
	if protocol.IsErrorResponse(s, sid) {
		return lines, fmt.Errorf("goip: %s", s)
	}
	if !protocol.ResponseHasPrefix(s, "SEND", sid) {
		return lines, fmt.Errorf("goip: want SEND %d, got %q", sid, s)
	}

	// 3) SEND
	if err := send(protocol.BuildSendNumber(sid, phone)); err != nil {
		return nil, err
	}
	s, err = read()
	if err != nil {
		return nil, err
	}
	lines = append(lines, s)
	if protocol.IsErrorResponse(s, sid) {
		return lines, fmt.Errorf("goip: %s", s)
	}
	if !protocol.ResponseHasPrefix(s, "OK", sid) {
		return lines, fmt.Errorf("goip: want OK %d, got %q", sid, s)
	}

	// 4) DONE
	if err := send(protocol.BuildSendDone(sid)); err != nil {
		return nil, err
	}
	s, err = read()
	if err != nil {
		return nil, err
	}
	lines = append(lines, s)
	if protocol.IsErrorResponse(s, sid) {
		return lines, fmt.Errorf("goip: %s", s)
	}
	if !protocol.ResponseHasPrefix(s, "DONE", sid) {
		return lines, fmt.Errorf("goip: want DONE %d, got %q", sid, s)
	}
	return lines, nil
}
