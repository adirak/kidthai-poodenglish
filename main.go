// KidThai PoodEnglish: think in Thai, speak in English. Runs on this machine only.
package main

import (
	"log"
	"net/http"
	"os"
	"time"
)

const (
	listenPort = "8765"
	listenAddr = "127.0.0.1:" + listenPort
)

func main() {
	cfg, err := loadConfig(".env")
	if err != nil {
		log.Fatalf("อ่านไฟล์ .env ไม่ได้: %v", err)
	}
	backend, claude := newClaude(cfg, findClaudeCLI())
	switch backend {
	case "api":
		log.Printf("ช่วยพูดผ่าน Claude API (โมเดล %s)", cfg.model)
	case "cli":
		log.Printf("ช่วยพูดผ่าน Claude Code ในเครื่อง ใช้โควตาแพ็กเกจของคุณ (โมเดล %s)", cfg.model)
	default:
		log.Print("ไม่พบทั้ง ANTHROPIC_API_KEY และ Claude Code: ฟังและแปลอังกฤษใช้ได้ แต่ฝั่งช่วยพูดยังใช้ไม่ได้")
	}
	if err := os.MkdirAll(knowledgeDir, 0o700); err != nil {
		log.Printf("สร้างโฟลเดอร์ %s ไม่ได้", knowledgeDir)
	}
	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           (&server{claude: claude, backend: backend, knowledge: knowledgeDir, transcripts: transcripts{dir: transcriptsDir}}).handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("เปิด Chrome ที่ http://%s", listenAddr)
	log.Fatal(srv.ListenAndServe())
}
