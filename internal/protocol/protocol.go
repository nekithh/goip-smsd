// Package protocol implements the GoIP UDP text protocol: inbound (RECEIVE, req) and
// outbound send wire (MSG, PASSWORD, …) helpers used by the sender client.
package protocol

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Regexes aligned with the legacy Python server.
var (
	reqRE        = regexp.MustCompile(`(?:^|;)req:(\d+)(?:;|$)`)
	receiveRE    = regexp.MustCompile(`(?s)^RECEIVE:([^;]+);(.*)$`)
	gsmChannelRE = regexp.MustCompile(`_(\d+)$`)
	secretMaskRE = regexp.MustCompile(`(?i)(pass:)[^;]*`)
)

// Kind describes the parsed datagram.
type Kind int

const (
	KindUnknown Kind = iota
	KindReq
	KindReceive
)

// ParseResult is the outcome of ParseDatagram.
type ParseResult struct {
	Kind        Kind
	ReqNum      string
	ShouldFlush bool // n % 10 == 0 for req

	Recvid  string
	Receive *Receive
}

// Receive is a parsed RECEIVE message.
type Receive struct {
	Recvid string
	GoipID string
	Pass   string
	Srcnum string
	Msg    string
	Raw    string
	KV     map[string]string
}

// ParseDatagram decodes a single UDP payload as UTF-8 (invalid sequences become \uFFFD).
func ParseDatagram(data []byte) (text string) {
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

// Handle parses a message and may fill ReqNum or Receive.
func Handle(text string) *ParseResult {
	if m := reqRE.FindStringSubmatch(text); m != nil {
		n := m[1]
		flush := false
		if v, err := strconv.Atoi(n); err == nil && v%10 == 0 {
			flush = true
		}
		return &ParseResult{Kind: KindReq, ReqNum: n, ShouldFlush: flush}
	}
	if m := receiveRE.FindStringSubmatch(text); m != nil {
		rec := strings.TrimSpace(m[1])
		tail := m[2]
		kv := parseKV(tail)
		r := &Receive{
			Recvid: rec,
			GoipID: kv["id"],
			Pass:   kv["pass"],
			Srcnum: kv["srcnum"],
			Raw:    text,
			KV:     kv,
		}
		if msg, ok := kv["msg"]; ok {
			if dec, err := url.PathUnescape(msg); err == nil {
				r.Msg = dec
			} else {
				r.Msg = msg
			}
		}
		return &ParseResult{Kind: KindReceive, Recvid: rec, Receive: r}
	}
	return &ParseResult{Kind: KindUnknown}
}

// RegReply is the keep-alive / register response.
func RegReply(reqNum string) string {
	return fmt.Sprintf("reg:%s;status:0;", reqNum)
}

// ReceiveACK is the success acknowledgement after persisting the SMS.
func ReceiveACK(recvid string) string {
	return fmt.Sprintf("RECEIVE %s OK", recvid)
}

func parseKV(tail string) map[string]string {
	d := make(map[string]string)
	for _, part := range strings.Split(tail, ";") {
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		d[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return d
}

// GSMChannelID extracts the trailing _N from a GoIP client id, if present.
func GSMChannelID(clientID string) *int {
	if clientID == "" {
		return nil
	}
	m := gsmChannelRE.FindStringSubmatch(clientID)
	if m == nil {
		return nil
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return nil
	}
	return &n
}

// MaskSecrets masks pass: values in logs (same idea as Python).
func MaskSecrets(s string) string {
	return secretMaskRE.ReplaceAllString(s, "${1}***")
}
