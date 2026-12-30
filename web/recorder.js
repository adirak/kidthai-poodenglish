// Saves the conversation on this machine while it happens. The whole text is
// sent each time, because translations and speaker corrections come later.

const pad = (n) => String(n).padStart(2, '0');

export class Recorder {
  // on: { state(ok) } reports whether the last save worked.
  constructor(on) {
    this.on = on;
    this.reset();
  }

  reset() {
    this.id = '';
    this.lines = [];
    this.saving = null;
    this.again = false;
  }

  add(line) {
    const now = new Date();
    this.id ||= `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}_${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`;
    line.at = `${pad(now.getHours())}:${pad(now.getMinutes())}`;
    this.lines.push(line);
    this.save();
  }

  // No timers: Chrome slows them down while the window is behind a video call.
  save() {
    if (!this.lines.length) return Promise.resolve();
    if (this.saving) {
      this.again = true;
      return this.saving;
    }
    const { id, lines } = this;
    const run = async () => {
      let ok;
      do {
        this.again = false;
        ok = await fetch(`/api/transcripts/${id}`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ lines }),
        }).then((r) => r.ok, () => false);
      } while (this.again && this.id === id);
      if (this.id === id) this.saving = null;
      this.on.state(ok);
    };
    return this.saving = run();
  }
}
