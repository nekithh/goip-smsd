package authgoip

import "github.com/sms-server/goip-sms/internal/config"

// OK returns true if the device id/password is allowed.
func OK(cfg *config.Config, goipID, pass string) bool {
	if cfg.Auth != config.AuthAllowlist {
		return true
	}
	want, found := cfg.Allowed[goipID]
	if !found {
		return false
	}
	if want == "" {
		return pass == ""
	}
	return want == pass
}
