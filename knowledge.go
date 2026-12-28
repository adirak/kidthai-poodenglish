package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	knowledgeDir = "private/knowledge"
	// Everything is sent with each question, so size costs speed.
	maxKnowledgeBytes = 400 << 10
)

type knowledgeFile struct {
	name string
	text string
}

type skippedFile struct {
	Name   string `json:"name"`
	Reason string `json:"reason"` // Thai, shown to the user
}

// isJob reports whether the file is a job posting (job.md, "Job - backend.txt").
func (f knowledgeFile) isJob() bool {
	return strings.HasPrefix(strings.ToLower(filepath.Base(f.name)), "job")
}

// loadKnowledge reads the user's own notes. It runs on every request, so files
// can be added or edited while the app is open. Files it cannot use are
// reported, never dropped silently.
func loadKnowledge(ctx context.Context, dir string) (files []knowledgeFile, skipped []skippedFile, err error) {
	total := 0
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") && path != dir {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		name, _ := filepath.Rel(dir, path)
		text, reason := readKnowledge(ctx, path)
		if reason == "" && total+len(text) > maxKnowledgeBytes {
			reason = "รวมทุกไฟล์แล้วใหญ่เกินไป"
		}
		if reason != "" {
			skipped = append(skipped, skippedFile{name, reason})
			return nil
		}
		total += len(text)
		files = append(files, knowledgeFile{name, text})
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return files, skipped, err
}

func readKnowledge(ctx context.Context, path string) (text, reason string) {
	var b []byte
	var err error
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".md", ".markdown", ".csv", ".tsv", ".json", ".yaml", ".yml":
		if info, serr := os.Stat(path); serr == nil && info.Size() > maxKnowledgeBytes {
			return "", "ไฟล์ใหญ่เกินไป"
		}
		b, err = os.ReadFile(path)
	case ".docx", ".doc", ".rtf", ".odt", ".html", ".htm":
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		// textutil comes with macOS. An absolute path is never read as an option.
		abs, aerr := filepath.Abs(path)
		if aerr != nil {
			return "", "อ่านไฟล์ไม่ได้"
		}
		b, err = exec.CommandContext(ctx, "/usr/bin/textutil", "-convert", "txt", "-stdout", abs).Output()
	default:
		return "", "ยังไม่รองรับไฟล์ชนิดนี้"
	}
	if err != nil {
		return "", "อ่านไฟล์ไม่ได้"
	}
	if !utf8.Valid(b) {
		return "", "ไฟล์ไม่ใช่ข้อความแบบ UTF-8"
	}
	text = strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
	if text == "" {
		return "", "ไฟล์ว่าง"
	}
	return text, ""
}
