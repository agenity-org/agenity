// For the tests of the screens in a browser: a plain address answers, without a hub in between.
import type { Heard, Line, State } from './line';

let events: EventSource | null = null;
let heard: Heard | null = null;
let told: State = 'calling';
let asleep = false; // as on a phone nothing goes out then
const say = (now: 'up' | 'away') => { if (now !== told) { told = now; heard?.state(now, now === 'up' ? '' : 'Your Agenity does not answer. Is it running, and does its computer have the internet?'); } };

function listen() {
  asleep = false;
  events?.close();
  told = 'calling';
  heard?.state('calling', '');
  events = new EventSource('/api/v1/events/stream');
  events.onopen = () => say('up');
  events.onerror = () => say('away');
  events.onmessage = (e) => heard?.news('message', e.data);
  for (const kind of ['chats', 'connect', 'course']) events.addEventListener(kind, (e) => heard?.news(kind, (e as MessageEvent).data));
}

export const line: Line = {
  isCode: (link) => /#[\w-]{40,}$/.test(link.trim()),
  async connect(link, name) {
    const r = await fetch('/api/v1/phone', { method: 'PUT', headers: { 'content-type': 'application/json', 'x-code': link.split('#')[1] ?? '' }, body: JSON.stringify({ name }) });
    if (!r.ok) throw new Error((await r.json()).error);
    return JSON.stringify({ connected: name });
  },
  giveUp() { /* the answer comes all the same, and the app has to bear that */ },
  open(_connection, h) { heard = h; listen(); },
  async ask(method, path, body) {
    const r = asleep ? null : await fetch(path, { method, ...(body ? { body, headers: { 'content-type': 'application/json' } } : {}) }).catch(() => null);
    if (!r) throw new Error('The line broke. Please try it again.');
    return { status: r.status, text: await r.text() };
  },
  async picture(path) {
    const r = await fetch(path), all = new Uint8Array(await r.arrayBuffer());
    return { status: r.status, body: btoa(all.reduce((s, x) => s + String.fromCharCode(x), '')) };
  },
  async sound(path, kind, body, most, before) {
    const r = await fetch(path, { method: 'POST', body: body as BodyInit, headers: { 'content-type': kind, ...(before ? { 'x-said-before': before } : {}) }, signal: AbortSignal.timeout(most) });
    return { status: r.status, body: new Uint8Array(await r.arrayBuffer()) };
  },
  sleep() { asleep = true; events?.close(); },
  wake: listen,
  close() { events?.close(); heard = null; },
};
