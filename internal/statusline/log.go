package statusline

import (
	"log/slog"
	"os"
	"strings"

	"github.com/SeanLF/ccpool/internal/paths"
)

const maxLogLines = 200

var diag = slog.New(slog.NewTextHandler(cappedLog{}, &slog.HandlerOptions{Level: slog.LevelInfo}))

type cappedLog struct{}

func (cappedLog) Write(p []byte) (int, error) {
	defer func() { _ = recover() }()

	path := paths.StatuslineLog()
	var lines []string
	if b, err := os.ReadFile(path); err == nil {
		lines = splitKeepingNonEmpty(string(b))
	}
	lines = append(lines, splitKeepingNonEmpty(string(p))...)
	if len(lines) > maxLogLines {
		lines = lines[len(lines)-maxLogLines:]
	}
	_ = os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	return len(p), nil
}

func splitKeepingNonEmpty(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
