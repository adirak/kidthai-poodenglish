// Shared by the meeting page and the practice page.

export const $ = (id) => document.getElementById(id);

export function el(tag, className, text = '') {
  const node = document.createElement(tag);
  node.className = className;
  node.textContent = text;
  return node;
}

function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  const use = document.createElementNS('http://www.w3.org/2000/svg', 'use');
  svg.setAttribute('aria-hidden', 'true');
  use.setAttribute('href', `icons.svg#i-${name}`);
  svg.append(use);
  return svg;
}

export function button(label, onClick, iconName) {
  const b = el('button', '', label);
  b.type = 'button';
  if (iconName) b.prepend(icon(iconName));
  b.addEventListener('click', onClick);
  return b;
}

export function notice(node, text) {
  node.textContent = text;
  node.hidden = !text;
}

// Reads English aloud and keeps the microphone from hearing it.
export function createSpeaker(listener) {
  let timer = 0;
  let current = null;
  return function speak(text) {
    const done = () => {
      clearTimeout(timer);
      listener.resume();
    };
    speechSynthesis.cancel();
    clearTimeout(timer);
    listener.pause();
    const u = new SpeechSynthesisUtterance(text);
    u.lang = 'en-US';
    u.rate = 0.9;
    const voices = speechSynthesis.getVoices().filter((v) => /^en/.test(v.lang));
    u.voice = voices.find((v) => /Google US English|Alex|Daniel|Aaron|Samantha/.test(v.name)) ?? voices[0] ?? null;
    // A cancelled utterance also ends; only the newest one may reopen the mic.
    current = u;
    u.onend = u.onerror = () => { if (current === u) done(); };
    timer = setTimeout(done, 4000 + text.length * 150); // in case Chrome never fires onend
    speechSynthesis.speak(u);
  };
}

// Splits a reply (EN:, then READ: and/or TH:) into its English and Thai lines.
// The model sometimes writes notes to itself, or starts over: only the last EN:
// block counts. `ready` turns true once Thai arrives, so the English is whole.
export function splitReply(text) {
  const start = [...text.matchAll(/^\s*EN:/gm)].at(-1)?.index;
  if (start !== undefined) {
    const parts = [];
    for (const line of text.slice(start).split('\n')) {
      const m = line.match(/^\s*(?:EN|READ|TH):\s*(.*)$/);
      if (m) parts.push(m[1].trim());
      else if (line.trim()) parts.push(`${parts.pop()} ${line.trim()}`);
    }
    return { ready: parts.length > 1, en: parts[0], thai: parts.slice(1) };
  }
  // No labels: the English is the line right before the first Thai one.
  const lines = text.split('\n').map((l) => l.trim()).filter(Boolean);
  const thai = lines.findIndex((l) => /[\u0E00-\u0E7F]/.test(l));
  if (thai < 1) return { ready: false, en: '', thai: [] };
  return { ready: true, en: lines[thai - 1], thai: lines.slice(thai) };
}

// What the notes lack, when the model says it cannot answer from them.
export const missingInfo = (text) => text.match(/^\s*NO_INFO:(.*)/m)?.[1].trim();

// Reads the server's reply: one JSON object per line.
export async function streamReply(url, body, onText, signal) {
  let res;
  try {
    res = await fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      signal,
    });
  } catch {
    throw new Error('ต่อแอปในเครื่องไม่ได้ เช็กว่าโปรแกรมยังรันอยู่');
  }
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error ?? 'เกิดข้อผิดพลาด ลองใหม่อีกครั้ง');
  }
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
  const cut = new Error('การเชื่อมต่อขาดกลางทาง ลองใหม่อีกครั้ง');
  let buffer = '';
  let text = '';
  for (;;) {
    const { value, done } = await reader.read().catch(() => { throw cut; });
    if (done) throw cut;
    buffer += value;
    const lines = buffer.split('\n');
    buffer = lines.pop();
    for (const line of lines) {
      const msg = JSON.parse(line);
      if (msg.type === 'delta') onText(text += msg.text);
      if (msg.type === 'error') throw new Error(msg.message);
      if (msg.type === 'done') return;
    }
  }
}

