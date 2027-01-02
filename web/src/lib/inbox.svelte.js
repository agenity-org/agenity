// The Inbox (docs/adr/0065). One list in the daemon says what waits for this person, what they have asked and what is over; the page shows it and counts
// nothing by itself. What they answer goes out like a message, and waits for the line like one (written.svelte.js).
import { loadChats, onNews } from './chats.svelte.js';
import { known } from './kept.svelte.js';
import { ask } from './setup.js';
import { newId, sends } from './written.svelte.js';
import { itemAt } from './inbox.js';
export { itemAt, listAt, tomorrowMorning, whenIs } from './inbox.js';

const REST = 1200; // an agent at work is news many times a second

/** Reads an address of the Inbox, and again whenever something may be new. tells(got, no, since): what it says, or null with the error, and when it was asked:
 *  without a line that is long ago, as `ask` then says once more what is known.
 *  What was known of it is told at once. Returns { again, end }. */
export function watchInbox(path, tells) {
  let ended = false, asks = false, more = false, last = 0, timer;
  async function load() {
    clearTimeout(timer);
    if (asks) { more = true; return; }
    asks = true; more = false;
    const since = last = Date.now();
    let got = null, no = null;
    try { got = await ask(path); } catch (e) { no = e; }
    asks = false;
    if (ended) return;
    tells(got, no, Math.min(since, known(path)?.asked ?? since));
    if (more) soon();
  }
  function soon() { clearTimeout(timer); timer = setTimeout(load, Math.max(0, last + REST - Date.now())); }
  const quiet = onNews(soon), was = known(path);
  if (was) tells(was.value, null, 0);
  load();
  return { again: load, end() { ended = true; clearTimeout(timer); quiet(); } };
}

/** Something that they do with an item and that is no answer: read, later. The number falls on the whole page. */
export async function does(id, what, body = {}) {
  try { return await ask(`${itemAt(id)}/${what}`, 'POST', body); } finally { loadChats(); }
}
/** Their answer. `says` is it in words, and `given` what the form of the item has got; what they typed stands in the box again when it is not taken. */
export const answers = (id, says, given, typed = '') => sends({ question: id, body: says, given, typed });
/** They ask back: whoever wrote it hears it, and the item stays open. */
export const asksBack = (id, text) => sends({ under: id, body: text });

const HERE = 20_000, GONE = 3 * 60_000; // how often it is said, and after how long without a touch nobody sits there any more
let touched = Date.now();
if (typeof window !== 'undefined') for (const what of ['pointermove', 'pointerdown', 'keydown', 'wheel', 'touchstart']) addEventListener(what, () => { touched = Date.now(); }, { passive: true, capture: true });

/** The person has this conversation in front of them. The daemon hears it as long as that is so: what is said to them then stands in the conversation, and what comes
 *  when they have gone, in the Inbox. hears(): they speak with it, wherever they look. Returns what ends it. */
export function hereWith(name, hears = () => false) {
  const page = newId();
  let said = '';
  const says = (whom) => {
    if (!whom && !said) return;
    said = whom;
    fetch('/api/v1/here', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ with: whom, page }), keepalive: !whom }).catch(() => {});
  };
  const now = () => says(hears() || (document.visibilityState === 'visible' && Date.now() - touched < GONE) ? name : '');
  const left = () => says('');
  // Whoever comes back to the page after a while is here at once, and not at the next time that it is said.
  const back = () => { if (!said) now(); };
  now();
  const again = setInterval(now, HERE);
  document.addEventListener('visibilitychange', now);
  addEventListener('pagehide', left);
  addEventListener('pointerdown', back);
  addEventListener('keydown', back);
  return () => {
    clearInterval(again);
    document.removeEventListener('visibilitychange', now);
    removeEventListener('pagehide', left);
    removeEventListener('pointerdown', back);
    removeEventListener('keydown', back);
    left();
  };
}

/** A file as the daemon takes it. */
export const readFile = (file) => new Promise((yes, no) => {
  const r = new FileReader();
  r.onload = () => yes({ name: file.name, data: String(r.result).split(',')[1] ?? '' });
  r.onerror = () => no(r.error);
  r.readAsDataURL(file);
});
export const MOST = 30 * 1024 * 1024; // bytes, of all files together
