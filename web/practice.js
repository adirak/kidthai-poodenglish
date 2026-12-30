import { $, button, createSpeaker, el, missingInfo, notice, splitReply, streamReply } from './common.js';
import { Listener, supported } from './speech.js';

const log = $('log');
const reply = $('reply');
const intro = $('intro');

// The interview lives only in this page: closing it forgets everything.
let turns = []; // finished questions: { question, answer }
let question = ''; // the one waiting for an answer
let round = new AbortController(); // cancelled by "เริ่มรอบใหม่"

// ---- Microphone ----

let lang = 'en';
let micOn = false;
let sendWhenEnded = false; // send once the last spoken words arrive

const listener = new Listener({
  state(name) {
    micOn = name !== 'off';
    document.body.dataset.mic = name;
    document.body.dataset.lang = lang;
    $('mic').querySelector('span').textContent =
      name === 'on' ? 'กำลังฟัง กดเพื่อหยุด' : name === 'connecting' ? 'กำลังต่อไมค์' : name === 'paused' ? 'พักไมค์อยู่' : 'พูดตอบ';
    $('mic').querySelector('use').setAttribute('href', micOn ? 'icons.svg#i-stop' : 'icons.svg#i-mic');
    $('switch').setAttribute('aria-label', lang === 'en' ? 'สลับไปพูดไทย' : 'สลับไปพูดอังกฤษ');
  },
  interim(_, text) { $('live').textContent = text; },
  final(_, text) {
    reply.value += (reply.value && !/\s$/.test(reply.value) ? ' ' : '') + text;
    reply.scrollTop = reply.scrollHeight;
  },
  ended() {
    if (!sendWhenEnded) return;
    sendWhenEnded = false;
    sendAnswer();
  },
  error(message) { notice($('msg'), message); },
});
const speak = createSpeaker(listener);

$('mic').addEventListener('click', () => {
  if (micOn) return listener.stop();
  speechSynthesis.cancel();
  listener.resume();
  listener.start(lang);
});
$('switch').addEventListener('click', () => {
  lang = lang === 'en' ? 'th' : 'en';
  if (micOn) listener.start(lang);
  else listener.on.state('off');
});
if (!supported) {
  $('mic').disabled = true;
  notice($('msg'), 'เบราว์เซอร์นี้ถอดเสียงไม่ได้ พิมพ์ตอบได้ หรือเปิดหน้านี้ใน Google Chrome');
}

// ---- Interview ----

function block(kind, title) {
  const root = el('article', `turn ${kind}`);
  const body = el('div', 'body');
  const act = el('div', 'act');
  root.append(el('h2', '', title), body, act);
  log.append(root);
  root.scrollIntoView({ block: 'nearest' });
  return { root, body, act };
}

function showForm(on) {
  $('form').hidden = !on;
  if (on) {
    log.scrollTop = log.scrollHeight;
    reply.focus();
  }
}

function fail(b, err, retry) {
  if (round.signal.aborted) return;
  b.body.append(el('p', 'err', err.message));
  b.act.replaceChildren(button('ลองใหม่', () => { b.root.remove(); retry(); }, 'retry'));
  log.scrollTop = log.scrollHeight;
}

async function ask() {
  const { signal } = round;
  showForm(false);
  $('restart').hidden = false;
  const b = block('ask', 'เขาถาม');
  const en = el('p', 'en', '…');
  const th = el('p', 'th');
  en.lang = 'en';
  b.body.append(en, th);
  const hidden = $('hide').checked;
  if (hidden) en.hidden = th.hidden = true;
  if (hidden) b.act.append(el('p', 'th', 'กำลังคิดคำถาม…'));
  let text = '';
  try {
    await streamReply('/api/interview/question', { turns }, (t) => {
      text = t.trim();
      const parts = splitReply(text);
      if (!parts.ready) return;
      en.textContent = parts.en;
      th.textContent = parts.thai.join(' ');
      if (!hidden) log.scrollTop = log.scrollHeight;
    }, signal);
    if (!splitReply(text).ready) throw new Error('ไม่ได้คำถามกลับมา ลองใหม่อีกครั้ง');
  } catch (err) {
    if (!signal.aborted) fail(b, err, ask);
    return;
  }
  question = en.textContent;
  b.act.replaceChildren(button('ฟังอีกครั้ง', () => speak(en.textContent), 'sound'));
  if (hidden) {
    const show = button('ดูคำถาม', () => {
      en.hidden = th.hidden = false;
      show.remove();
    });
    b.act.append(show);
  }
  b.act.append(hintButton(b, question));
  speak(question);
  showForm(true);
}

// ---- Help before answering, from the user's own notes ----

function hintButton(b, asked) {
  const { signal } = round;
  // The last answers explain follow-ups such as "How did you do that?"
  const heard = [...turns.slice(-2).flatMap((t) => [`[them] ${t.question}`, t.answer && `[me] ${t.answer.slice(0, 1500)}`]), `[them] ${asked}`];
  const ask = button('ช่วยคิดคำตอบ', async () => {
    ask.disabled = true;
    b.root.querySelector('.hint')?.remove();
    const hint = el('div', 'hint');
    const en = el('p', 'en', '…');
    const read = el('p', 'read');
    const mean = el('p', 'th');
    en.lang = 'en';
    hint.append(el('h2', '', 'ลองตอบแบบนี้'), en, read, mean);
    b.root.append(hint);
    // Once the answer is sent, the page follows the feedback instead.
    const follow = () => { if (!$('form').hidden) hint.scrollIntoView({ block: 'nearest' }); };
    follow();
    let text = '';
    try {
      await streamReply('/api/answer', { heard }, (t) => {
        text = t.trim();
        const missing = missingInfo(text);
        if (missing !== undefined) {
          en.textContent = '';
          mean.textContent = `ไม่มีในคลังความรู้: ${missing} ลองตอบเป็นไทยก่อนได้`;
        } else {
          const parts = splitReply(text);
          en.textContent = parts.en || '…';
          read.textContent = parts.thai[0] ?? '';
          mean.textContent = parts.thai.slice(1).join(' ');
        }
        follow();
      }, signal);
      if (en.textContent === '…') throw new Error('ไม่ได้คำแนะนำกลับมา ลองใหม่อีกครั้ง');
      if (en.textContent) {
        const act = el('div', 'act');
        act.append(button('ฟังเสียงอ่าน', () => speak(en.textContent), 'sound'));
        hint.append(act);
      }
      ask.remove();
    } catch (err) {
      if (signal.aborted) return;
      if (en.textContent === '…') en.textContent = '';
      hint.append(el('p', 'err', err.message));
      ask.disabled = false;
    }
    follow();
  }, 'idea');
  return ask;
}

const LABELS = { BETTER: 'better', READ: 'read', FIX: 'fix' };

function parseFeedback(text) {
  const out = {};
  let key = null;
  for (const line of text.split('\n')) {
    const m = line.match(/^\s*(BETTER|READ|FIX):\s*(.*)$/);
    if (m) out[key = LABELS[m[1]]] = m[2];
    else if (key && line.trim()) out[key] += ` ${line.trim()}`;
  }
  return out;
}

async function review(answer) {
  const { signal } = round;
  const b = block('review', 'พูดแบบนี้ง่ายกว่า');
  const better = el('p', 'en', '…');
  const read = el('p', 'read');
  const tips = el('dl', '');
  better.lang = 'en';
  b.body.append(better, read, tips);
  const tip = (title) => {
    const dt = el('dt', '', title);
    const dd = el('dd', '');
    dt.hidden = dd.hidden = true;
    tips.append(dt, dd);
    return (text) => {
      dt.hidden = dd.hidden = !text || text.trim() === '-';
      dd.textContent = text ?? '';
    };
  };
  const fix = tip('ปรับ 1 จุด');
  const story = tip('เรื่องจริงที่ควรหยิบมาเล่า');
  // Asked separately, so that facts from the notes cannot leak into the
  // corrected answer. It is a bonus: a failure here only leaves it out.
  streamReply('/api/interview/story', { question, answer }, (t) => {
    story(t);
    log.scrollTop = log.scrollHeight;
  }, signal).catch(() => story(''));
  let parsed = {};
  try {
    await streamReply('/api/interview/feedback', { question, answer }, (t) => {
      parsed = parseFeedback(t);
      if (parsed.better) better.textContent = parsed.better;
      read.textContent = parsed.read ?? '';
      fix(parsed.fix);
      log.scrollTop = log.scrollHeight;
    }, signal);
    if (!parsed.better) throw new Error('อ่านคำแนะนำไม่ได้ ลองใหม่อีกครั้ง');
  } catch (err) {
    if (!signal.aborted) fail(b, err, () => review(answer));
    return;
  }
  const next = button('ข้อถัดไป', () => {
    b.act.replaceChildren(listen);
    turns.push({ question, answer });
    ask();
  });
  const again = button('ตอบข้อนี้อีกครั้ง', () => {
    b.act.replaceChildren(listen);
    showForm(true);
  });
  const listen = button('ฟังเสียงอ่าน', () => speak(parsed.better), 'sound');
  next.classList.add('main');
  b.act.append(next, again, listen);
  log.scrollTop = log.scrollHeight;
}

function sendAnswer() {
  const answer = reply.value.trim();
  if (!answer) return;
  reply.value = '';
  showForm(false);
  block('mine', 'เราตอบ').body.append(el('p', 'en', answer));
  log.scrollTop = log.scrollHeight;
  review(answer);
}

$('form').addEventListener('submit', (e) => {
  e.preventDefault();
  if (micOn) {
    sendWhenEnded = Boolean(listener.rec);
    listener.stop();
    if (sendWhenEnded) return;
  }
  sendAnswer();
});
reply.addEventListener('keydown', (e) => {
  if (e.key !== 'Enter' || e.shiftKey || e.isComposing) return;
  e.preventDefault();
  $('form').requestSubmit();
});
$('skip').addEventListener('click', () => {
  if (micOn) listener.stop();
  reply.value = '';
  turns.push({ question, answer: '' });
  ask();
});
$('begin').addEventListener('click', () => {
  intro.remove();
  ask();
});
$('restart').addEventListener('click', () => {
  round.abort();
  round = new AbortController();
  speechSynthesis.cancel();
  if (micOn) listener.stop();
  turns = [];
  reply.value = '';
  log.replaceChildren();
  ask();
});
$('hide').checked = localStorage.getItem('hideQuestion') === '1';
$('hide').addEventListener('change', () => localStorage.setItem('hideQuestion', $('hide').checked ? '1' : '0'));
