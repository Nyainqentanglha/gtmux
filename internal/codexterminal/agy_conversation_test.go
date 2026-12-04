package codexterminal

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestAGCR001ForegroundPresence(t *testing.T) {
	const dir = "/home/fixture/agy/presence"
	const first = "11111111-2222-4333-8444-555555555555"
	const second = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	files := func(names ...string) agyDescriptors {
		d := agyDescriptors{stdin: "/dev/pts/7"}
		for _, name := range names {
			d.addPresence(dir, name)
		}
		return d
	}
	a, b := dir+"/"+first+".lock", dir+"/"+second+".lock"
	exact := files("/home/other/presence/"+second+".lock", dir+"/watch", a, a)
	for _, tc := range []struct {
		name              string
		before, after     agyDescriptors
		command, newBirth string
		want              string
	}{
		{"stable", exact, exact, "agy", "birth", first},
		{"other agent", exact, exact, "codex", "birth", ""},
		{"client replaced", exact, exact, "agy", "new birth", ""},
		{"conversation switched", exact, files(b), "agy", "birth", ""},
		{"no open presence", files(), files(), "agy", "birth", ""},
		{"multiple conversations", files(a, b), files(a, b), "agy", "birth", ""},
		{"presence closed", exact, files(), "agy", "birth", ""},
		{"wrong tty", exact, agyDescriptors{stdin: "/dev/pts/8", session: first}, "agy", "birth", ""},
		{"unrelated paths", files(dir+"/sub/"+first+".lock", dir+"/not-a-uuid.lock", dir+"-other/"+first+".lock"), exact, "agy", "birth", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Pane{ID: "%7", Command: tc.command, PID: 100, TTY: "/dev/pts/7"}
			birth := "birth"
			i := inspector{
				snapshot: func() map[int]process {
					clientBirth := birth
					birth = tc.newBirth
					return map[int]process{
						100: {pid: 100, parent: 1, group: 100, foreground: 200, tty: "pts/7", start: "root", command: "zsh"},
						200: {pid: 200, parent: 100, group: 200, foreground: 200, tty: "pts/7", start: clientBirth, command: "agy"},
					}
				},
				pane: func(got Pane) bool { return got == p },
			}
			d := tc.before
			got := i.agyConversation(p, func(pid int) agyDescriptors {
				if pid != 200 {
					t.Fatalf("read descriptors for PID %d", pid)
				}
				current := d
				d = tc.after
				return current
			})
			if got != tc.want {
				t.Errorf("session = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAGCR001OpenPresenceDescriptors(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("descriptor reader requires Darwin or Linux")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const id = "11111111-2222-4333-8444-555555555555"
	f, err := os.Create(filepath.Join(dir, id+".lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	d := readAgyDescriptors(ctx, os.Getpid(), dir)
	if d.session != id || d.ambiguous {
		t.Fatalf("open presence = %+v", d)
	}
}
