// UDP send handshake (outbound) — matches GoIP / HyberTone behaviour implemented by
// common clients (e.g. github.com/styryl/node-goip lib/sms/socket-sms.js):
//
//	MSG <id> <len> <text>\n
//	→ expect prefix "PASSWORD <id>"
//	PASSWORD <id> <password>\n
//	→ expect prefix "SEND <id>"
//	SEND <id> 1 <phone>\n
//	→ expect prefix "OK <id>"
//	DONE <id>\n
//	→ expect prefix "DONE <id>"
package protocol

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	// MaxSendBodyJSUnits mirrors socket-sms.js: message.substr(0, 3000) using JS .length.
	MaxSendBodyJSUnits = 3000
)

// JSStrLen is the JavaScript String.prototype.length (UTF-16 code units) for a Go string.
func JSStrLen(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// TruncateToJSMax returns s truncated to the first n UTF-16 code units (JS semantics).
func TruncateToJSMax(s string, n int) string {
	if JSStrLen(s) <= n {
		return s
	}
	p := 0
	seen := 0
	for p < len(s) {
		r, w := utf8.DecodeRuneInString(s[p:])
		cost := 1
		if r > 0xFFFF {
			cost = 2
		}
		if seen+cost > n {
			break
		}
		seen += cost
		p += w
	}
	return s[:p]
}

// BuildSendMSG builds the first line (no trailing newline in return value — sender adds it).
func BuildSendMSG(sessionID int, text string) string {
	body := TruncateToJSMax(text, MaxSendBodyJSUnits)
	return fmt.Sprintf("MSG %d %d %s", sessionID, JSStrLen(body), body)
}

// BuildSendPassword builds the second line.
func BuildSendPassword(sessionID int, password string) string {
	return fmt.Sprintf("PASSWORD %d %s", sessionID, password)
}

// BuildSendNumber builds the third line (flags "1" as in node-goip).
func BuildSendNumber(sessionID int, phone string) string {
	return fmt.Sprintf("SEND %d 1 %s", sessionID, phone)
}

// BuildSendDone builds the fourth line.
func BuildSendDone(sessionID int) string {
	return fmt.Sprintf("DONE %d", sessionID)
}

// ResponseHasPrefix returns true if msg starts with `kind sessionID` (e.g. "OK 12345").
func ResponseHasPrefix(msg, kind string, sessionID int) bool {
	p := fmt.Sprintf("%s %d", kind, sessionID)
	s := strings.TrimSpace(msg)
	if !strings.HasPrefix(s, p) {
		return false
	}
	if len(s) == len(p) {
		return true
	}
	// require boundary after session id
	if len(s) > len(p) {
		return s[len(p)] == ' '
	}
	return true
}

// IsErrorResponse is true for an ERROR <id> ... line.
func IsErrorResponse(msg string, sessionID int) bool {
	return ResponseHasPrefix(msg, "ERROR", sessionID)
}
