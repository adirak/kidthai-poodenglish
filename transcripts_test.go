package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = listenAddr
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func transcriptApp(t *testing.T, fake http.HandlerFunc) (http.Handler, string) {
	t.Helper()
	up := httptest.NewServer(fake)
	t.Cleanup(up.Close)
	_, c := newClaude(config{apiKey: testKey, model: "test-model"}, "")
	c.(*claudeClient).url = up.URL
	dir := filepath.Join(t.TempDir(), "transcripts")
	return (&server{claude: c, backend: "api", transcripts: transcripts{dir: dir}}).handler(), dir
}

const talk = "/api/transcripts/2030-01-02_030405"

func TestTranscriptLifecycle(t *testing.T) {
	var prompt string
	h, dir := transcriptApp(t, func(w http.ResponseWriter, r *http.Request) {
		var got claudeRequest
		json.NewDecoder(r.Body).Decode(&got)
		prompt = got.Messages[0].Content
		sse(delta("## ภาพรวม\nคุยเรื่องขนมปัง")+stop("end_turn"))(w, r)
	})
	if w := call(h, "GET", "/api/transcripts", ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("empty list: %d %s", w.Code, w.Body)
	}
	if w := call(h, "PUT", talk, `{"lines":[{"at":"03:04","who":"them","en":"Do you bake?","th":"คุณอบขนมไหม"},{"at":"03:05","who":"me","en":"Yes, bread."},{"who":"x","en":"Good."}]}`); w.Code != 204 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	info, err := os.Stat(filepath.Join(dir, "2030-01-02_030405.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file must be private: %v %v", info, err)
	}
	if w := call(h, "POST", talk+"/summary", `{}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"done"`) {
		t.Fatalf("summary: %d %s", w.Code, w.Body)
	}
	if !strings.Contains(prompt, "[them] Do you bake?\n[me] Yes, bread.\n[?] Good.\n") || strings.Contains(prompt, "คุณอบขนมไหม") {
		t.Errorf("wrong prompt: %s", prompt)
	}
	// Saving more lines keeps the summary.
	call(h, "PUT", talk, `{"lines":[{"who":"them","en":"Do you bake?"}]}`)
	var got transcript
	json.Unmarshal(call(h, "GET", talk, "").Body.Bytes(), &got)
	if len(got.Lines) != 1 || !strings.Contains(got.Summary, "ขนมปัง") {
		t.Errorf("got %+v", got)
	}
	if w := call(h, "GET", "/api/transcripts", ""); !strings.Contains(w.Body.String(), `"summarized":true`) {
		t.Errorf("list: %s", w.Body)
	}
	if w := call(h, "DELETE", talk, ""); w.Code != 204 {
		t.Errorf("delete: %d", w.Code)
	}
	if w := call(h, "GET", talk, ""); w.Code != 404 {
		t.Errorf("deleted conversation still there: %d", w.Code)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("files left behind: %v", left)
	}
}

func TestBrokenSummaryIsNotSaved(t *testing.T) {
	h, _ := transcriptApp(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, delta("## ภาพ")) // cut off
	})
	call(h, "PUT", talk, `{"lines":[{"en":"Hello."}]}`)
	call(h, "POST", talk+"/summary", `{}`)
	if w := call(h, "GET", talk, ""); strings.Contains(w.Body.String(), "summary") {
		t.Errorf("kept half a summary: %s", w.Body)
	}
}

func TestTranscriptRejects(t *testing.T) {
	h, dir := transcriptApp(t, func(http.ResponseWriter, *http.Request) { t.Error("Claude must not be called") })
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{"PUT", "/api/transcripts/..%2F..%2Fevil", `{"lines":[{"en":"x"}]}`, 404},
		{"PUT", "/api/transcripts/notes", `{"lines":[{"en":"x"}]}`, 404},
		{"DELETE", "/api/transcripts/..%2Fknowledge", "", 404},
		{"DELETE", talk, "", 404},
		{"PUT", talk, `{"lines":[]}`, 400},
		{"POST", talk + "/summary", `{}`, 404},
	} {
		if w := call(h, c.method, c.path, c.body); w.Code != c.want {
			t.Errorf("%s %s: got %d, want %d", c.method, c.path, w.Code, c.want)
		}
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("a rejected request created the folder")
	}
}
