package statusline

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func ttyPath() string {
	pid := os.Getppid()
	for range 6 {
		kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
		if err != nil || kp == nil {
			return ""
		}
		if dev := kp.Eproc.Tdev; dev != -1 {
			path := fmt.Sprintf("/dev/ttys%03d", unix.Minor(uint64(uint32(dev))))
			var st unix.Stat_t
			if unix.Stat(path, &st) != nil || st.Rdev != dev {
				return ""
			}
			return path
		}
		pid = int(kp.Eproc.Ppid)
		if pid <= 1 {
			return ""
		}
	}
	return ""
}

const (
	termiosGet = unix.TIOCGETA
	termiosSet = unix.TIOCSETA
)
