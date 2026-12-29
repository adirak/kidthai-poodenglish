import { $, button, createSpeaker, el, missingInfo, notice, splitReply, streamReply } from './common.js';
import { Listener, supported } from './speech.js';
import { EnToThai } from './translator.js';

const chat = $('chat');
const cards = $('cards');
const thai = $('thai');

// Adds content and follows it down, unless the user has scrolled up to reread.
function follow(box, change) {
  const atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 80 || box.scrollTop === box.pinned;
  change();
  if (atBottom) toNewest(box);
}

// Shows the end of the list, but never scrolls past the start of the newest
// item: its first line is the English to read.
function toNewest(box) {
  const last = box.lastElementChild;
  const top = last ? last.getBoundingClientRect().top - box.getBoundingClientRect().top + box.scrollTop : 0;
  box.scrollTop = box === cards ? top : box.scrollHeight;
  box.pinned = box.scrollTop; // still here later means the user has not scrolled
}

// Keep the newest words in view when the window changes size.
window.addEventListener('resize', () => {
  toNewest(chat);
  toNewest(cards);
});

// ---- Left: hear the other side ----

const trText = $('tr-msg').querySelector('span');
const trBar = $('tr-msg').querySelector('progress');
const translator = new EnToThai({
  progress(p) {
    $('tr-msg').hidden = false;
    trText.textContent = `กำลังโหลดตัวแปลไทยครั้งแรก ${Math.round(p * 100)}% (คำแปลจะตามมาเอง)`;
    trBar.hidden = false;
    trBar.value = p;
  },
  ready() { $('tr-msg').hidden = true; },
  failed(message) {
    $('tr-msg').hidden = false;
    trText.textContent = message;
    trBar.hidden = true;
  },
});

const LIVE_EVERY = 600; // ms between translations of a sentence still being spoken
const heard = []; // the last things said, for answer suggestions
let autoTimer = 0;
let live = null; // the message being spoken now: { root, en, th }
let liveTimer = 0;

function openMessage() {
  chat.querySelector('.empty')?.remove();
  const m = { root: el('div', 'msg live'), en: el('p', 'en'), th: el('p', 'th') };
  m.en.lang = 'en';
  m.root.append(m.en, m.th);
  chat.append(m.root);
  return m;
}

function translateMessage(m, isFinal) {
  translator.add(m, m.en.textContent, (result) => follow(chat, () => {
    if (result !== null) m.th.textContent = result;
    else if (isFinal) m.th.textContent = '(แปลข้อความนี้ไม่สำเร็จ)';
  }));
}

function showInterim(text) {
  if (!text) return;
  clearTimeout(autoTimer); // still talking
  follow(chat, () => {
    live ??= openMessage();
    live.en.textContent = text;
  });
  liveTimer ||= setTimeout(() => {
    liveTimer = 0;
    if (live) translateMessage(live, false);
  }, LIVE_EVERY);
}

function addHeard(text) {
  clearTimeout(liveTimer);
  liveTimer = 0;
  const m = live;
  live = null;
  follow(chat, () => {
    const msg = m ?? openMessage();
    msg.en.textContent = text;
    msg.root.classList.remove('live');
    msg.th.textContent ||= '…';
    translateMessage(msg, true);
  });
  heard.push(text);
  heard.splice(0, heard.length - 12);
  considerAnswer(text);
}

$('clear').addEventListener('click', () => {
  translator.clear();
  clearTimeout(autoTimer);
  heard.length = 0;
  live = null;
  chat.replaceChildren();
});

// ---- Microphone: one mic, one language at a time ----

let lang = 'en';
let micOn = false;
let sendWhenEnded = false; // translate spoken Thai once its last words arrive
let spoken = false;

const listener = new Listener({
  state(name) {
    micOn = name !== 'off';
    const who = lang === 'en' ? 'อังกฤษ (อีกฝ่าย)' : 'ไทย (ผม)';
    $('mic-state').textContent =
      name === 'on' ? `กำลังฟัง: ${who}` : name === 'connecting' ? `กำลังต่อไมค์: ${who}`
        : name === 'paused' ? 'พักไมค์ระหว่างอ่านออกเสียง' : 'ไมค์ปิดอยู่';
    document.body.dataset.mic = name;
    document.body.dataset.lang = lang;
    $('power').querySelector('span').textContent = micOn ? 'หยุดฟัง' : 'เริ่มฟัง';
    $('power').querySelector('use').setAttribute('href', micOn ? 'icons.svg#i-stop' : 'icons.svg#i-mic');
    $('switch').setAttribute('aria-label', lang === 'en' ? 'สลับไปพูดไทย' : 'สลับไปฟังอังกฤษ');
  },
  interim(from, text) {
    if (from === 'en') showInterim(text);
    else $('thai-live').textContent = text;
  },
  final(from, text) {
    if (from === 'en') {
      addHeard(text);
    } else {
      thai.value += (thai.value && !/\s$/.test(thai.value) ? ' ' : '') + text;
      spoken = true;
    }
  },
  ended(from) {
    if (from !== 'th' || !sendWhenEnded) return;
    sendWhenEnded = false;
    if (spoken) submitThai();
  },
  error(message) { notice($('mic-msg'), message); },
});

const speak = createSpeaker(listener);

function sendSpokenThai() {
  if (listener.rec) sendWhenEnded = true;
  else if (spoken) submitThai(); // between sessions: every word is already here
}

function listen(next) {
  if (micOn && lang === 'th' && next === 'en') sendSpokenThai();
  if (next === 'th') sendWhenEnded = false;
  lang = next;
  translator.prepare();
  listener.start(lang);
}

$('power').addEventListener('click', () => {
  if (!micOn) return listen(lang);
  if (lang === 'th') sendSpokenThai();
  listener.stop();
});
$('switch').addEventListener('click', () => listen(lang === 'en' ? 'th' : 'en'));

if (!supported) {
  $('power').disabled = $('switch').disabled = true;
  notice($('mic-msg'), 'เบราว์เซอร์นี้ถอดเสียงไม่ได้ เปิดหน้านี้ใน Google Chrome');
}

// ---- Right: help me speak ----

const QUICK = [
  ['ขอพูดอีกครั้ง', 'Sorry, could you say that again?', 'ซอรี่ คุด ยู เซ แดท อะเกน'],
  ['ขอคิดแป๊บ', 'Let me think for a second.', 'เล็ท มี ธิงก์ ฟอร์ อะ เซคเคิ่นด์'],
  ['พูดช้าลงหน่อย', 'Could you speak a little slower, please?', 'คุด ยู สปีก อะ ลิตเติ้ล สโลเวอร์ พลีส'],
];

for (const [label, en, read] of QUICK) {
  $('quick').append(button(label, () => {
    const card = addCard(label);
    card.show(`${en}\n${read}`);
    card.finish();
  }));
}

function addCard(source) {
  const root = el('div', 'card');
  const en = el('p', 'en');
  const read = el('p', 'read');
  const mean = el('p', 'mean');
  const err = el('p', 'err');
  const act = el('div', 'act');
  en.lang = 'en';
  root.append(el('p', 'src', source), en, read, mean, err, act);
  cards.querySelector('.empty')?.remove();
  cards.append(root);
  toNewest(cards);
  return {
    show(text) {
      // English, then how to read it, then (for suggested answers) what it means.
      const parts = splitReply(text);
      follow(cards, () => {
        en.textContent = parts.en || '…';
        read.textContent = parts.thai[0] ?? '';
        mean.textContent = parts.thai.slice(1).join(' ');
      });
    },
    finish() {
      if (en.textContent === '…') throw new Error('อ่านคำตอบไม่ได้ ลองใหม่อีกครั้ง');
      follow(cards, () => act.replaceChildren(button('ฟังเสียงอ่าน', () => speak(en.textContent), 'sound')));
    },
    fail(message, retry) {
      follow(cards, () => {
        err.textContent = message;
        act.replaceChildren(button('ลองใหม่', retry, 'retry'));
      });
    },
    info(message) {
      follow(cards, () => {
        en.textContent = '';
        mean.textContent = message;
      });
    },
    remove() { root.remove(); },
    reset() {
      en.textContent = '…';
      read.textContent = mean.textContent = err.textContent = '';
      act.replaceChildren();
    },
  };
}

async function toEnglish(text, card = addCard(text)) {
  card.reset();
  try {
    await streamReply('/api/translate', { text }, (t) => card.show(t));
    card.finish();
  } catch (err) {
    card.fail(err.message, () => toEnglish(text, card));
  }
}

// ---- Suggested answers, from the user's own notes ----

const QUESTION = /\?|\b(what|why|how|when|where|who|which|(can|could|do|did|does|have|are|were|would|will|should) (you|we|your)|is (it|there|that|this)|tell (me|us)|walk (me|us)|describe|explain)\b/i;
let current = null; // the suggestion being written: { abort, card }

async function suggest() {
  clearTimeout(autoTimer);
  const lines = live ? [...heard, live.en.textContent] : [...heard];
  while (lines.length > 1 && lines.join('').length > 6000) lines.shift();
  if (current) { // a newer question replaces an unfinished suggestion
    current.abort.abort();
    current.card.remove();
  }
  const last = lines.at(-1);
  const card = addCard(last ? `เขาถาม: ${last}` : 'แนะคำตอบ');
  const mine = current = { abort: new AbortController(), card };
  card.reset();
  let missing = false;
  try {
    await streamReply('/api/answer', { heard: lines }, (t) => {
      const info = missingInfo(t);
      missing = info !== undefined;
      if (missing) card.info(`ไม่มีในคลังความรู้: ${info} พิมพ์ไทยเองด้านล่างได้เลย`);
      else card.show(t);
    }, mine.abort.signal);
    if (!missing) card.finish();
  } catch (err) {
    if (!mine.abort.signal.aborted) card.fail(err.message, () => { card.remove(); suggest(); });
  } finally {
    if (current === mine) current = null;
  }
}

// The microphone also hears the user reading a suggestion aloud.
function isMyOwnVoice(text) {
  const words = (s) => s.toLowerCase().match(/[a-z0-9']+/g) ?? [];
  const mine = new Set(words(cards.querySelector('.card:last-child .en')?.textContent ?? ''));
  const said = words(text);
  return said.length > 2 && said.filter((w) => mine.has(w)).length / said.length > 0.7;
}

function considerAnswer(text) {
  clearTimeout(autoTimer);
  if ($('auto').checked && QUESTION.test(text) && !isMyOwnVoice(text)) autoTimer = setTimeout(suggest, 1000);
}

$('answer').addEventListener('click', suggest);
$('auto').checked = localStorage.getItem('auto') === '1';
$('auto').addEventListener('change', () => {
  localStorage.setItem('auto', $('auto').checked ? '1' : '0');
  clearTimeout(autoTimer);
});

async function showKnowledge() {
  try {
    const { files, skipped } = await (await fetch('/api/knowledge')).json();
    $('know').textContent = (files ? `คลังความรู้ ${files} ไฟล์` : 'คลังความรู้ยังว่าง')
      + (skipped.length ? ` · ใช้ไม่ได้ ${skipped.length}` : '');
    $('know').title = skipped.length
      ? skipped.map((f) => `${f.name}: ${f.reason}`).join('\n')
      : 'วางไฟล์ใน private/knowledge';
    $('know').classList.toggle('warn', !files || skipped.length > 0);
  } catch {
    $('know').textContent = '';
  }
}
showKnowledge();
window.addEventListener('focus', showKnowledge); // after dropping files in Finder

function submitThai() {
  const text = thai.value.trim();
  if (!text) return;
  thai.value = '';
  spoken = false;
  toEnglish(text);
}

$('form').addEventListener('submit', (e) => {
  e.preventDefault();
  submitThai();
});
thai.addEventListener('keydown', (e) => {
  if (e.key !== 'Enter' || e.shiftKey || e.isComposing) return;
  e.preventDefault();
  submitThai();
});

fetch('/api/status').then((r) => r.json()).then(({ backend }) => {
  if (backend === 'none') {
    notice($('ai-msg'), 'ยังแปลไทยเป็นอังกฤษไม่ได้ เพราะไม่พบ Claude Code ในเครื่องหรือ ANTHROPIC_API_KEY ใน .env เพิ่มอย่างใดอย่างหนึ่งแล้วรันโปรแกรมใหม่ ฝั่งซ้ายและปุ่มลัดใช้ได้ตามปกติ');
  }
}).catch(() => notice($('ai-msg'), 'ต่อแอปในเครื่องไม่ได้ เช็กว่าโปรแกรมยังรันอยู่'));
