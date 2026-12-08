package statusline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"github.com/SeanLF/ccpool/internal/calib"
	"github.com/SeanLF/ccpool/internal/config"
	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/store"
	"github.com/SeanLF/ccpool/internal/termimg"
)

func Command(now int64, embed bool) {
	defer func() {
		if r := recover(); r != nil {
			diag.Error("statusline panic", "recovered", fmt.Sprint(r))
		}
	}()

	if !config.HooksEnabled() {
		return
	}

	s, _ := store.Open()
	if s != nil {
		defer s.Close()
	}

	if isTTY(os.Stdin) {
		preview(s, now, embed)
		return
	}

	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		return
	}
	data := rb.ParseObject(raw)
	if data == nil {
		return
	}

	bestEffort("capture", func() { capture(s, raw, data, now) })
	bestEffort("warm", func() { warm(s, now) })
	if os.Getenv("CCPOOL_PRUNE") == "1" {
		bestEffort("prune", func() { PruneCaches(s, now) })
	}

	var line string
	if embed {
		line = RenderCompact(data, now)
	} else {
		bar := barFunc(dayBar)
		if termimg.OK() {
			bar = pixelBarAt(now)
		}
		line = render(data, now, bar)
	}
	if line != "" {
		fmt.Print(line)
	}
}

func WarmCalib(now int64) {
	defer func() { _ = recover() }()
	s, _ := store.Open()
	if s == nil {
		return
	}
	defer s.Close()
	calib.DollarPerPct(s, now, false)

	_, _ = s.BackupIfStale(now, env.Int64("CCPOOL_BACKUP_SECS", 86400))
}

func bestEffort(name string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			diag.Warn("hot-path stage panic", "stage", name, "recovered", fmt.Sprint(r))
		}
	}()
	fn()
}

func capture(s *store.Store, raw []byte, data map[string]any, now int64) {
	if s == nil {
		return
	}
	sid, ok := data["session_id"].(string)
	if !ok {
		return
	}
	body, ok := spliceCapturedAt(raw, now)
	if !ok {
		return
	}
	if row, appendRow := prepareHistory(s, data, now); appendRow {
		if err := s.CaptureAndAppend(sid, now, body, row); err != nil {
			diag.Warn("capture+append failed", "err", err)
		}
		return
	}
	_ = s.PutSnapshot(sid, now, body)
}

func spliceCapturedAt(raw []byte, now int64) ([]byte, bool) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return nil, false
	}
	b := buf.Bytes()
	if len(b) < 2 || b[len(b)-1] != '}' {
		return nil, false
	}
	tail := `,"captured_at":` + strconv.FormatInt(now, 10) + `}`
	if b[len(b)-2] == '{' {
		tail = `"captured_at":` + strconv.FormatInt(now, 10) + `}`
	}
	out := make([]byte, 0, len(b)+len(tail))
	out = append(out, b[:len(b)-1]...)
	out = append(out, tail...)
	return out, true
}

func warm(s *store.Store, now int64) {
	defer func() { _ = recover() }()

	self, err := os.Executable()
	if err != nil || strings.HasSuffix(self, ".test") {
		return
	}
	if !calib.Stale(s, now) {
		return
	}

	mark := paths.WarmMarker()
	if fi, err := os.Stat(mark); err == nil && now-fi.ModTime().Unix() < 300 {
		return
	}
	_ = os.WriteFile(mark, []byte(strconv.FormatInt(now, 10)), 0o644)

	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return
	}
	defer devnull.Close()

	logf, err := os.OpenFile(paths.StatuslineLog(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer logf.Close()

	cmd := exec.Command(self, "__warm-calib")
	cmd.Stdout = devnull
	cmd.Stderr = logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	_ = cmd.Start()
}

func preview(s *store.Store, now int64, embed bool) {
	data, ok := NewestSnapshot(s)
	if !ok {
		fmt.Fprintln(os.Stderr, "ccpool: no statusline snapshot yet. Wire `ccpool statusline` as your Claude Code statusLine first (see README), then it self-populates.")
		return
	}
	age := now - SnapshotCapturedAt(data)
	var line string
	if embed {
		line = RenderCompact(data, now)
	} else {
		line = Render(data, now)
	}
	fmt.Fprintf(os.Stderr, "[preview from a %s-old snapshot -- ctx/cache may be stale; live values come from Claude Code]\n", fmtx.Dur(age))
	if line != "" {
		fmt.Println(line)
	}
}

func NewestSnapshot(s *store.Store) (map[string]any, bool) {
	if s == nil {
		return nil, false
	}
	snaps, st := s.Snapshots()
	if st != store.StateOK {
		return nil, false
	}
	var newest map[string]any
	newestAt := int64(-1)
	for _, d := range snaps {
		if at := SnapshotCapturedAt(d); at > newestAt {
			newest, newestAt = d, at
		}
	}
	return newest, newest != nil
}

func SnapshotCapturedAt(data map[string]any) int64 {
	if n, ok := data["captured_at"].(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return i
		}
	}
	return 0
}

func PruneCaches(s *store.Store, now int64) int {
	if s == nil {
		return 0
	}
	n, err := s.PruneSnapshots(now - env.Int64("CCPOOL_CACHE_KEEP_SECS", 3600))
	if err != nil {
		return 0
	}
	return int(n)
}

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
