// English to Thai with Chrome's built-in Translator API, on this machine.
// Messages wait in a queue until the language model is ready.

export class EnToThai {
  // on: { progress(0..1), ready(), failed(message) }
  constructor(on) {
    this.on = on;
    this.translator = null;
    this.creating = false;
    this.queue = [];
    this.busy = false;
  }

  // Must be called directly from a click: Chrome needs one to download the model.
  async prepare() {
    if (this.translator || this.creating) return;
    if (!('Translator' in self)) {
      this.on.failed('Chrome นี้ไม่มีตัวแปลในเครื่อง ต้องใช้ Chrome 138 ขึ้นไปบนคอมพิวเตอร์ ยังเห็นคำอังกฤษได้ตามปกติ');
      return;
    }
    this.creating = true;
    try {
      this.translator = await Translator.create({
        sourceLanguage: 'en',
        targetLanguage: 'th',
        monitor: (m) => m.addEventListener('downloadprogress', (e) => {
          if (!this.translator) this.on.progress(e.loaded);
        }),
      });
      this.on.ready();
      this.#run();
    } catch (err) {
      this.on.failed(err.name === 'NotAllowedError'
        ? 'Chrome ขอให้กดปุ่มก่อนโหลดตัวแปล กดหยุด แล้วกดเริ่มฟังอีกครั้ง'
        : err.name === 'NotSupportedError'
          ? 'Chrome เครื่องนี้ยังไม่รองรับแปลอังกฤษเป็นไทย ยังเห็นคำอังกฤษได้ตามปกติ'
          : 'โหลดตัวแปลไทยไม่สำเร็จ เช็กเน็ตและพื้นที่ดิสก์ แล้วกดหยุดและเริ่มฟังใหม่ ยังเห็นคำอังกฤษได้ตามปกติ');
    } finally {
      this.creating = false;
    }
  }

  // done(text) gets the Thai text, or null if this text could not be translated.
  // Newer text for the same key replaces text still waiting, so live speech
  // never builds up a backlog.
  add(key, text, done) {
    const waiting = this.queue.find((job) => job.key === key);
    if (waiting) Object.assign(waiting, { text, done });
    else this.queue.push({ key, text, done });
    this.#run();
  }

  clear() {
    this.queue = [];
  }

  async #run() {
    if (!this.translator || this.busy) return;
    this.busy = true;
    while (this.queue.length) {
      const { text, done } = this.queue.shift();
      try {
        done(await this.translator.translate(text));
      } catch {
        done(null);
      }
    }
    this.busy = false;
  }
}
