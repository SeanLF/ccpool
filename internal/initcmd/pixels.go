package initcmd

import (
	"fmt"
	"io"
	"os"

	"github.com/SeanLF/ccpool/internal/statusline"
	"github.com/SeanLF/ccpool/internal/termimg"
)

const probeID = 174

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func PixelSetup(apply bool, out io.Writer) {
	key, st := termimg.Detect()
	if key == "" {
		return
	}
	name := key
	switch st {
	case termimg.Off:
		fmt.Fprintln(out, "pixel bar: off (CCPOOL_PIXELS=0 or CCPOOL_BAR_COLOR set); using the text bar")
	case termimg.Blocked:
		fmt.Fprintf(out, "pixel bar: not available in %s here; using the text bar\n", name)
	case termimg.Builtin:
		fmt.Fprintf(out, "pixel bar: on (%s)\n", key)
	case termimg.Approved:
		fmt.Fprintf(out, "pixel bar: on (%s, tested on this machine)\n", key)
	case termimg.Untested:
		if err := termimg.CanApprove(); err != nil {
			fmt.Fprintf(out, "pixel bar: can't check %s (%v); using the text bar. Set TERM to a plain value and rerun `ccpool init --apply` to check.\n", name, err)
			return
		}
		if !apply {
			fmt.Fprintf(out, "pixel bar: untested in %s; `ccpool init --apply` checks whether it can show it\n", name)
			return
		}
		if !isTTY(os.Stdin) || !isTTY(os.Stdout) {
			fmt.Fprintf(out, "pixel bar: untested in %s; run `ccpool init --apply` in a terminal to check\n", name)
			return
		}
		fmt.Fprintf(out, "pixel bar: checking whether %s can draw the week as an image...\n", name)
		img, err := statusline.SampleBar()
		if err != nil {
			fmt.Fprintf(out, "pixel bar: couldn't check (%v); using the text bar\n", err)
			return
		}
		ok, err := termimg.Probe(out, probeID, statusline.Days, img)
		switch {
		case err != nil:
			fmt.Fprintf(out, "pixel bar: couldn't check (%v); using the text bar\n", err)
		case !ok:
			fmt.Fprintf(out, "pixel bar: not supported in %s; using the text bar\n", name)
		default:
			if err := termimg.Approve(key); err != nil {
				fmt.Fprintf(out, "pixel bar: works, but couldn't save that (%v)\n", err)
				return
			}
			fmt.Fprintf(out, "pixel bar: on for %s from now on\n", key)
		}
	}
}
