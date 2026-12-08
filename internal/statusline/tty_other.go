//go:build !darwin && !linux

package statusline

func ttyPath() string { return "" }
