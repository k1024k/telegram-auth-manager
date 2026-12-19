// Package telethonsession creates Telethon-compatible SQLite session data.
package telethonsession

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/tg"
	_ "modernc.org/sqlite"
)

// ValidateTemplatePath requires an absolute JSON template filename.
func ValidateTemplatePath(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("templatePath must be an absolute filename")
	}
	return nil
}

// Address resolves a usable endpoint for the stored home DC.
func Address(data *session.Data) (string, int, error) {
	if data == nil || data.DC <= 0 {
		return "", 0, errors.New("persisted session has an invalid DC")
	}
	if data.Addr != "" {
		host, portText, err := net.SplitHostPort(data.Addr)
		port, portErr := strconv.Atoi(portText)
		if err == nil && portErr == nil && net.ParseIP(host) != nil && port > 0 && port <= 65535 {
			return host, port, nil
		}
	}
	options := data.Config.DCOptions
	for pass := 0; pass < 2; pass++ {
		for _, option := range options {
			ip := net.ParseIP(option.IPAddress)
			if option.ID != data.DC || option.CDN || option.MediaOnly || option.TCPObfuscatedOnly ||
				ip == nil || option.Port <= 0 || option.Port > 65535 || (pass == 0 && ip.To4() == nil) {
				continue
			}
			return option.IPAddress, option.Port, nil
		}
	}
	if len(options) != 0 {
		return "", 0, errors.New("no usable address for persisted session DC")
	}
	var fallback []tg.DCOption
	if data.Config.TestMode {
		fallback = dcs.Test().Options
	} else {
		fallback = dcs.Prod().Options
	}
	for _, option := range fallback {
		ip := net.ParseIP(option.IPAddress)
		if option.ID == data.DC && !option.CDN && !option.MediaOnly && !option.TCPObfuscatedOnly &&
			ip != nil && ip.To4() != nil && option.Port > 0 && option.Port <= 65535 {
			return option.IPAddress, option.Port, nil
		}
	}
	return "", 0, errors.New("no usable address for persisted session DC")
}

// Export returns SQLite session data without retaining files.
func Export(ctx context.Context, dc int, host string, port int, key []byte) (sessionData []byte, resultErr error) {
	if dc <= 0 || net.ParseIP(host) == nil || port <= 0 || port > 65535 || len(key) != 256 {
		return nil, errors.New("invalid session data")
	}

	dir, err := os.MkdirTemp("", "telethon-export-")
	if err != nil {
		return nil, fmt.Errorf("create private export directory: %w", err)
	}
	temp := filepath.Join(dir, "export.session")
	defer func() {
		for _, name := range []string{temp + "-journal", temp + "-wal", temp + "-shm", temp} {
			if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				resultErr = errors.Join(resultErr, fmt.Errorf("clean up export temporary file: %w", err))
			}
		}
		if err := os.Remove(dir); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("clean up export temporary directory: %w", err))
		}
		if resultErr != nil {
			sessionData = nil
		}
	}()
	if err := protectDirectory(dir); err != nil {
		return nil, fmt.Errorf("protect export directory: %w", err)
	}
	f, err := os.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("create temporary session: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("close temporary session: %w", err)
	}
	if err := protectFile(temp); err != nil {
		return nil, fmt.Errorf("protect temporary session: %w", err)
	}
	if err := writeSQLite(ctx, temp, dc, host, port, key); err != nil {
		return nil, err
	}
	sessionData, err = os.ReadFile(temp)
	if err != nil {
		return nil, fmt.Errorf("read temporary session: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return sessionData, nil
}

// ExportJSON fills the given JSON template with an empty Secret and the
// hex-encoded authkey.
func ExportJSON(templatePath string, key []byte) ([]byte, error) {
	if err := ValidateTemplatePath(templatePath); err != nil {
		return nil, err
	}
	if len(key) != 256 {
		return nil, errors.New("invalid session key")
	}
	template, err := os.ReadFile(templatePath)
	if err != nil {
		return nil, fmt.Errorf("read JSON template: %w", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimPrefix(template, []byte{0xef, 0xbb, 0xbf}), &fields); err != nil || fields == nil {
		return nil, errors.New("JSON template must be an object")
	}
	fields["Secret"] = json.RawMessage(`""`)
	authKeyJSON, err := json.Marshal(hex.EncodeToString(key))
	if err != nil {
		return nil, errors.New("encode authorization key")
	}
	fields["authkey"] = authKeyJSON
	jsonData, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return nil, errors.New("encode JSON template")
	}
	return append(jsonData, '\n'), nil
}

func writeSQLite(ctx context.Context, path string, dc int, host string, port int, key []byte) (resultErr error) {
	uriPath := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		uriPath = "/" + uriPath
	}
	uri := url.URL{Scheme: "file", Path: uriPath, RawQuery: "mode=rw"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return fmt.Errorf("open SQLite session: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("close SQLite session: %w", err))
		}
	}()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin SQLite session: %w", err)
	}
	defer tx.Rollback()
	for _, query := range []string{
		`CREATE TABLE version (version INTEGER PRIMARY KEY)`,
		`CREATE TABLE sessions (dc_id INTEGER PRIMARY KEY, server_address TEXT, port INTEGER, auth_key BLOB, takeout_id INTEGER, tmp_auth_key BLOB)`,
		`CREATE TABLE entities (id INTEGER PRIMARY KEY, hash INTEGER NOT NULL, username TEXT, phone INTEGER, name TEXT, date INTEGER)`,
		`CREATE TABLE sent_files (md5_digest BLOB, file_size INTEGER, type INTEGER, id INTEGER, hash INTEGER, PRIMARY KEY(md5_digest, file_size, type))`,
		`CREATE TABLE update_state (id INTEGER PRIMARY KEY, pts INTEGER, qts INTEGER, date INTEGER, seq INTEGER)`,
		`INSERT INTO version VALUES (8)`,
	} {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("create SQLite session schema: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sessions VALUES (?, ?, ?, ?, NULL, ?)`, dc, host, port, key, []byte{}); err != nil {
		return fmt.Errorf("write SQLite session: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit SQLite session: %w", err)
	}
	return nil
}
