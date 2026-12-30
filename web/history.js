import { $, button, el, notice, streamReply } from './common.js';

const log = $('log');
const WHO = { me: 'เราตอบ', them: 'เขาถาม' };
let shown = 0; // the newest view; slower replies for older ones are dropped

async function api(path = '', method = 'GET') {
  const res = await fetch(`/api/transcripts${path}`, { method }).catch(() => {
    throw new Error('ต่อแอปในเครื่องไม่ได้ เช็กว่าโปรแกรมยังรันอยู่');
  });
  if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error ?? 'เกิดข้อผิดพลาด ลองใหม่อีกครั้ง');
  return res.status === 204 ? null : res.json();
}

function when(id) {
  const [, y, mo, d, h, mi] = id.match(/^(\d+)-(\d+)-(\d+)_(\d\d)(\d\d)/);
  const day = new Date(y, mo - 1, d).toLocaleDateString('th-TH', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' });
  return `${day} ${h}:${mi}`;
}

async function remove(id) {
  if (!confirm(`ลบบทสนทนา ${when(id)} ถาวรไหม? กู้คืนไม่ได้`)) return;
  try {
    await api(`/${id}`, 'DELETE');
    if (location.hash) location.hash = '';
    else show();
  } catch (err) {
    notice($('msg'), err.message);
  }
}

async function showList(view) {
  const list = await api();
  if (view !== shown) return;
  if (!list.length) log.append(el('p', 'empty', 'ยังไม่มีบทสนทนา เปิด “บันทึก” ในหน้าประชุมแล้วเริ่มฟัง'));
  for (const t of list) {
    const row = el('div', 'item');
    const open = button('', () => { location.hash = t.id; });
    const text = el('span', '', when(t.id));
    text.append(el('small', '', `${t.lines} ข้อความ${t.summarized ? ' · สรุปแล้ว' : ''} · ${t.first.slice(0, 80)}`));
    open.append(text);
    row.append(open, button('ลบ', () => remove(t.id)));
    log.append(row);
  }
}

// Only headings and list items are used, and the text is never read as HTML.
function drawSummary(box, text) {
  box.hidden = !text.trim();
  box.replaceChildren(...text.split('\n').filter((l) => l.trim()).map((l) => {
    if (/^#+\s/.test(l)) return el('h3', '', l.replace(/^#+\s*/, ''));
    if (/^\s*[-*]\s/.test(l)) return el('p', 'li', `• ${l.replace(/^\s*[-*]\s*/, '')}`);
    return el('p', '', l);
  }));
}

async function showOne(view, id) {
  const t = await api(`/${id}`);
  if (view !== shown) return;
  const act = el('div', 'act');
  const box = el('div', 'sum');
  const plain = () => t.lines.map((l) => `${l.at} ${WHO[l.who] ?? 'ใครพูด?'}: ${l.en}${l.th ? `\n    ${l.th}` : ''}`).join('\n');
  const sum = button('', async () => {
    sum.disabled = true;
    sum.textContent = 'กำลังสรุป…';
    notice($('msg'), '');
    try {
      let text = '';
      await streamReply(`/api/transcripts/${id}/summary`, {}, (s) => drawSummary(box, text = s));
      t.summary = text;
    } catch (err) {
      drawSummary(box, t.summary ?? '');
      if (view === shown) notice($('msg'), err.message);
    }
    sum.disabled = false;
    sum.textContent = t.summary ? 'สรุปใหม่' : 'สรุปเป็นไทย';
  });
  sum.className = 'main';
  sum.textContent = t.summary ? 'สรุปใหม่' : 'สรุปเป็นไทย';
  const copy = button('คัดลอก', async () => {
    await navigator.clipboard.writeText([when(id), t.summary, plain()].filter(Boolean).join('\n\n'));
    copy.textContent = 'คัดลอกแล้ว';
  });
  act.append(button('← ทั้งหมด', () => { location.hash = ''; }), sum, copy, button('ลบ', () => remove(id)));
  drawSummary(box, t.summary ?? '');
  log.append(el('h2', '', when(id)), act, box);
  for (const l of t.lines) {
    const m = el('div', 'msg');
    m.dataset.who = l.who;
    const en = el('p', 'en', l.en);
    en.lang = 'en';
    m.append(el('span', 'who', `${WHO[l.who] ?? 'ใครพูด?'} ${l.at}`), en, el('p', 'th', l.th));
    log.append(m);
  }
}

async function show() {
  const view = ++shown;
  const id = location.hash.slice(1);
  log.replaceChildren();
  log.scrollTop = 0;
  notice($('msg'), '');
  try {
    await (id ? showOne(view, id) : showList(view));
  } catch (err) {
    if (view === shown) notice($('msg'), err.message);
  }
}

window.addEventListener('hashchange', show);
show();
