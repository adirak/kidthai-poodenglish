// Hands microphone samples to the page. It runs on the audio thread, so it is
// not slowed down when the window is behind a video call.
registerProcessor('tap', class extends AudioWorkletProcessor {
  constructor() {
    super();
    this.buffer = new Float32Array(2048);
    this.used = 0;
  }

  process([input]) {
    const samples = input[0];
    if (!samples) return true;
    if (this.used + samples.length > this.buffer.length) {
      this.port.postMessage(this.buffer.slice(0, this.used));
      this.used = 0;
    }
    this.buffer.set(samples, this.used);
    this.used += samples.length;
    return true;
  }
});
