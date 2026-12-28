package main

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeCLI returns the app wired to a shell script standing in for Claude Code.
func fakeCLI(t *testing.T, script string) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nD='"+dir+"'\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	backend, c := newClaude(config{model: "test-model"}, path)
	return (&server{claude: c, backend: backend}).handler(), dir
}

const cliText = `echo '{"type":"system","subtype":"init"}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Hello."}}}'
`

func TestCLIStreams(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", testKey)
	h, dir := fakeCLI(t, `cat > "$D/stdin"; echo "$@" > "$D/args"; env > "$D/env"
`+cliText+`echo '{"type":"assistant","message":{}}'
echo '{"type":"result","subtype":"success","is_error":false}'`)
	w := post(h, `{"text":"สวัสดี"}`)
	if want := `{"text":"Hello.","type":"delta"}` + "\n" + `{"type":"done"}` + "\n"; w.Code != 200 || w.Body.String() != want {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read("stdin"); got != translatePrompt("สวัสดี") {
		t.Errorf("stdin %q", got)
	}
	args := read("args")
	if strings.Contains(args, "สวัสดี") {
		t.Error("the user's words must not appear in the process arguments")
	}
	for _, want := range []string{"--model test-model", "--no-session-persistence", "--tools  "} {
		if !strings.Contains(args, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(read("env"), testKey) {
		t.Error("API key passed to Claude Code: usage would not come from the plan")
	}
}

func TestCLIFailures(t *testing.T) {
	fail := func(kind string) string {
		return `echo '{"type":"assistant","error":"` + kind + `"}'; echo '{"type":"result","subtype":"success","is_error":true}'; exit 1`
	}
	for name, tc := range map[string]struct{ script, want string }{
		"not signed in": {fail("authentication_failed"), errCLILogin.userMsg},
		"plan limit":    {fail("rate_limit"), errCLILimit.userMsg},
		"other error":   {fail("server_error"), errCLI.userMsg},
		"crash":         {"exit 1", errCLI.userMsg},
		"cut off":       {cliText, errCLI.userMsg},
		"refusal": {cliText + `echo '{"type":"stream_event","event":{"type":"message_delta","delta":{"stop_reason":"refusal"}}}'
echo '{"type":"result","is_error":false}'`, errRefused.userMsg},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := fakeCLI(t, tc.script)
			if got := post(h, `{"text":"ทดสอบ"}`).Body.String(); !strings.Contains(got, tc.want) || strings.Contains(got, `"done"`) {
				t.Errorf("got %s", got)
			}
		})
	}
}

func TestCLIEnv(t *testing.T) {
	got := cliEnv([]string{"PATH=/bin", "ANTHROPIC_API_KEY=x", "CLAUDECODE=1", "CLAUDE_CONFIG_DIR=/c"})
	if !slices.Equal(got, []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/c"}) {
		t.Errorf("got %v", got)
	}
}

func TestBackendChoice(t *testing.T) {
	for _, tc := range []struct{ key, cli, want string }{
		{"k", "/bin/claude", "api"}, {"", "/bin/claude", "cli"}, {"", "", "none"},
	} {
		if got, _ := newClaude(config{apiKey: tc.key}, tc.cli); got != tc.want {
			t.Errorf("%+v: got %s", tc, got)
		}
	}
}
