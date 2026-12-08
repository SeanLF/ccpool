//go:build darwin || linux

package termimg

import "golang.org/x/sys/unix"

func openProbeTTY() (int, error) {
	return unix.Open("/dev/tty", unix.O_RDWR|unix.O_NOCTTY, 0)
}

func probeMode(fd int) (func(), error) {
	old, err := unix.IoctlGetTermios(fd, termiosGet)
	if err != nil {
		return nil, err
	}
	t := *old
	t.Lflag &^= unix.ICANON | unix.ECHO | unix.ISIG
	t.Cc[unix.VMIN] = 0
	t.Cc[unix.VTIME] = 1
	if err := unix.IoctlSetTermios(fd, termiosSet, &t); err != nil {
		return nil, err
	}
	return func() { _ = unix.IoctlSetTermios(fd, termiosSet, old) }, nil
}

func saveMode(fd int) func() {
	old, err := unix.IoctlGetTermios(fd, termiosGet)
	if err != nil {
		return func() {}
	}
	return func() { _ = unix.IoctlSetTermios(fd, termiosSet, old) }
}

func ttyRead(fd int, b []byte) (int, error) { return unix.Read(fd, b) }

func ttyWrite(fd int, b []byte) error {
	_, err := unix.Write(fd, b)
	return err
}

func ttyClose(fd int) { _ = unix.Close(fd) }
