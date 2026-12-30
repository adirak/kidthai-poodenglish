# KidThai PoodEnglish

**คิดไทย พูดอังกฤษ** · Think in Thai, speak in English.

[ภาษาไทย](#ภาษาไทย) · [English](#english)

![หน้าประชุม: คำอังกฤษที่ได้ยินพร้อมคำแปลไทยอยู่ซ้าย ประโยคที่ช่วยพูดอยู่ขวา](docs/meeting.png)

![หน้าซ้อมสัมภาษณ์: คำถาม คำตอบ และคำแนะนำ](docs/practice.png)

*บทสนทนาในภาพเป็นตัวอย่างสมมติ · The conversations shown are made up.*

## ภาษาไทย

เว็บแอปที่รันในเครื่อง Mac ของคุณเอง สำหรับคนที่รู้คำตอบอยู่แล้ว แค่นึกเป็นอังกฤษไม่ทัน ความคิดเป็นของคุณ AI ช่วยเรื่องภาษา

### ทำอะไรได้

**ประชุม**
- ฟังอีกฝ่าย: ถอดเสียงอังกฤษสด พร้อมคำแปลไทยใต้ข้อความ
- ช่วยพูด: พิมพ์หรือพูดไทย ได้อังกฤษง่ายๆ ไม่เกิน 2 ประโยค พร้อมคำอ่านและเสียงอ่าน
- แยกคนพูด: สอนให้จำเสียงคุณราว 20 วินาที แล้วแอปจะติดป้าย "เขาถาม" / "เราตอบ" ให้ กดป้ายเพื่อแก้
- บันทึกและสรุป: เก็บบทสนทนาเป็นข้อความ เปิดดู สรุปเป็นไทย หรือลบได้ในหน้าประวัติ
- แนะคำตอบ: แนะจากไฟล์ของคุณเท่านั้น ถ้าไม่มีข้อมูลจะบอกว่าไม่มี กดเอง หรือเปิดสวิตช์ "อัตโนมัติ"

**ซ้อมสัมภาษณ์**
- ถามทีละข้อจากประวัติและประกาศงานของคุณ และถามต่อจากคำตอบ
- คิดไม่ออก: กด "ช่วยคิดคำตอบ" ได้คำตอบตัวอย่างจากไฟล์ของคุณ พร้อมคำอ่านและคำแปล
- หลังตอบ: อังกฤษที่ง่ายขึ้น จุดที่ควรปรับ 1 ข้อ และเรื่องจริงจากประวัติที่ควรหยิบมาเล่า

### ต้องมี
- macOS และ Google Chrome 138 ขึ้นไป
- [Go](https://go.dev/dl/) 1.24 ขึ้นไป
- ทางเรียก Claude อย่างใดอย่างหนึ่ง (ไม่มีก็ยังฟังและแปลอังกฤษเป็นไทยได้)
  - [Claude Code](https://code.claude.com/docs) ที่ล็อกอินแล้ว ใช้โควตาแพ็กเกจของคุณ หรือ
  - API key จาก [Claude Console](https://platform.claude.com) คิดเงินตามใช้

### วิธีรัน
```sh
git clone https://github.com/adirak/kidthai-poodenglish.git
cd kidthai-poodenglish
go run .
```
เปิด http://127.0.0.1:8765 ใน Chrome กด **เริ่มฟัง** แล้วอนุญาตให้ใช้ไมค์ ครั้งแรก Chrome จะโหลดตัวแปลไทยก่อน

**ถ้าจะใช้ API key:** รัน `cp .env.example .env` ใส่ key ใน `.env` แล้วรันโปรแกรมใหม่ ถ้ามี key แอปจะใช้ API แทน Claude Code เปลี่ยนโมเดลได้ที่ `ANTHROPIC_MODEL`

### คลังความรู้
วางไฟล์ใน `private/knowledge/` (โฟลเดอร์สร้างเองตอนรันครั้งแรก)
- ประวัติ งาน ทักษะของคุณ: ตั้งชื่ออะไรก็ได้ เช่น `profile.md`
- ประกาศงาน: ชื่อไฟล์ต้องขึ้นต้นด้วย `job` เช่น `job.md` แอปจะได้ไม่เข้าใจผิดว่าเป็นประสบการณ์ของคุณ
- รองรับ txt, md, csv, tsv, json, yaml, docx, doc, rtf, odt, html ยังไม่รองรับ PDF

### ความเป็นส่วนตัว
- Chrome ส่งเสียงจากไมค์ไปถอดคำที่ Google ส่วนการแปลอังกฤษเป็นไทยทำในเครื่อง
- ข้อความที่กดแปลจะส่งไปที่ Claude
- เมื่อแนะคำตอบหรือซ้อมสัมภาษณ์ จะส่งไฟล์ในคลังความรู้กับบทสนทนาที่เกี่ยวข้องไปที่ Claude ด้วย
- เปิดสวิตช์ "บันทึก" (เปิดอยู่แต่แรก) ข้อความในหน้าประชุมจะเก็บใน `private/transcripts/` ของเครื่องนี้ ไม่เก็บเสียง ควรบอกอีกฝ่ายก่อน กดสรุปแล้วบทสนทนานั้นจะส่งไปที่ Claude
- การจำเสียงเก็บเป็นตัวเลขลักษณะเสียงใน Chrome ของเครื่องนี้ ลบได้จากปุ่ม "เสียงผม"
- เปิดให้เข้าได้จากเครื่องนี้เท่านั้น
- `private/` และ `.env` อยู่ใน `.gitignore`

### ข้อจำกัด
- แอปฟังจากไมค์ จะไม่ได้ยินเสียงที่ออกหูฟัง ให้เปิดเสียงประชุมออกลำโพง
- ฟังได้ทีละภาษา ระหว่างพูดไทยหรือเปิดเสียงอ่าน แอปจะหยุดฟังอีกฝ่ายชั่วคราว
- การแยกคนพูดผิดได้ โดยเฉพาะเสียงคล้ายกันหรือพูดแทรกกันโดยไม่เว้นจังหวะ
- AI ผิดได้ อ่านความหมายไทยก่อนพูด และเช็กก่อนว่างานนั้นอนุญาตให้ใช้ AI ช่วย

## English

A web app that runs on your own Mac, for Thai speakers who know the answer but cannot find the English fast enough. The ideas are yours; the AI helps with the language.

### What it does

**Meeting**
- Listen: live English transcript with a Thai translation under each message.
- Speak: type or say it in Thai, get at most two simple English sentences with a Thai-script reading and audio.
- Tell speakers apart: teach it your voice for about 20 seconds and it labels each message as theirs or yours. Press a label to correct it.
- Save and summarize: conversations are kept as text; read, summarize in Thai or delete them on the history page.
- Suggest an answer: drawn only from your own files, and it says so when they do not cover the question. Press the button, or switch on "อัตโนมัติ" (automatic).

**Interview practice**
- One question at a time, based on your background and the job posting, with follow-ups on what you said.
- Stuck? Press "ช่วยคิดคำตอบ" (help me answer) for a suggested answer from your own files, with a reading and its Thai meaning.
- After each answer: simpler English, one thing to improve, and a true story from your background worth telling.

### Requirements
- macOS and Google Chrome 138 or later
- [Go](https://go.dev/dl/) 1.24 or later
- One way to reach Claude (listening and English-to-Thai translation work without it)
  - [Claude Code](https://code.claude.com/docs), signed in, using your own plan; or
  - an API key from the [Claude Console](https://platform.claude.com), billed per use

### Run
```sh
git clone https://github.com/adirak/kidthai-poodenglish.git
cd kidthai-poodenglish
go run .
```
Open http://127.0.0.1:8765 in Chrome, press **เริ่มฟัง** (start listening) and allow the microphone. Chrome downloads its Thai translation model the first time.

**To use an API key:** run `cp .env.example .env`, put the key in `.env` and restart. When a key is set, the app uses the API instead of Claude Code. Change the model with `ANTHROPIC_MODEL`.

### Your knowledge folder
Put files in `private/knowledge/`, which is created on first run.
- Your background, work and skills: any file name, such as `profile.md`.
- Job postings: the name must start with `job`, such as `job.md`, so that requirements are not mistaken for your experience.
- Supported: txt, md, csv, tsv, json, yaml, docx, doc, rtf, odt, html. PDF is not supported yet.

### Privacy
- Chrome sends microphone audio to Google for transcription. English-to-Thai translation runs on your Mac.
- Text you ask to translate goes to Claude.
- Answer suggestions and interview practice also send your knowledge files and the relevant conversation to Claude.
- While the "บันทึก" (record) switch is on, which is the default, the meeting page saves its text to `private/transcripts/` on this machine. Audio is never saved. Tell the other side first. Asking for a summary sends that conversation to Claude.
- Your voice is remembered as numbers describing its sound, in Chrome on this machine. Delete it from the "เสียงผม" (my voice) button.
- The app accepts connections from this machine only.
- `private/` and `.env` are in `.gitignore`.

### Limits
- It hears through the microphone, not your headphones, so play the meeting through speakers.
- Speaker labels can be wrong, above all with similar voices or when people talk without a pause between them.
- It listens to one language at a time and pauses while you speak Thai or play audio.
- AI makes mistakes. Read the Thai meaning before you speak, and check that AI help is allowed where you use it.

### Development
```sh
go test ./...   # uses a fake Claude; never calls the real one
```
The server is Go with the standard library only. The page is plain HTML, CSS and JavaScript in `web/`, embedded in the binary, with no build step.
