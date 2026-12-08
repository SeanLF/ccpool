package store

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	sqlite "modernc.org/sqlite"

	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/store/db"
)

//go:embed schema.sql
var schemaSQL string

type ReadState int

const (
	StateOK ReadState = iota
	StateCorrupt
	StateTransient
)

type Store struct {
	q     *db.Queries
	sqlDB *sql.DB
	path  string
}

const (
	sqliteCorrupt = 11
	sqliteNotADB  = 26
)

func Open() (*Store, ReadState) {
	path := paths.DB()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, StateTransient
	}
	s, st := openAt(path)
	if st == StateCorrupt {
		if err := quarantine(path); err != nil {
			return nil, StateCorrupt
		}
		s, st = openAt(path)
		if st == StateOK && s != nil {
			s.healFromBackup()
		}
	}
	return s, st
}

func (s *Store) healFromBackup() {
	restored := 0
	if bak := s.path + ".bak"; fileExists(bak) {
		if n, err := s.restoreHistoryFrom(bak); err != nil {
			restored = -1
		} else {
			restored = n
		}
	}
	_ = os.WriteFile(s.path+recoveredSuffix, []byte(strconv.Itoa(restored)), 0o644)
}

const recoveredSuffix = ".recovered"

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func RecoveryPending() (rows int, pending bool) {
	b, err := os.ReadFile(paths.DB() + recoveredSuffix)
	if err != nil {
		return 0, false
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n, true
}

func ClearRecoveryMark() {
	_ = os.Remove(paths.DB() + recoveredSuffix)
}

func openAt(path string) (*Store, ReadState) {
	dsn := (&url.URL{
		Scheme:   "file",
		Path:     path,
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)",
	}).String()
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, classify(err)
	}

	sqlDB.SetMaxOpenConns(1)

	if _, err := sqlDB.Exec(schemaSQL); err != nil {
		_ = sqlDB.Close()
		return nil, classify(err)
	}
	if err := migrate(sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, classify(err)
	}
	return &Store{q: db.New(sqlDB), sqlDB: sqlDB, path: path}, StateOK
}

const schemaVersion = 1

func migrate(dbc *sql.DB) error {
	var v int
	if err := dbc.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v >= schemaVersion {
		return nil
	}

	if v < 1 {
		has, err := hasColumn(dbc, "history", "ccusage_cost")
		if err != nil {
			return err
		}
		if !has {
			if _, err := dbc.Exec("ALTER TABLE history ADD COLUMN ccusage_cost REAL"); err != nil {
				return err
			}
		}
	}
	_, err := dbc.Exec("PRAGMA user_version = " + strconv.Itoa(schemaVersion))
	return err
}

func hasColumn(dbc *sql.DB, table, col string) (bool, error) {
	rows, err := dbc.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == col {
			return true, nil
		}
	}
	return false, rows.Err()
}

func classify(err error) ReadState {
	if err == nil {
		return StateOK
	}
	if e, ok := errors.AsType[*sqlite.Error](err); ok {
		switch e.Code() & 0xff {
		case sqliteCorrupt, sqliteNotADB:
			return StateCorrupt
		}
	}
	return StateTransient
}

func quarantine(path string) error {
	suffix := fmt.Sprintf(".corrupt-%d", time.Now().UnixNano())
	for _, side := range []string{path + "-wal", path + "-shm"} {
		if err := os.Rename(side, side+suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(side)
		}
	}
	if err := os.Rename(path, path+suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Store) Close() error {
	if s == nil || s.sqlDB == nil {
		return nil
	}
	return s.sqlDB.Close()
}
