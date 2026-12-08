package statusline

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func ttyPath() string {
	pid := os.Getppid()
	for range 6 {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			return ""
		}
		s := string(raw)
		i := strings.LastIndexByte(s, ')')
		if i < 0 {
			return ""
		}
		f := strings.Fields(s[i+1:])
		if len(f) < 5 {
			return ""
		}
		ppid, err1 := strconv.Atoi(f[1])
		nr, err2 := strconv.ParseUint(f[4], 10, 32)
		if err1 != nil || err2 != nil {
			return ""
		}
		if nr != 0 {
			major, minor := unix.Major(nr), unix.Minor(nr)
			if major < 136 || major > 143 {
				return ""
			}
			path := fmt.Sprintf("/dev/pts/%d", (major-136)*256+minor)
			var st unix.Stat_t
			if unix.Stat(path, &st) != nil || st.Rdev != nr {
				return ""
			}
			return path
		}
		pid = ppid
		if pid <= 1 {
			return ""
		}
	}
	return ""
}

const (
	termiosGet = unix.TCGETS
	termiosSet = unix.TCSETS
)
