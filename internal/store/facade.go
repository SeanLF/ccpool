package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/store/db"
)

type HistoryRow struct {
	T        int64
	Wk       float64
	WkReset  *int64
	Ses      *float64
	SesReset *int64
	Cost     *float64
	Session  *string

	CcusageCost *float64
}

type EnvRow struct {
	T     int64
	Value float64
	Reset sql.NullInt64
}

const weeklyCutoffDays = 14

func envCutoff(now int64) int64 { return now - weeklyCutoffDays*86400 }

func (s *Store) AppendHistory(r HistoryRow) error {
	return s.q.AppendHistory(context.Background(), appendParams(r))
}

func (s *Store) CaptureAndAppend(session string, capturedAt int64, payload []byte, r HistoryRow) error {
	ctx := context.Background()
	tx, err := s.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	qtx := s.q.WithTx(tx)
	if err := qtx.PutSnapshot(ctx, db.PutSnapshotParams{Session: session, CapturedAt: capturedAt, Payload: string(payload)}); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := qtx.AppendHistory(ctx, appendParams(r)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Store) LastSessionRow(sid *string) (*HistoryRow, ReadState) {
	var arg any
	if sid != nil {
		arg = *sid
	}
	row, err := s.q.LastSessionRow(context.Background(), arg)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, StateOK
		}
		return nil, classify(err)
	}
	return historyRowFromDB(row), StateOK
}

func (s *Store) EnvelopeWeekly(now int64) ([]EnvRow, ReadState) {
	rows, err := s.q.EnvelopeWeekly(context.Background(), envCutoff(now))
	if err != nil {
		return nil, classify(err)
	}
	out := make([]EnvRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, EnvRow{T: r.T, Value: r.Running, Reset: nullInt64FromAny(r.Reset)})
	}
	return out, StateOK
}

func (s *Store) EnvelopeFiveHour(now int64) ([]EnvRow, ReadState) {
	rows, err := s.q.EnvelopeFiveHour(context.Background(), envCutoff(now))
	if err != nil {
		return nil, classify(err)
	}
	out := make([]EnvRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, EnvRow{T: r.T, Value: r.Running, Reset: nullInt64FromAny(r.Reset)})
	}
	return out, StateOK
}

type WkPoint struct {
	Bnd    int64
	Minute int64
	Wk     float64
}

func (s *Store) WkPoints() ([]WkPoint, ReadState) {
	rows, err := s.q.WkPoints(context.Background())
	if err != nil {
		return nil, classify(err)
	}
	out := make([]WkPoint, 0, len(rows))
	for _, r := range rows {
		out = append(out, WkPoint{Bnd: r.Bnd, Minute: r.Minute, Wk: r.Mx})
	}
	return out, StateOK
}

func (s *Store) PutSnapshot(session string, capturedAt int64, payload []byte) error {
	return s.q.PutSnapshot(context.Background(), db.PutSnapshotParams{Session: session, CapturedAt: capturedAt, Payload: string(payload)})
}

func (s *Store) Snapshots() ([]map[string]any, ReadState) {
	rows, err := s.q.Snapshots(context.Background())
	if err != nil {
		return nil, classify(err)
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m := rb.ParseObject([]byte(r.Payload))
		if m == nil {
			continue
		}
		if _, ok := m["captured_at"]; !ok {
			m["captured_at"] = intNum(r.CapturedAt)
		}
		out = append(out, m)
	}
	return out, StateOK
}

func (s *Store) DataAge(now int64) (age int64, ok bool, st ReadState) {
	newest, err := s.q.DataAge(context.Background())
	if err != nil {
		return 0, false, classify(err)
	}
	if newest == 0 {
		return 0, false, StateOK
	}
	return now - newest, true, StateOK
}

func (s *Store) GetKV(key string) ([]byte, bool, ReadState) {
	v, err := s.q.GetKV(context.Background(), key)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, StateOK
		}
		return nil, false, classify(err)
	}
	return []byte(v), true, StateOK
}

func (s *Store) PutKV(key string, value []byte) error {
	return s.q.PutKV(context.Background(), db.PutKVParams{Key: key, Value: string(value), UpdatedAt: time.Now().Unix()})
}

func (s *Store) Backup() error {
	if s == nil || s.path == "" {
		return errors.New("store: no path for backup")
	}

	tmp := s.path + ".bak." + strconv.Itoa(os.Getpid()) + ".tmp"
	_ = os.Remove(tmp)

	if _, err := s.sqlDB.Exec("VACUUM INTO ?", tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, s.path+".bak")
}

func (s *Store) BackupIfStale(now, minInterval int64) (bool, error) {
	if s == nil {
		return false, nil
	}
	if v, ok, _ := s.GetKV(backupKey); ok {
		if last, err := strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64); err == nil && now-last < minInterval {
			return false, nil
		}
	}
	if err := s.Backup(); err != nil {
		return false, err
	}
	_ = s.PutKV(backupKey, []byte(strconv.FormatInt(now, 10)))
	return true, nil
}

const backupKey = "last_backup"

func (s *Store) restoreHistoryFrom(bak string) (int, error) {
	ctx := context.Background()
	conn, err := s.sqlDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS bak", bak); err != nil {
		return 0, err
	}
	defer func() { _, _ = conn.ExecContext(ctx, "DETACH DATABASE bak") }()
	res, err := conn.ExecContext(ctx,
		"INSERT INTO history(t,wk,wk_reset,ses,ses_reset,cost,session) "+
			"SELECT t,wk,wk_reset,ses,ses_reset,cost,session FROM bak.history ORDER BY id")
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (s *Store) PruneHistory(cutoff int64) (int64, error) {
	return s.q.PruneHistory(context.Background(), cutoff)
}

func (s *Store) PruneSnapshots(cutoff int64) (int64, error) {
	return s.q.PruneSnapshots(context.Background(), cutoff)
}

func nullInt64FromAny(v any) sql.NullInt64 {
	if i, ok := v.(int64); ok {
		return sql.NullInt64{Int64: i, Valid: true}
	}
	return sql.NullInt64{}
}

func appendParams(r HistoryRow) db.AppendHistoryParams {
	return db.AppendHistoryParams{
		T:           r.T,
		Wk:          r.Wk,
		WkReset:     nullInt64Ptr(r.WkReset),
		Ses:         nullFloat64Ptr(r.Ses),
		SesReset:    nullInt64Ptr(r.SesReset),
		Cost:        nullFloat64Ptr(r.Cost),
		Session:     nullStringPtr(r.Session),
		CcusageCost: nullFloat64Ptr(r.CcusageCost),
	}
}

func historyRowFromDB(r db.History) *HistoryRow {
	return &HistoryRow{
		T:           r.T,
		Wk:          r.Wk,
		WkReset:     int64PtrFromNull(r.WkReset),
		Ses:         float64PtrFromNull(r.Ses),
		SesReset:    int64PtrFromNull(r.SesReset),
		Cost:        float64PtrFromNull(r.Cost),
		Session:     stringPtrFromNull(r.Session),
		CcusageCost: float64PtrFromNull(r.CcusageCost),
	}
}

func intNum(i int64) json.Number { return json.Number(strconv.FormatInt(i, 10)) }

func int64PtrFromNull(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func float64PtrFromNull(n sql.NullFloat64) *float64 {
	if !n.Valid {
		return nil
	}
	v := n.Float64
	return &v
}

func stringPtrFromNull(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	v := n.String
	return &v
}

func nullInt64Ptr(p *int64) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *p, Valid: true}
}

func nullFloat64Ptr(p *float64) sql.NullFloat64 {
	if p == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *p, Valid: true}
}

func nullStringPtr(p *string) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *p, Valid: true}
}
