package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	anthropicURL     = "https://api.anthropic.com/v1/messages"
	anthropicVersion = "2026-10-21"
	claudeTimeout    = 60 * time.Second
)

// claude sends one prompt and calls onText for every piece of visible text.
// It returns nil only if the reply finished normally.
type claude interface {
	stream(ctx context.Context, system, prompt string, onText func(string) error) error
}

// newClaude picks how to reach Claude: the API when there is a key, otherwise
// the Claude Code program on this Mac, otherwise nothing.
func newClaude(c config, cliPath string) (backend string, _ claude) {
	switch {
	case c.apiKey != "":
		return "api", newClaudeClient(c)
	case cliPath != "":
		return "cli", &claudeCLI{path: cliPath, model: c.model}
	}
	return "none", noClaude{}
}

type noClaude struct{}

func (noClaude) stream(context.Context, string, string, func(string) error) error { return errNoClaude }

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type claudeRequest struct {
	Model        string       `json:"model"`
	MaxTokens    int          `json:"max_tokens"`
	Stream       bool         `json:"stream"`
	System       string       `json:"system"`
	Messages     []message    `json:"messages"`
	OutputConfig outputConfig `json:"output_config"`
}

type outputConfig struct {
	Effort string `json:"effort"`
}

type claudeClient struct {
	url    string
	apiKey string
	model  string
	http   *http.Client
}

func newClaudeClient(c config) *claudeClient {
	return &claudeClient{url: anthropicURL, apiKey: c.apiKey, model: c.model, http: &http.Client{}}
}

// claudeError carries a message that is safe to show in the page. It never
// contains the API key or raw upstream text.
type claudeError struct {
	status  int    // upstream HTTP status, 0 when there was none
	kind    string // short label for logs
	userMsg string // Thai, shown to the user
}

func (e *claudeError) Error() string { return fmt.Sprintf("claude: %s (status %d)", e.kind, e.status) }

var (
	errNoClaude    = &claudeError{kind: "no_claude", userMsg: "ยังเรียก Claude ไม่ได้ ติดตั้ง Claude Code หรือใส่ ANTHROPIC_API_KEY ใน .env แล้วรันโปรแกรมใหม่"}
	errCLI         = &claudeError{kind: "cli_failed", userMsg: "Claude Code ในเครื่องไม่ตอบ เช็กอินเทอร์เน็ต แล้วลองรัน claude ใน Terminal ว่าใช้ได้ไหม"}
	errCLILogin    = &claudeError{kind: "cli_login", userMsg: "Claude Code ยังไม่ได้ล็อกอิน เปิด Terminal รัน claude แล้วพิมพ์ /login"}
	errCLILimit    = &claudeError{kind: "cli_limit", userMsg: "โควตา Claude ในแพ็กเกจเต็มแล้ว รอรอบใหม่ หรือใส่ ANTHROPIC_API_KEY ใน .env"}
	errUnreachable = &claudeError{kind: "unreachable", userMsg: "ต่อ Claude API ไม่ได้ เช็กอินเทอร์เน็ตแล้วลองใหม่"}
	errTimeout     = &claudeError{kind: "timeout", userMsg: "Claude API ตอบช้าเกินไป ลองใหม่อีกครั้ง"}
	errInterrupted = &claudeError{kind: "interrupted", userMsg: "การเชื่อมต่อขาดกลางทาง คำตอบอาจไม่ครบ ลองใหม่อีกครั้ง"}
	errRefused     = &claudeError{kind: "refusal", userMsg: "Claude ไม่ตอบข้อความนี้ ลองเปลี่ยนคำพูด"}
	errTooLong     = &claudeError{kind: "max_tokens", userMsg: "คำตอบยาวเกินไปจึงถูกตัด ลองแบ่งข้อความให้สั้นลง"}
)

func statusError(status int) *claudeError {
	e := &claudeError{status: status, kind: "http_error"}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		e.userMsg = "Claude API ไม่รับ key นี้ เช็ก ANTHROPIC_API_KEY ใน .env"
	case status == http.StatusPaymentRequired:
		e.userMsg = "บัญชี Claude API มีปัญหาเรื่องการชำระเงินหรือเครดิต"
	case status == http.StatusNotFound:
		e.userMsg = "ไม่พบโมเดลนี้ เช็ก ANTHROPIC_MODEL ใน .env"
	case status == http.StatusTooManyRequests:
		e.userMsg = "เรียก Claude API ถี่เกินโควตา รอสักครู่แล้วลองใหม่"
	case status >= 500:
		e.userMsg = "Claude API มีปัญหาชั่วคราว ลองใหม่อีกครั้ง"
	default:
		e.userMsg = fmt.Sprintf("Claude API ไม่รับคำขอ (รหัส %d) เช็กโมเดลใน .env และเครดิตในบัญชี", status)
	}
	return e
}

func (c *claudeClient) stream(ctx context.Context, system, prompt string, onText func(string) error) error {
	ctx, cancel := context.WithTimeout(ctx, claudeTimeout)
	defer cancel()

	body, err := json.Marshal(claudeRequest{
		Model:     c.model,
		MaxTokens: 4096, // includes the model's own thinking
		Stream:    true,
		System:    system,
		Messages:  []message{{Role: "user", Content: prompt}},
		// Low effort keeps replies fast enough for a live meeting.
		OutputConfig: outputConfig{Effort: "low"},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", c.apiKey)
	req.Header.Set("Anthropic-Version", anthropicVersion)

	resp, err := c.http.Do(req)
	if err != nil {
		return transportError(ctx, errUnreachable)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return statusError(resp.StatusCode)
	}
	return readStream(ctx, resp.Body, onText)
}

// transportError tells a timeout or a closed page apart from other failures.
func transportError(ctx context.Context, fallback *claudeError) error {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return errTimeout
	case ctx.Err() != nil:
		return ctx.Err()
	}
	return fallback
}

// streamEvent is the part of a Messages API stream event this app uses.
type streamEvent struct {
	Type  string `json:"type"`
	Delta struct {
		Type       string `json:"type"`
		Text       string `json:"text"`
		StopReason string `json:"stop_reason"`
	} `json:"delta"`
}

func finish(stopReason string) error {
	switch stopReason {
	case "refusal":
		return errRefused
	case "max_tokens":
		return errTooLong
	}
	return nil
}

func readStream(ctx context.Context, r io.Reader, onText func(string) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	stopReason := ""
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue
		}
		var ev streamEvent
		if json.Unmarshal([]byte(data), &ev) != nil {
			return errInterrupted
		}
		// Unknown event and delta types (ping, thinking, future ones) are skipped.
		switch ev.Type {
		case "content_block_delta":
			if ev.Delta.Type == "text_delta" {
				if err := onText(ev.Delta.Text); err != nil {
					return err
				}
			}
		case "message_delta":
			if ev.Delta.StopReason != "" {
				stopReason = ev.Delta.StopReason
			}
		case "error":
			return &claudeError{kind: "stream_error", userMsg: "Claude API มีปัญหาระหว่างตอบ ลองใหม่อีกครั้ง"}
		case "message_stop":
			return finish(stopReason)
		}
	}
	return transportError(ctx, errInterrupted)
}
