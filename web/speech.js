// Continuous speech recognition that reconnects by itself.
// Chrome ends a session after silence or a network drop, so onend starts a new one.

const FATAL = {
  'not-allowed': 'Chrome ยังไม่ได้รับอนุญาตให้ใช้ไมค์ กดไอคอนข้างช่องที่อยู่เว็บเพื่ออนุญาต และเช็ก System Settings > Privacy & Security > Microphone แล้วกดเริ่มฟังอีกครั้ง',
  'service-not-allowed': 'Chrome ไม่อนุญาตให้ใช้บริการถอดเสียง เช็กการตั้งค่าไมค์ของ Chrome และ macOS',
  'audio-capture': 'ไม่พบไมค์ เช็กว่าเสียบไมค์และเลือกไมค์ถูกตัวใน Chrome',
  'language-not-supported': 'Chrome ถอดเสียงภาษานี้ไม่ได้',
};
const LOCALE = { en: 'en-US', th: 'th-TH' };

export const supported = 'webkitSpeechRecognition' in window;

export class Listener {
  // on: { state(name), interim(lang, text), final(lang, text), ended(lang), error(message) }
  constructor(on) {
    this.on = on;
    this.wanted = false;
    this.paused = false;
    this.lang = 'en';
    this.rec = null;
    this.timer = 0;
    this.failures = 0;
  }

  start(lang) {
    this.wanted = true;
    this.lang = lang;
    this.on.state(this.paused ? 'paused' : 'connecting');
    if (!this.rec) this.#begin();
    else this.rec.stop(); // onend starts again in the new language
  }

  stop() {
    this.wanted = false;
    clearTimeout(this.timer);
    this.rec?.stop();
    this.on.state('off');
  }

  // Used while the app reads English aloud, so it does not hear itself.
  pause() {
    this.paused = true;
    if (this.wanted) this.on.state('paused');
    clearTimeout(this.timer);
    this.rec?.stop();
  }

  resume() {
    if (!this.paused) return;
    this.paused = false;
    if (!this.wanted) return;
    this.on.state('connecting');
    if (!this.rec) this.#begin(); // otherwise onend does it
  }

  #begin() {
    clearTimeout(this.timer);
    if (this.paused) return;
    const rec = new webkitSpeechRecognition();
    const lang = this.lang;
    const startedAt = Date.now();
    let interim = '';
    let nextFinal = 0;
    rec.appLang = lang;
    rec.lang = LOCALE[lang];
    rec.continuous = true;
    rec.interimResults = true;

    rec.onstart = () => {
      if (this.wanted && !this.paused && this.lang === lang) this.on.state('on');
    };
    rec.onresult = (e) => {
      this.failures = 0;
      this.on.error('');
      interim = '';
      for (let i = e.resultIndex; i < e.results.length; i++) {
        const text = e.results[i][0].transcript.trim();
        if (!e.results[i].isFinal) {
          interim += (interim && lang === 'en' ? ' ' : '') + text;
        } else if (i >= nextFinal) {
          nextFinal = i + 1;
          if (text) this.on.final(lang, text);
        }
      }
      this.on.interim(lang, interim);
    };
    rec.onerror = (e) => {
      if (FATAL[e.error]) {
        this.wanted = false;
        this.on.state('off');
        this.on.error(FATAL[e.error]);
      } else if (e.error === 'network') {
        this.failures++;
        this.on.error('ต่อบริการถอดเสียงไม่ได้ กำลังลองต่อใหม่เอง เช็กอินเทอร์เน็ตด้วย');
      }
      // no-speech and aborted are normal: onend reconnects.
    };
    rec.onend = () => {
      this.rec = null;
      // A dropped session can leave words that never became final. Keep them.
      if (interim) this.on.final(lang, interim);
      this.on.interim(lang, '');
      this.on.ended(lang);
      if (this.wanted && !this.paused && !this.rec) this.#retry(Date.now() - startedAt);
    };

    this.rec = rec;
    this.on.state('connecting');
    try {
      rec.start();
    } catch {
      this.rec = null;
      this.failures++;
      this.#retry(0);
    }
  }

  #retry(lastedMs) {
    if (lastedMs > 5000) this.failures = 0;
    this.on.state('connecting');
    const delay = Math.min(100 * 2 ** this.failures, 8000);
    this.timer = setTimeout(() => this.#begin(), delay);
  }
}
