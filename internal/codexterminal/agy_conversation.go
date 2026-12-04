package codexterminal

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var agyPresenceFile = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\.lock$`)

// AgyConversation reads the conversation held open by the pane's foreground agy.
func AgyConversation(pane, loc, home string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	p, ok := ReadLaunchPane(ctx, pane)
	if !ok || p.Loc != loc || filepath.Base(p.Command) != "agy" {
		return ""
	}
	dir, err := filepath.EvalSymlinks(filepath.Join(home, "presence"))
	if err != nil {
		return ""
	}
	i := liveInspector(ctx)
	// Chat polls one pane. Limit both snapshots to processes on its terminal.
	i.snapshot = func() map[int]process {
		return parseProcesses(run(ctx, "ps", "-t", p.TTY, "-o", "pid=,ppid=,pgid=,tpgid=,tty=,lstart=,comm="))
	}
	return i.agyConversation(p, func(pid int) agyDescriptors {
		return readAgyDescriptors(ctx, pid, dir)
	})
}

type agyDescriptors struct {
	stdin, session string
	ambiguous      bool
}

func (d *agyDescriptors) addPresence(dir, path string) {
	name := filepath.Base(path)
	if filepath.Dir(path) != dir || !agyPresenceFile.MatchString(name) {
		return
	}
	id := strings.TrimSuffix(name, ".lock")
	if d.session != "" && d.session != id {
		d.ambiguous = true
	}
	d.session = id
}

func (i inspector) agyConversation(p Pane, descriptors func(int) agyDescriptors) string {
	var session string
	// observeWith checks stdin in both process snapshots. Read the presence
	// handle alongside stdin so an in-process conversation switch is visible.
	i.stdin = func(pid int) string {
		d := descriptors(pid)
		if d.ambiguous || d.session == "" || (session != "" && session != d.session) {
			return ""
		}
		session = d.session
		return d.stdin
	}
	if observation := i.observeWith([]Pane{p}, inspectAgy)[p.ID]; observation.Code != "" {
		return ""
	}
	return session
}
