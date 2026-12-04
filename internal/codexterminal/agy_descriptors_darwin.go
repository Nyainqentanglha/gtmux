package codexterminal

import (
	"context"
	"strconv"
	"strings"
)

func readAgyDescriptors(ctx context.Context, pid int, dir string) agyDescriptors {
	// Kernel-reported FD paths suffice. Avoid filesystem probes on each Chat poll.
	raw := run(ctx, "/usr/sbin/lsof", "-b", "-w", "-nP", "-a", "-p", strconv.Itoa(pid), "-F0nt")
	fields, ok := strings.CutPrefix(raw, "p"+strconv.Itoa(pid)+"\x00")
	if !ok {
		return agyDescriptors{}
	}
	var d agyDescriptors
	var fd, kind string
	for field := range strings.SplitSeq(fields, "\x00") {
		field = strings.TrimPrefix(field, "\n")
		switch {
		case strings.HasPrefix(field, "f"):
			fd, kind = field[1:], ""
		case strings.HasPrefix(field, "t"):
			kind = field[1:]
		case strings.HasPrefix(field, "n"):
			if fd == "0" && kind == "CHR" {
				d.stdin = field[1:]
			}
			if _, err := strconv.ParseUint(fd, 10, 32); err == nil && kind == "REG" {
				d.addPresence(dir, field[1:])
			}
		case strings.HasPrefix(field, "p"):
			return agyDescriptors{}
		}
	}
	return d
}
