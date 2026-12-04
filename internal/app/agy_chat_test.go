package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/server"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

func TestAGCR002PaneChatRecoversOnlyMissingAgyAssociation(t *testing.T) {
	home := t.TempDir()
	agyHome := filepath.Join(home, "agy")
	t.Setenv("HOME", home)
	t.Setenv("AGY_HOME", agyHome)
	const pane = "%9"
	const loc = "fixture:0.0"
	const current = "11111111-1111-4111-8111-111111111111"
	const saved = "22222222-2222-4222-8222-222222222222"
	for _, sid := range []string{current, saved} {
		dir := filepath.Join(agyHome, "brain", sid, ".system_generated", "logs")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		line := fmt.Sprintf("{\"source\":\"USER_EXPLICIT\",\"type\":\"USER_INPUT\",\"content\":%q}\n", sid)
		if err := os.WriteFile(filepath.Join(dir, "transcript.jsonl"), []byte(line), 0600); err != nil {
			t.Fatal(err)
		}
	}
	stub := filepath.Join(home, "tmux")
	const script = `#!/bin/sh
case "$6" in
  '#{pane_id}') echo '%9' ;;
  '#{session_name}:#{window_index}.#{pane_index}') echo 'fixture:0.0' ;;
esac
`
	if err := os.WriteFile(stub, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	oldBin, oldLookup := tmux.Bin, liveAgyConversation
	tmux.Bin = stub
	t.Cleanup(func() { tmux.Bin, liveAgyConversation = oldBin, oldLookup })

	for _, tc := range []struct {
		name       string
		record     resume.Record
		evidence   string
		want       string
		wantLookup bool
	}{
		{"missing hook record", resume.Record{}, current, current, true},
		{"missing live evidence", resume.Record{}, "", "", true},
		{"hook record wins", resume.Record{Agent: "agy", SessionID: saved}, current, saved, false},
		{"retired record", resume.Record{Agent: "codex", SessionID: saved, FrontendRetired: true}, current, "", false},
		{"unverified DSH record", resume.Record{Agent: "dsh", SessionID: saved}, current, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.record.Agent != "" {
				if err := resume.Save(loc, tc.record); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { resume.Remove(loc) })
			}
			lookedUp := false
			liveAgyConversation = func(p, l, h string) string {
				lookedUp = true
				if p != pane || l != loc || h != agyHome {
					t.Fatalf("lookup target = (%q, %q, %q)", p, l, h)
				}
				return tc.evidence
			}
			raw, meta, err := transcriptPaneReadConditional(pane, 0, 20, "", true)
			if lookedUp != tc.wantLookup {
				t.Fatalf("live lookup = %t, want %t", lookedUp, tc.wantLookup)
			}
			if tc.record.Agent == "" {
				if _, exists := resume.Load(loc); exists {
					t.Fatal("reading Chat created a resume record")
				}
			}
			if tc.want == "" {
				if !errors.Is(err, server.ErrConversationUnassociated) || meta.AssociationRecovered {
					t.Fatalf("unassociated read returned recovered=%t, err=%v", meta.AssociationRecovered, err)
				}
				return
			}
			if err != nil || meta.AssociationRecovered != tc.wantLookup {
				t.Fatalf("read returned recovered=%t, err=%v", meta.AssociationRecovered, err)
			}
			var turns []transcript.Turn
			if err := json.Unmarshal(raw, &turns); err != nil {
				t.Fatal(err)
			}
			if len(turns) != 1 || turns[0].Agent != "agy" || turns[0].SessionID != tc.want || turns[0].Prompt != tc.want {
				t.Fatalf("unexpected transcript: %s", raw)
			}
		})
	}
	t.Run("hook publishes during foreground check", func(t *testing.T) {
		liveAgyConversation = func(_, _, _ string) string {
			if err := resume.Save(loc, resume.Record{Agent: "agy", SessionID: saved}); err != nil {
				t.Fatal(err)
			}
			return current
		}
		_, meta, err := transcriptPaneReadConditional(pane, 0, 20, "", true)
		if !errors.Is(err, server.ErrConversationUnassociated) || meta.AssociationRecovered {
			t.Fatalf("superseded observation returned recovered=%t, err=%v", meta.AssociationRecovered, err)
		}
	})
}
