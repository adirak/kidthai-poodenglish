package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"
)

//go:embed web
var webFiles embed.FS

const (
	maxInputRunes     = 2000
	maxHeardRunes     = 8000
	maxInterviewRunes = 40000
)

type server struct {
	claude      claude
	backend     string      // "api", "cli" or "none"
	knowledge   string      // folder with the user's notes
	transcripts transcripts // saved conversations
}

func (s *server) handler() http.Handler {
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err) // the embedded folder is fixed at build time
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/status", s.status)
	mux.HandleFunc("POST /api/translate", s.translate)
	mux.HandleFunc("GET /api/knowledge", s.listKnowledge)
	mux.HandleFunc("POST /api/answer", s.answer)
	mux.HandleFunc("POST /api/interview/question", s.nextQuestion)
	mux.HandleFunc("POST /api/interview/feedback", s.feedback)
	mux.HandleFunc("POST /api/interview/story", s.story)
	mux.HandleFunc("GET /api/transcripts", s.listTranscripts)
	mux.HandleFunc("GET /api/transcripts/{id}", s.withTranscript(s.getTranscript))
	mux.HandleFunc("PUT /api/transcripts/{id}", s.withTranscript(s.saveTranscript))
	mux.HandleFunc("DELETE /api/transcripts/{id}", s.withTranscript(s.deleteTranscript))
	mux.HandleFunc("POST /api/transcripts/{id}/summary", s.withTranscript(s.summarize))
	return guard(mux)
}

// guard accepts requests only from this app's own pages. Without it, any site
// open in the browser could reach the local server and spend the user's API
// credit (cross-site requests, DNS rebinding).
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func allowedHost(host string) bool {
	return host == listenAddr || host == "localhost:"+listenPort
}

func (s *server) status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"backend": s.backend})
}

func (s *server) translate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		writeError(w, http.StatusBadRequest, "ยังไม่มีข้อความให้แปล")
		return
	}
	if utf8.RuneCountInString(text) > maxInputRunes {
		writeError(w, http.StatusRequestEntityTooLarge, "ข้อความยาวเกินไป แบ่งเป็นช่วงสั้นๆ")
		return
	}
	s.relay(w, r, translateSystem, translatePrompt(text))
}

func (s *server) listKnowledge(w http.ResponseWriter, r *http.Request) {
	files, skipped, err := loadKnowledge(r.Context(), s.knowledge)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "อ่านโฟลเดอร์คลังความรู้ไม่ได้")
		return
	}
	if skipped == nil {
		skipped = []skippedFile{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": len(files), "skipped": skipped})
}

// answer suggests a reply to what the other side just said, using only the
// user's own notes for facts about them.
func (s *server) answer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Heard []string `json:"heard"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	var heard []string
	size := 0
	for _, line := range in.Heard {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			heard = append(heard, line)
			size += utf8.RuneCountInString(line)
		}
	}
	if len(heard) == 0 {
		writeError(w, http.StatusBadRequest, "ยังไม่ได้ยินคำถาม")
		return
	}
	if size > maxHeardRunes {
		writeError(w, http.StatusRequestEntityTooLarge, "บทสนทนาที่ส่งมายาวเกินไป")
		return
	}
	if files, ok := s.notes(w, r); ok {
		s.relay(w, r, answerSystem, answerPrompt(files, heard))
	}
}

// notes loads the user's files, or tells the page why it cannot.
func (s *server) notes(w http.ResponseWriter, r *http.Request) ([]knowledgeFile, bool) {
	files, _, err := loadKnowledge(r.Context(), s.knowledge)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "อ่านโฟลเดอร์คลังความรู้ไม่ได้")
		return nil, false
	}
	for _, f := range files {
		if !f.isJob() {
			return files, true
		}
	}
	writeError(w, http.StatusConflict, "ยังไม่มีประวัติของคุณในคลังความรู้ วางไฟล์ใน "+knowledgeDir+" ก่อน")
	return nil, false
}

// nextQuestion asks one practice interview question. The page holds the whole
// interview; nothing is kept here or written to disk.
func (s *server) nextQuestion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Turns []turn `json:"turns"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	size := 0
	for _, t := range in.Turns {
		size += utf8.RuneCountInString(t.Question) + utf8.RuneCountInString(t.Answer)
	}
	if size > maxInterviewRunes {
		writeError(w, http.StatusRequestEntityTooLarge, "ซ้อมรอบนี้ยาวมากแล้ว กดเริ่มรอบใหม่")
		return
	}
	if files, ok := s.notes(w, r); ok {
		s.relay(w, r, questionSystem, questionPrompt(files, in.Turns))
	}
}

// feedback improves the user's English. It does not get their notes.
func (s *server) feedback(w http.ResponseWriter, r *http.Request) {
	if t, ok := readTurn(w, r); ok {
		s.relay(w, r, feedbackSystem, t.prompt()+"\n\n"+tenseReminder)
	}
}

// story points to something true in the user's notes that fits the question.
func (s *server) story(w http.ResponseWriter, r *http.Request) {
	t, ok := readTurn(w, r)
	if !ok {
		return
	}
	if files, ok := s.notes(w, r); ok {
		s.relay(w, r, storySystem, materials(files)+t.prompt()+"\n\n"+tenseReminder)
	}
}

func readTurn(w http.ResponseWriter, r *http.Request) (in turn, ok bool) {
	if !readJSON(w, r, &in) {
		return in, false
	}
	in.Question, in.Answer = strings.TrimSpace(in.Question), strings.TrimSpace(in.Answer)
	if in.Question == "" || in.Answer == "" {
		writeError(w, http.StatusBadRequest, "ยังไม่มีคำตอบให้ดู")
		return in, false
	}
	if utf8.RuneCountInString(in.Question)+utf8.RuneCountInString(in.Answer) > maxHeardRunes {
		writeError(w, http.StatusRequestEntityTooLarge, "คำตอบยาวเกินไป ลองตอบให้สั้นลง")
		return in, false
	}
	return in, true
}

// relay streams Claude's reply to the page as one JSON object per line:
// {"type":"delta","text":...}, then {"type":"done"} or {"type":"error","message":...}.
// It returns the text, and whether the reply arrived whole.
func (s *server) relay(w http.ResponseWriter, r *http.Request, system, prompt string) (string, bool) {
	var full strings.Builder
	rc := http.NewResponseController(w)
	enc := json.NewEncoder(w)
	started := false
	send := func(v map[string]string) error {
		if !started {
			w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
			started = true
		}
		if err := enc.Encode(v); err != nil {
			return err
		}
		return rc.Flush()
	}

	err := s.claude.stream(r.Context(), system, prompt, func(t string) error {
		full.WriteString(t)
		return send(map[string]string{"type": "delta", "text": t})
	})
	if err == nil {
		send(map[string]string{"type": "done"})
		return full.String(), true
	}
	if r.Context().Err() != nil {
		return "", false // the page went away
	}
	msg := "เกิดข้อผิดพลาดในแอป ลองใหม่อีกครั้ง"
	var ce *claudeError
	if errors.As(err, &ce) {
		msg = ce.userMsg
		log.Print(ce) // status and kind only, never the conversation or the key
	} else {
		log.Print("internal error while relaying a reply")
	}
	if !started {
		status := http.StatusBadGateway
		if ce == errNoClaude {
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, msg)
		return "", false
	}
	send(map[string]string{"type": "error", "message": msg})
	return "", false
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONUpTo(w, r, v, 256<<10)
}

func readJSONUpTo(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "ต้องส่งเป็น JSON")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "อ่านข้อมูลที่ส่งมาไม่ได้")
		return false
	}
	return true
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
