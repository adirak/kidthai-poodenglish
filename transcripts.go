package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

const (
	// Kept outside the knowledge folder: old conversations are never sent along
	// with other questions.
	transcriptsDir     = "private/transcripts"
	maxTranscriptBytes = 4 << 20
)

// spokenLine is one thing somebody said in a meeting. Text only, never audio.
type spokenLine struct {
	At   string `json:"at"`  // local time, "14:05"
	Who  string `json:"who"` // "me", "them" or "" when not known
	En   string `json:"en"`
	Thai string `json:"th"`
}

type transcript struct {
	Lines   []spokenLine `json:"lines"`
	Summary string       `json:"summary,omitempty"`
}

// transcripts keeps one JSON file per conversation.
type transcripts struct {
	dir string
	mu  sync.Mutex
}

// The page names a conversation by its start time. Nothing else is accepted, so
// an id can never point outside the folder.
var transcriptID = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{6}$`)

func (t *transcripts) path(id string) string { return filepath.Join(t.dir, id+".json") }

func (t *transcripts) read(id string) (out transcript, err error) {
	b, err := os.ReadFile(t.path(id))
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out)
}

// change edits one conversation and replaces its file in one step, so a crash
// cannot leave half a file. With create unset, a deleted one stays deleted.
func (t *transcripts) change(id string, create bool, edit func(*transcript)) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	cur, err := t.read(id)
	if err != nil && !(create && errors.Is(err, fs.ErrNotExist)) {
		return err
	}
	edit(&cur)
	b, err := json.MarshalIndent(cur, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(t.dir, ".saving-*") // created with mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(b)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), t.path(id))
}

type transcriptInfo struct {
	ID         string `json:"id"`
	Lines      int    `json:"lines"`
	First      string `json:"first"`
	Summarized bool   `json:"summarized"`
}

func (s *server) listTranscripts(w http.ResponseWriter, _ *http.Request) {
	list := []transcriptInfo{}
	entries, err := os.ReadDir(s.transcripts.dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusInternalServerError, "อ่านโฟลเดอร์บทสนทนาไม่ได้")
		return
	}
	for _, e := range entries {
		id := strings.TrimSuffix(e.Name(), ".json")
		if !transcriptID.MatchString(id) {
			continue
		}
		info := transcriptInfo{ID: id, First: "(เปิดไฟล์นี้ไม่ได้)"}
		if t, err := s.transcripts.read(id); err == nil {
			info.Lines, info.Summarized, info.First = len(t.Lines), t.Summary != "", ""
			if len(t.Lines) > 0 {
				info.First = t.Lines[0].En
			}
		}
		list = append(list, info)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID > list[j].ID })
	writeJSON(w, http.StatusOK, list)
}

// withTranscript checks the id before anything touches the disk.
func (s *server) withTranscript(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !transcriptID.MatchString(id) {
			writeError(w, http.StatusNotFound, "ไม่พบบทสนทนานี้")
			return
		}
		next(w, r, id)
	}
}

func (s *server) getTranscript(w http.ResponseWriter, _ *http.Request, id string) {
	t, err := s.transcripts.read(id)
	if err != nil {
		transcriptError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// saveTranscript takes the whole conversation each time: translations and
// speaker corrections arrive after the words themselves.
func (s *server) saveTranscript(w http.ResponseWriter, r *http.Request, id string) {
	var in struct {
		Lines []spokenLine `json:"lines"`
	}
	if !readJSONUpTo(w, r, &in, maxTranscriptBytes) {
		return
	}
	if len(in.Lines) == 0 {
		writeError(w, http.StatusBadRequest, "ยังไม่มีบทสนทนาให้บันทึก")
		return
	}
	if err := s.transcripts.change(id, true, func(t *transcript) { t.Lines = in.Lines }); err != nil {
		transcriptError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) deleteTranscript(w http.ResponseWriter, _ *http.Request, id string) {
	s.transcripts.mu.Lock()
	err := os.Remove(s.transcripts.path(id))
	s.transcripts.mu.Unlock()
	if err != nil {
		transcriptError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// summarize writes a Thai summary and keeps it with the conversation.
func (s *server) summarize(w http.ResponseWriter, r *http.Request, id string) {
	t, err := s.transcripts.read(id)
	if err != nil {
		transcriptError(w, err)
		return
	}
	if len(t.Lines) == 0 {
		writeError(w, http.StatusBadRequest, "ยังไม่มีบทสนทนาให้สรุป")
		return
	}
	text, ok := s.relay(w, r, summarySystem, summaryPrompt(id, t.Lines))
	if !ok || strings.TrimSpace(text) == "" {
		return
	}
	if err := s.transcripts.change(id, false, func(t *transcript) { t.Summary = strings.TrimSpace(text) }); err != nil {
		log.Print("could not save a summary")
	}
}

func transcriptError(w http.ResponseWriter, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusNotFound, "ไม่พบบทสนทนานี้")
		return
	}
	log.Print("could not read or write a saved conversation") // never its content
	writeError(w, http.StatusInternalServerError, "อ่านหรือบันทึกบทสนทนาลงเครื่องไม่ได้")
}
