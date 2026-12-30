// Tells the user's voice from other voices, on this machine only. Chrome's
// speech recognition does not say who is speaking, so this listens alongside it
// and compares the sound of each sentence (timbre and pitch) with the user's.
// Only averages of those numbers are kept, never audio.

const RATE = 16000;
const SIZE = 512; // samples per frame, 32 ms
const HOP = 256;
const BANDS = 26;
const COEFFS = 12;
export const DIMS = COEFFS * 2 + 1;

const hamming = Float32Array.from({ length: SIZE }, (_, i) => 0.54 - 0.46 * Math.cos((2 * Math.PI * i) / (SIZE - 1)));
const mel = (hz) => 2595 * Math.log10(1 + hz / 700);
const edges = Array.from({ length: BANDS + 2 }, (_, i) => {
  const m = mel(100) + ((mel(7000) - mel(100)) * i) / (BANDS + 1);
  return (700 * (10 ** (m / 2595) - 1) * SIZE) / RATE;
});

function power(frame) {
  const re = new Float32Array(SIZE);
  const im = new Float32Array(SIZE);
  for (let i = 0, j = 0; i < SIZE; i++) {
    re[j] = (frame[i] - (i ? 0.97 * frame[i - 1] : 0)) * hamming[i];
    let bit = SIZE >> 1;
    for (; j & bit; bit >>= 1) j ^= bit;
    j |= bit;
  }
  for (let len = 2; len <= SIZE; len <<= 1) {
    const half = len >> 1;
    for (let k = 0; k < half; k++) {
      const c = Math.cos((-2 * Math.PI * k) / len);
      const s = Math.sin((-2 * Math.PI * k) / len);
      for (let i = k; i < SIZE; i += len) {
        const r = re[i + half] * c - im[i + half] * s;
        const m = re[i + half] * s + im[i + half] * c;
        re[i + half] = re[i] - r;
        im[i + half] = im[i] - m;
        re[i] += r;
        im[i] += m;
      }
    }
  }
  return re.subarray(0, SIZE / 2).map((r, i) => r * r + im[i] * im[i]);
}

// Pitch of a voiced frame in Hz, or 0 for silence, noise and breath.
function pitch(frame) {
  let energy = 0;
  for (const v of frame) energy += v * v;
  if (energy / SIZE < 4e-6) return 0;
  let best = 0;
  let lag = 0;
  for (let l = RATE / 350; l <= RATE / 75; l++) {
    const L = Math.floor(l);
    let sum = 0;
    let a = 0;
    let b = 0;
    for (let i = 0; i + L < SIZE; i++) {
      sum += frame[i] * frame[i + L];
      a += frame[i] * frame[i];
      b += frame[i + L] * frame[i + L];
    }
    const r = sum / Math.sqrt(a * b + 1e-12);
    if (r > best + 0.02) { best = r; lag = L; }
  }
  return best > 0.6 ? RATE / lag : 0;
}

// The numbers that describe one voiced frame, or null when nobody speaks.
export function frameFeatures(frame) {
  const f0 = pitch(frame);
  if (!f0) return null;
  const spectrum = power(frame);
  const bands = new Float32Array(BANDS);
  for (let b = 0; b < BANDS; b++) {
    const [lo, mid, hi] = [edges[b], edges[b + 1], edges[b + 2]];
    let sum = 0;
    for (let i = Math.ceil(lo); i < hi; i++) sum += spectrum[i] * (i < mid ? (i - lo) / (mid - lo) : (hi - i) / (hi - mid));
    bands[b] = Math.log(sum + 1e-9);
  }
  const out = new Float32Array(COEFFS + 1);
  for (let c = 1; c <= COEFFS; c++) {
    for (let b = 0; b < BANDS; b++) out[c - 1] += bands[b] * Math.cos((Math.PI * c * (b + 0.5)) / BANDS);
  }
  out[COEFFS] = Math.log2(f0) * 12; // semitones
  return out;
}

// Cuts a stream of samples into frames and keeps the leftover for next time.
export function framer(onFrame) {
  let rest = new Float32Array(0);
  return (chunk) => {
    const all = new Float32Array(rest.length + chunk.length);
    all.set(rest);
    all.set(chunk, rest.length);
    let i = 0;
    for (; i + SIZE <= all.length; i += HOP) onFrame(all.subarray(i, i + SIZE));
    rest = all.slice(i);
  };
}

// One sentence as numbers: average timbre, how much it moves, middle pitch.
export function describe(frames) {
  const v = new Array(DIMS).fill(0);
  for (let c = 0; c < COEFFS; c++) {
    let sum = 0;
    let sq = 0;
    for (const f of frames) { sum += f[c]; sq += f[c] * f[c]; }
    v[c] = sum / frames.length;
    v[COEFFS + c] = Math.sqrt(Math.max(0, sq / frames.length - v[c] ** 2));
  }
  const pitches = frames.map((f) => f[COEFFS]).sort((a, b) => a - b);
  v[DIMS - 1] = pitches[pitches.length >> 1];
  return v;
}

// How far one person's sentences normally spread, per number. Measured on 14
// synthetic voices; real people vary more, so distances are only relative.
const SPREAD = [2.52, 1.98, 2.54, 2.21, 1.65, 1.41, 0.93, 0.78, 0.68, 0.67, 0.66, 0.7,
  1.66, 1.19, 1.03, 1.3, 0.65, 0.67, 0.54, 0.5, 0.51, 0.38, 0.39, 0.31, 1.07];
const NEAR = 2.35; // closer than this is the same person, when nothing else is known
const MIN_FRAMES = 20; // about a third of a second of voice
const CHUNK = 100; // frames per sample while learning
const KEEP = 60;

const average = (list) => list[0].map((_, d) => list.reduce((s, v) => s + v[d], 0) / list.length);
function distance(a, b) {
  let sum = 0;
  for (let d = 0; d < DIMS; d++) sum += ((a[d] - b[d]) / SPREAD[d]) ** 2;
  return Math.sqrt(sum / DIMS);
}

// Knows the user from lessons, and the other people from this conversation.
export class Speakers {
  constructor(mine = []) {
    this.mine = mine; // examples of the user's voice
    this.others = []; // examples of everybody else, forgotten when the page closes
  }

  get ready() { return this.mine.length > 0; }

  // Returns { who: 'me' | 'them' | '', sure }.
  judge(example) {
    if (!example || !this.ready) return { who: '', sure: false };
    const me = distance(example, average(this.mine));
    if (!this.others.length) {
      return { who: me < NEAR ? 'me' : 'them', sure: Math.abs(me - NEAR) > 0.4 };
    }
    // Several people can be on the other side: compare with the closest examples.
    const near = this.others.map((o) => distance(example, o)).sort((a, b) => a - b).slice(0, 2);
    const them = near.reduce((a, b) => a + b, 0) / near.length;
    // A new voice is far from everybody. It is still not the user.
    if (me > NEAR * 1.5) return { who: 'them', sure: true };
    return { who: me < them ? 'me' : 'them', sure: Math.abs(me - them) > 0.4 };
  }

  learn(example, who) {
    const list = who === 'me' ? this.mine : this.others;
    if (!example || list.includes(example)) return;
    this.forget(example);
    list.push(example);
    if (list.length > KEEP) list.shift();
  }

  forget(example) {
    this.mine = this.mine.filter((v) => v !== example);
    this.others = this.others.filter((v) => v !== example);
  }
}

export function examplesFrom(frames) {
  const out = [];
  for (let i = 0; i + CHUNK <= frames.length; i += CHUNK) out.push(describe(frames.slice(i, i + CHUNK)));
  return out;
}

// Listens to the microphone and remembers the last two minutes of numbers.
export class Ear {
  constructor() {
    this.heard = []; // { at, f }
    this.stream = null;
    this.context = null;
    this.starting = null;
  }

  start() {
    if (!this.starting) {
      const mine = this.starting = this.#open(() => this.starting === mine).catch((err) => {
        if (this.starting === mine) this.stop();
        throw err;
      });
    }
    return this.starting;
  }

  async #open(wanted) {
    await null; // lets start() note this attempt first
    // Chrome's clean-up would blur the difference between a person in the room
    // and one coming out of the loudspeaker.
    const stream = await navigator.mediaDevices.getUserMedia({
      audio: { echoCancellation: false, noiseSuppression: false, autoGainControl: false },
    });
    if (!wanted()) { // stopped while Chrome was asking: do not leave the mic open
      stream.getTracks().forEach((t) => t.stop());
      return;
    }
    this.stream = stream;
    const context = this.context = new AudioContext({ sampleRate: RATE });
    await context.audioWorklet.addModule('voice-worklet.js');
    if (!wanted()) return;
    const tap = new AudioWorkletNode(context, 'tap', { numberOfOutputs: 0, channelCount: 1, channelCountMode: 'explicit' });
    const cut = framer((frame) => {
      const f = frameFeatures(frame);
      if (!f) return;
      const at = performance.now();
      this.heard.push({ at, f });
      if (this.heard[0].at < at - 120000) this.heard.splice(0, 200);
    });
    tap.port.onmessage = (e) => cut(e.data);
    context.createMediaStreamSource(stream).connect(tap);
    await context.resume();
  }

  stop() {
    this.stream?.getTracks().forEach((t) => t.stop());
    this.context?.close().catch(() => {});
    this.stream = this.context = this.starting = null;
  }

  frames(from, to) { return this.heard.filter((h) => h.at >= from && h.at <= to).map((h) => h.f); }

  // One example of the voice heard in this time, or null when there was too little.
  example(from, to) {
    const frames = this.frames(from, to);
    return frames.length < MIN_FRAMES ? null : describe(frames);
  }
}
