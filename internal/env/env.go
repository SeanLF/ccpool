package env

import (
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/SeanLF/ccpool/internal/config"
)

func Int(key string, def int) int {
	if n, ok := parseInt(key, strconv.IntSize); ok {
		return int(n)
	}
	return def
}

func Int64(key string, def int64) int64 {
	if n, ok := parseInt(key, 64); ok {
		return n
	}
	return def
}

func Float(key string, def float64) float64 {
	v, ok := os.LookupEnv(key)
	if !ok {
		v, ok = fileValue(key)
	}
	if !ok {
		return def
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}

func parseInt(key string, bitSize int) (int64, bool) {
	v, ok := os.LookupEnv(key)
	if !ok {
		v, ok = fileValue(key)
	}
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, bitSize)
	if err != nil {
		return 0, false
	}
	return n, true
}

func fileValue(key string) (string, bool) {
	c, err := config.Load()
	if err != nil {
		return "", false
	}
	return c.Lookup(key)
}

func String(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	if v, ok := fileValue(key); ok {
		return v
	}
	return def
}

func Resolve(key, def string) (string, string) {
	if v, ok := os.LookupEnv(key); ok {
		return v, "env"
	}
	if v, ok := fileValue(key); ok {
		return v, "file"
	}
	return def, "default"
}
