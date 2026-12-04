package codexterminal

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

func readAgyDescriptors(ctx context.Context, pid int, dir string) agyDescriptors {
	root := filepath.Join("/proc", strconv.Itoa(pid), "fd")
	f, err := os.Open(root)
	if err != nil {
		return agyDescriptors{}
	}
	defer f.Close()
	const maxFDs = 4096
	fds, err := f.Readdirnames(maxFDs + 1)
	if (err != nil && err != io.EOF) || len(fds) > maxFDs {
		return agyDescriptors{}
	}
	var d agyDescriptors
	for _, fd := range fds {
		if ctx.Err() != nil {
			return agyDescriptors{}
		}
		link := filepath.Join(root, fd)
		path, err := os.Readlink(link)
		if errors.Is(err, os.ErrNotExist) {
			continue // The client closed this descriptor during the read.
		}
		if err != nil {
			return agyDescriptors{}
		}
		if fd == "0" {
			d.stdin = path
		}
		if filepath.Dir(path) == dir {
			info, err := os.Stat(link)
			if err != nil {
				return agyDescriptors{}
			}
			if info.Mode().IsRegular() {
				d.addPresence(dir, path)
			}
		}
	}
	return d
}
