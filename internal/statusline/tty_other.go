//go:build !darwin && !linux

package statusline

import "errors"

var errNoProbe = errors.New("not supported on this platform")

func ttyPath() string { return "" }

func openProbeTTY() (int, error)       { return -1, errNoProbe }
func probeMode(int) (func(), error)    { return nil, errNoProbe }
func ttyRead(int, []byte) (int, error) { return 0, errNoProbe }
func ttyWrite(int, []byte) error       { return errNoProbe }
func ttyClose(int)                     {}
