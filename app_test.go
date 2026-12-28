package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testKey = "test-key-not-real"

func delta(text string) string {
	b, _ := json.Marshal(text)
	return fmt.Sprintf("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"text_delta\",\"text\":%s}}\n\n", b)
}

func stop(reason string) string {
	return fmt.Sprintf("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":%q}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n", reason)
}

// newApp returns the app wired to a fake Claude API.
func newApp(t *testing.T, key string, fake http.HandlerFunc) http.Handler {
	t.Helper()
	up := httptest.NewServer(fake)
	t.Cleanup(up.Close)
	backend, c := newClaude(config{apiKey: key, model: "test-model"}, "")
	if api, ok := c.(*claudeClient); ok {
		api.url = up.URL
	}
	return (&server{claude: c, backend: backend}).handler()
}

func sse(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, body)
	}
}

func post(h http.Handler, body string, edit ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/translate", strings.NewReader(body))
	r.Host = listenAddr
	r.Header.Set("Content-Type", "application/json")
	for _, f := range edit {
		f(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestTranslateStreams(t *testing.T) {
	var got claudeRequest
	var hdr http.Header
	h := newApp(t, testKey, func(w http.ResponseWriter, r *http.Request) {
		hdr = r.Header
		json.NewDecoder(r.Body).Decode(&got)
		sse("event: ping\ndata: {\"type\":\"ping\"}\n\n"+
			"data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"hidden\"}}\n\n"+
			delta("Good morning.")+delta("\nกู๊ด มอร์นิ่ง")+stop("end_turn"))(w, r)
	})
	w := post(h, `{"text":" สวัสดีตอนเช้า "}`)

	want := `{"text":"Good morning.","type":"delta"}` + "\n" + `{"text":"\nกู๊ด มอร์นิ่ง","type":"delta"}` + "\n" + `{"type":"done"}` + "\n"
	if w.Code != 200 || w.Body.String() != want {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if hdr.Get("X-Api-Key") != testKey || hdr.Get("Anthropic-Version") != anthropicVersion {
		t.Errorf("wrong upstream headers: version %q", hdr.Get("Anthropic-Version"))
	}
	if !got.Stream || got.Model != "test-model" || got.System != translateSystem || got.OutputConfig.Effort != "low" {
		t.Errorf("wrong upstream request: %+v", got)
	}
	if len(got.Messages) != 1 || got.Messages[0].Content != "<thai>\nสวัสดีตอนเช้า\n</thai>" {
		t.Errorf("wrong messages: %+v", got.Messages)
	}
}

func TestTranslateStreamEndings(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"cut off":     {delta("Hel"), errInterrupted.userMsg},
		"error event": {delta("Hel") + "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\"}}\n\n", "ระหว่างตอบ"},
		"refusal":     {delta("Hel") + stop("refusal"), errRefused.userMsg},
		"max tokens":  {delta("Hel") + stop("max_tokens"), errTooLong.userMsg},
	} {
		t.Run(name, func(t *testing.T) {
			got := post(newApp(t, testKey, sse(tc.body)), `{"text":"ทดสอบ"}`).Body.String()
			if !strings.Contains(got, `"type":"error"`) || !strings.Contains(got, tc.want) || strings.Contains(got, `"done"`) {
				t.Errorf("got %s", got)
			}
		})
	}
}

func TestUpstreamErrorsAreSafe(t *testing.T) {
	var logs strings.Builder
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	for _, code := range []int{400, 401, 404, 429, 500, 529} {
		h := newApp(t, testKey, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
			io.WriteString(w, "echo "+r.Header.Get("X-Api-Key"))
		})
		w := post(h, `{"text":"ข้อความลับ"}`)
		if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), statusError(code).userMsg) {
			t.Errorf("%d: got %d %s", code, w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), testKey) {
			t.Errorf("%d: key leaked to the page", code)
		}
	}
	if s := logs.String(); strings.Contains(s, testKey) || strings.Contains(s, "ข้อความลับ") {
		t.Error("key or conversation leaked to the log")
	}
}

func TestUnreachable(t *testing.T) {
	c := newClaudeClient(config{apiKey: testKey, model: "m"})
	up := httptest.NewServer(http.NotFoundHandler())
	c.url = up.URL
	up.Close()
	w := post((&server{claude: c}).handler(), `{"text":"ทดสอบ"}`)
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), errUnreachable.userMsg) {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

func TestNoClaudeStillServesPage(t *testing.T) {
	h := newApp(t, "", func(http.ResponseWriter, *http.Request) { t.Error("must not call the API without a key") })
	if w := post(h, `{"text":"ทดสอบ"}`); w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "ANTHROPIC_API_KEY") {
		t.Errorf("translate: got %d %s", w.Code, w.Body)
	}
	for path, want := range map[string]string{"/": "KidThai PoodEnglish", "/api/status": `"backend":"none"`} {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = listenAddr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: got %d", path, w.Code)
		}
	}
}

func TestRejectedRequests(t *testing.T) {
	h := newApp(t, testKey, func(http.ResponseWriter, *http.Request) { t.Error("must not call Claude") })
	ok := `{"text":"ทดสอบ"}`
	for name, tc := range map[string]struct {
		body string
		edit func(*http.Request)
		want int
	}{
		"empty":        {`{"text":"  "}`, func(*http.Request) {}, 400},
		"bad json":     {`{`, func(*http.Request) {}, 400},
		"too long":     {`{"text":"` + strings.Repeat("ก", maxInputRunes+1) + `"}`, func(*http.Request) {}, 413},
		"not json":     {ok, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, 415},
		"other origin": {ok, func(r *http.Request) { r.Header.Set("Origin", "https://example.com") }, 403},
		"other host":   {ok, func(r *http.Request) { r.Host = "example.com:8765" }, 403},
	} {
		if w := post(h, tc.body, tc.edit); w.Code != tc.want {
			t.Errorf("%s: got %d, want %d", name, w.Code, tc.want)
		}
	}
}

func TestLoadConfig(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("ANTHROPIC_MODEL", "")
	dir := t.TempDir()
	if c, err := loadConfig(filepath.Join(dir, "missing")); err != nil || c.apiKey != "" || c.model != defaultModel {
		t.Errorf("missing file: %+v %v", c, err)
	}
	p := filepath.Join(dir, "env")
	os.WriteFile(p, []byte("# comment\nexport ANTHROPIC_API_KEY=\"abc=1\"\n\nANTHROPIC_MODEL = other \n"), 0o600)
	if c, err := loadConfig(p); err != nil || c.apiKey != "abc=1" || c.model != "other" {
		t.Errorf("got %+v %v", c, err)
	}
}
