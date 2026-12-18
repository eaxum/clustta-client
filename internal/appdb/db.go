package appdb

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

const busyTimeout = "5000"

// Open opens a local application catalog with connection-scoped SQLite options.
func Open(path string) (*sqlx.DB, error) {
	return open(path, "NORMAL")
}

// OpenDurable opens a database with durable commits.
func OpenDurable(path string) (*sqlx.DB, error) {
	return open(path, "FULL")
}

func open(path, synchronous string) (*sqlx.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(absolute), 0o700); err != nil {
		return nil, err
	}
	uri := url.URL{
		Scheme: "file",
		Path:   "/" + strings.TrimPrefix(filepath.ToSlash(absolute), "/"),
	}
	options := url.Values{
		"mode":          {"rwc"},
		"_journal_mode": {"WAL"},
		"_synchronous":  {synchronous},
		"_foreign_keys": {"on"},
		"_busy_timeout": {busyTimeout},
		"_txlock":       {"immediate"},
	}
	uri.RawQuery = options.Encode()
	db, err := sqlx.Open("sqlite3", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err = db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
