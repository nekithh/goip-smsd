package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SpoolWrite writes an atomic JSON file under spoolDir as {recvid}.json.
func SpoolWrite(spoolDir, tmpPrefix string, sms *InboundSMS) (finalPath string, err error) {
	if err := os.MkdirAll(spoolDir, 0o755); err != nil {
		return "", err
	}
	ms := time.Now().UnixMilli()
	if tmpPrefix == "" {
		tmpPrefix = "."
	}
	tmp := filepath.Join(spoolDir, fmt.Sprintf("%s%s.%d.tmp", tmpPrefix, sms.Recvid, ms))
	final := filepath.Join(spoolDir, sms.Recvid+".json")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(sms); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return final, nil
}

// SpoolList returns paths of *.json in spool (non-recursive).
func SpoolList(spoolDir string) ([]string, error) {
	entries, err := os.ReadDir(spoolDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		out = append(out, filepath.Join(spoolDir, e.Name()))
	}
	return out, nil
}

// SpoolLoad decodes a JSON spool file.
func SpoolLoad(path string) (*InboundSMS, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sms InboundSMS
	if err := json.Unmarshal(b, &sms); err != nil {
		return nil, err
	}
	return &sms, nil
}

// SpoolRemove deletes a spool file (ignore missing).
func SpoolRemove(path string) {
	_ = os.Remove(path)
}
