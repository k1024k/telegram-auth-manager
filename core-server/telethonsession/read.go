package telethonsession

import (
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/gotd/td/crypto"
	"github.com/gotd/td/session"
)

// ReadSQLiteBytes reads a Telethon SQLite session from in-memory bytes.
func ReadSQLiteBytes(data []byte) (*session.Data, error) {
	dir, err := os.MkdirTemp("", "telethon-session-")
	if err != nil {
		return nil, fmt.Errorf("create temporary directory: %w", err)
	}
	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "session.session")
	if err := os.WriteFile(path, data, 0600); err != nil {
		return nil, fmt.Errorf("write temporary session: %w", err)
	}
	return ReadSQLite(path)
}

// ReadSQLite reads a Telethon SQLite session file and returns its stored data.
func ReadSQLite(path string) (*session.Data, error) {
	uriPath := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		uriPath = "/" + uriPath
	}
	uri := url.URL{Scheme: "file", Path: uriPath, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, fmt.Errorf("open Telethon session: %w", err)
	}
	defer db.Close()

	var (
		dcID    int
		address string
		port    int
		authKey []byte
	)
	if err := db.QueryRow(`SELECT dc_id, server_address, port, auth_key FROM sessions LIMIT 1`).
		Scan(&dcID, &address, &port, &authKey); err != nil {
		return nil, fmt.Errorf("read Telethon session: %w", err)
	}
	if len(authKey) != len(crypto.Key{}) {
		return nil, fmt.Errorf("Telethon session auth key has invalid length %d", len(authKey))
	}

	var key crypto.Key
	copy(key[:], authKey)
	keyID := key.ID()

	data := &session.Data{
		DC:        dcID,
		AuthKey:   append([]byte(nil), authKey...),
		AuthKeyID: keyID[:],
	}
	if address != "" && port > 0 {
		data.Addr = net.JoinHostPort(address, strconv.Itoa(port))
	}
	return data, nil
}
