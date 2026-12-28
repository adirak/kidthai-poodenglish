package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeNotes(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoadKnowledge(t *testing.T) {
	dir := writeNotes(t, map[string]string{
		"a.txt": "\ufeffnote A\n", "sub/b.MD": "note B", ".DS_Store": "x", ".hidden/c.txt": "x",
		"empty.txt": " ", "scan.pdf": "%PDF", "bad.txt": "\xff\xfe\x00", "big.txt": strings.Repeat("x", maxKnowledgeBytes+1),
	})
	files, skipped, err := loadKnowledge(t.Context(), dir)
	if err != nil || len(files) != 2 || files[0].text != "note A" || files[1].text != "note B" {
		t.Fatalf("got %v %v", files, err)
	}
	if len(skipped) != 4 {
		t.Errorf("skipped %v", skipped)
	}
	if files, _, err := loadKnowledge(t.Context(), filepath.Join(dir, "missing")); err != nil || files != nil {
		t.Errorf("missing folder: %v %v", files, err)
	}
}

func TestLoadKnowledgeTotalLimit(t *testing.T) {
	half := strings.Repeat("x", maxKnowledgeBytes/2+1)
	files, skipped, _ := loadKnowledge(t.Context(), writeNotes(t, map[string]string{"a.txt": half, "b.txt": half}))
	if len(files) != 1 || len(skipped) != 1 {
		t.Errorf("got %d files, %d skipped", len(files), len(skipped))
	}
}

func TestLoadKnowledgeRichText(t *testing.T) {
	if _, err := os.Stat("/usr/bin/textutil"); err != nil {
		t.Skip("needs macOS textutil")
	}
	files, skipped, _ := loadKnowledge(t.Context(), writeNotes(t, map[string]string{"a.rtf": `{\rtf1\ansi hello notes}`}))
	if len(files) != 1 || files[0].text != "hello notes" {
		t.Errorf("got %v %v", files, skipped)
	}
}

func TestAnswer(t *testing.T) {
	var got claudeRequest
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		sse(delta("Yes.")+stop("end_turn"))(w, r)
	}))
	defer up.Close()
	c := newClaudeClient(config{apiKey: testKey, model: "m"})
	c.url = up.URL
	send := func(path, dir, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Host = listenAddr
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		(&server{claude: c, knowledge: dir}).handler().ServeHTTP(w, r)
		return w
	}
	ask := func(dir, body string) *httptest.ResponseRecorder { return send("/api/answer", dir, body) }
	dir := writeNotes(t, map[string]string{"skills.txt": "Knows pottery.", "job.md": "Wants a welder."})

	if w := ask(dir, `{"heard":["Hello."," Do you know\npottery? "]}`); w.Code != 200 || !strings.Contains(w.Body.String(), "Yes.") {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	prompt := got.Messages[0].Content
	if got.System != answerSystem || !strings.Contains(prompt, "Knows pottery.") || !strings.Contains(prompt, "- Hello.\n- Do you know pottery?\n") {
		t.Errorf("wrong prompt: %s", prompt)
	}
	notes, job, _ := strings.Cut(prompt, "</knowledge>")
	if strings.Contains(notes, "welder") || !strings.Contains(job, "<job>\n## File: job.md\nWants a welder.") {
		t.Errorf("job posting mixed with the user's notes: %s", prompt)
	}
	if w := ask(writeNotes(t, map[string]string{"job.md": "x"}), `{"heard":["Hi?"]}`); w.Code != http.StatusConflict {
		t.Errorf("only a job posting: got %d", w.Code)
	}

	// Practice interview.
	if w := send("/api/interview/question", dir, `{"turns":[{"question":"Q1?","answer":"A1"},{"question":"Q2?","answer":""}]}`); w.Code != 200 {
		t.Errorf("question: got %d %s", w.Code, w.Body)
	}
	if p := got.Messages[0].Content; got.System != questionSystem || !strings.Contains(p, "Interviewer: Q1?\nCandidate: A1\n") || !strings.Contains(p, "Candidate: (skipped)") {
		t.Errorf("question prompt: %s", p)
	}
	if w := send("/api/interview/question", dir, `{"turns":[]}`); w.Code != 200 {
		t.Errorf("first question: got %d", w.Code)
	}
	if w := send("/api/interview/feedback", dir, `{"question":"Q1?","answer":"A1"}`); w.Code != 200 {
		t.Errorf("feedback: got %d %s", w.Code, w.Body)
	}
	if p := got.Messages[0].Content; got.System != feedbackSystem || !strings.Contains(p, "<answer>\nA1\n</answer>") || strings.Contains(p, "pottery") {
		t.Errorf("feedback must see the answer but not the notes: %s", p)
	}
	if w := send("/api/interview/story", dir, `{"question":"Q1?","answer":"A1"}`); w.Code != 200 {
		t.Errorf("story: got %d %s", w.Code, w.Body)
	}
	if p := got.Messages[0].Content; got.System != storySystem || !strings.Contains(p, "pottery") || !strings.Contains(p, "A1") {
		t.Errorf("story prompt: %s", p)
	}
	if w := send("/api/interview/feedback", dir, `{"question":"Q1?","answer":" "}`); w.Code != http.StatusBadRequest {
		t.Errorf("empty answer: got %d", w.Code)
	}
	if w := send("/api/interview/question", dir, `{"turns":[{"question":"q","answer":"`+strings.Repeat("a", maxInterviewRunes)+`"}]}`); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("long interview: got %d", w.Code)
	}

	if w := ask(t.TempDir(), `{"heard":["Hi?"]}`); w.Code != http.StatusConflict {
		t.Errorf("empty folder: got %d", w.Code)
	}
	if w := ask(dir, `{"heard":[" "]}`); w.Code != http.StatusBadRequest {
		t.Errorf("nothing heard: got %d", w.Code)
	}
}
