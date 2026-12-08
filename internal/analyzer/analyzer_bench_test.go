package analyzer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func benchCorpus(tb testing.TB, dir string, n int, ts time.Time) (string, int64) {
	tb.Helper()
	stamp := ts.UTC().Format(time.RFC3339)
	var b strings.Builder
	for i := range n {
		switch i % 4 {
		case 0:
			fmt.Fprintf(&b, `{"type":"assistant","timestamp":"%s","message":{"id":"msg_%d","model":"claude-opus-5","usage":{"input_tokens":%d,"output_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d},"content":[{"type":"text","text":"reading the file"},{"type":"tool_use","id":"toolu_%d","name":"Bash","input":{"command":"ls -la","description":"list"}}]}}`+"\n",
				stamp, i, 1200+i, 900+i%400, 4096, 90000+i, i)
		case 1:
			fmt.Fprintf(&b, `{"type":"assistant","timestamp":"%s","message":{"id":"msg_%d","model":"claude-opus-5","usage":{"input_tokens":%d,"output_tokens":%d,"cache_read_input_tokens":%d},"content":[{"type":"text","text":"ok"}]}}`+"\n",
				stamp, i, 1100+i, i%400, 88000+i)
		case 2:
			fmt.Fprintf(&b, `{"type":"assistant","timestamp":"%s","message":{"id":"msg_%d","model":"claude-haiku-4-5-20251001","usage":{"input_tokens":%d,"output_tokens":%d},"content":[{"type":"text","text":"done"}]}}`+"\n",
				stamp, i, 300+i, 60+i%50)
		default:
			fmt.Fprintf(&b, `{"type":"user","timestamp":"%s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_%d","content":"total 8\ndrwxr-xr-x  4 sean staff 128 Aug 20 12:00 ."}]}}`+"\n",
				stamp, i-1)
		}
	}
	path := filepath.Join(dir, "corpus.jsonl")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		tb.Fatalf("write corpus: %v", err)
	}

	if err := os.Chtimes(path, ts, ts); err != nil {
		tb.Fatalf("chtimes: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		tb.Fatalf("stat corpus: %v", err)
	}
	return path, info.Size()
}

func BenchmarkScanReviewFile(b *testing.B) {
	now := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	const lines = 20000
	path, size := benchCorpus(b, b.TempDir(), lines, now.Add(-time.Hour))
	cutoff := now.Unix() - 30*86400

	var probe fileAgg
	scanReviewFile(path, cutoff, 500, &probe)
	wantExp, wantTrivial := lines/2, lines/4
	if probe.expTurns != wantExp || probe.expTrivial != wantTrivial || len(probe.models) != 2 {
		b.Fatalf("corpus not fully scanned; benchmark would measure the wrong thing: %+v "+
			"(want expTurns=%d expTrivial=%d models=2)", probe, wantExp, wantTrivial)
	}

	b.SetBytes(size)
	b.ReportAllocs()
	for b.Loop() {
		var agg fileAgg
		scanReviewFile(path, cutoff, 500, &agg)
	}
}
