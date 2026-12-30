package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// claudeCLI calls the Claude Code program installed on this Mac, signed in with
// the user's own account, so usage comes out of their Claude plan.
// The app never reads or stores that login.
type claudeCLI struct {
	path  string
	model string
}

func findClaudeCLI() string {
	if p, err := exec.LookPath("claude"); err == nil {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		if p, err := exec.LookPath(filepath.Join(home, ".local", "bin", "claude")); err == nil {
			return p
		}
	}
	return ""
}

// cliEnv drops variables that would switch Claude Code away from the user's
// plan (an API key is always preferred when present) or make it think it is
// running inside another Claude Code session.
func cliEnv(env []string) []string {
	var out []string
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		keep := name == "CLAUDE_CONFIG_DIR" || name == "CLAUDE_CODE_OAUTH_TOKEN"
		if keep || !strings.HasPrefix(name, "ANTHROPIC_") && !strings.HasPrefix(name, "CLAUDE") {
			out = append(out, kv)
		}
	}
	return out
}

func (c *claudeCLI) stream(ctx context.Context, system, prompt string, onText func(string) error) error {
	ctx, cancel := context.WithTimeout(ctx, claudeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, c.path, "-p",
		"--model", c.model,
		"--effort", "low",
		"--system-prompt", system,
		// A plain text call: no tools, settings, hooks, MCP servers, skills or saved session.
		"--tools", "",
		"--setting-sources", "",
		"--strict-mcp-config",
		"--disable-slash-commands",
		"--no-session-persistence",
		"--output-format", "stream-json", "--include-partial-messages", "--verbose",
	)
	// The prompt goes through stdin so it never shows up in the process list.
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Dir = os.TempDir()
	// Without this, a line describing each conversation stays in ~/.claude, even
	// though the session itself is not saved.
	cmd.Env = append(cliEnv(os.Environ()), "CLAUDE_CODE_DISABLE_TERMINAL_TITLE=1")
	cmd.WaitDelay = 2 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return errCLI
	}
	if err := cmd.Start(); err != nil {
		return errCLI
	}
	err = readCLI(ctx, stdout, onText)
	if err != nil {
		cancel() // stop the program if it is still running
	}
	io.Copy(io.Discard, stdout)
	if werr := cmd.Wait(); werr != nil && err == nil {
		log.Print("claude code finished the reply but exited with an error")
	}
	return err
}

func readCLI(ctx context.Context, r io.Reader, onText func(string) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	stopReason, failure := "", ""
	for sc.Scan() {
		var ev struct {
			Type    string      `json:"type"`
			Event   streamEvent `json:"event"`
			Error   string      `json:"error"`
			IsError bool        `json:"is_error"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "stream_event":
			if ev.Event.Type == "content_block_delta" && ev.Event.Delta.Type == "text_delta" {
				if err := onText(ev.Event.Delta.Text); err != nil {
					return err
				}
			}
			if r := ev.Event.Delta.StopReason; r != "" {
				stopReason = r
			}
		case "assistant":
			if ev.Error != "" {
				failure = ev.Error
			}
		case "result":
			if ev.IsError {
				return cliFailure(failure)
			}
			return finish(stopReason)
		}
	}
	return transportError(ctx, errCLI)
}

func cliFailure(kind string) *claudeError {
	switch kind {
	case "rate_limit":
		return errCLILimit
	case "authentication_failed":
		return errCLILogin
	}
	return errCLI
}
