// What a person writes stays in this browser until it has arrived or they throw it away (docs/adr/0034). What they began stands under the place where it
// was written. What they sent lies in an outbox until the daemon has it: it goes out in the order in which it was written, by itself when the line is
// back, and under an ID that the page makes, by which the daemon knows a message that it has already. Both are of one person. Nobody else who uses this
// browser after them sees them or sends them: they are deleted when this person signs out, and when another one comes in.
import { SvelteMap } from 'svelte/reactivity';
import { asMessage, chatAddress, loadChats } from './chats.svelte.js';
import { inFront } from './here.svelte.js';

const OF = 'agenity-written/'; // + the person + '/' + "draft/" and the place, or "out/" and the ID
const LONGEST = 30_000;

let who = $state(null); // whose this is, "" for the first person, as on the messages. While nobody has said it, null, it stays in the memory of the page
let by = ''; // the same as the daemon calls them
let last = null;
let sure = false; // nobody else can have signed in here since the daemon said so
const began = new SvelteMap(), out = new SvelteMap(), arrived = new SvelteMap(); // what they began, what they sent, and what of it the daemon has
const of = (key) => (key.startsWith('out/') ? out : began);
const busy = new Set(), tries = new Map(); // to whom something goes out now, and by ID how often it found nobody and when it may go again

const under = (person) => `${OF}${encodeURIComponent(person)}/`;
const reads = (text) => { try { return JSON.parse(text); } catch { return null; } };
const stored = () => { try { return Object.keys(localStorage).filter((k) => k.startsWith(OF)); } catch { return []; } };
function lays(person, key, value) {
  if (person === null || value?.given?.files) return; // files are too much for it: they stay while the page is open
  try { if (value) localStorage.setItem(under(person) + key, JSON.stringify(value)); else localStorage.removeItem(under(person) + key); } catch {} // full, or not allowed: it stays while the page is open
}
function put(key, value) {
  if (value) of(key).set(key, value); else of(key).delete(key);
  lays(who, key, value);
}

/** The daemon has said who asks here: `me` of GET /api/v1/people, null where it tells nobody apart. */
export function writesHere(me) {
  const person = me && !me.first ? me.id : '';
  by = me?.id ?? '';
  sure = true;
  if (me) for (const k of stored()) if (!k.startsWith(under(person))) try { localStorage.removeItem(k); } catch {} // of the one before
  if (person !== who) {
    const early = who === null ? [...began, ...out] : []; // the first words can be quicker than this answer
    clears();
    who = last = person;
    for (const k of stored()) if (k.startsWith(under(person))) { const it = reads(localStorage.getItem(k)), key = k.slice(under(person).length); if (it) of(key).set(key, it); }
    for (const [k, it] of early) put(k, k.startsWith('draft/') && began.has(k) && began.get(k) !== it ? `${began.get(k)}\n${it}` : it);
  }
  goOut();
}
/** Somebody else can sign in here now. What stands on the page is still of the one before it, and nothing goes out until it is known who that is. */
export const doubted = () => { sure = false; };
/** Nobody is signed in any more. What they wrote waits for them, unless they sign out or another one comes in. */
export function forgetWritten() { who = null; by = ''; sure = false; clears(); }
const clears = () => { for (const map of [began, out, arrived]) map.clear(); };
/** They sign out: this can be a computer of many. */
export function throwAllAway() {
  for (const k of stored()) if (last === null || k.startsWith(under(last))) try { localStorage.removeItem(k); } catch {}
  last = null;
  forgetWritten();
}
if (typeof window !== 'undefined') addEventListener('storage', (e) => { // another tab of the same person
  if (who === null || !e.key?.startsWith(under(who))) return;
  const key = e.key.slice(under(who).length), is = reads(e.newValue);
  if (key.startsWith('draft/') && (began.get(key) ?? '') !== (reads(e.oldValue) ?? '')) return; // what stands in this one is newer
  if (is) of(key).set(key, is); else of(key).delete(key);
});

/** What somebody began to write at a place: `value` is there to bind, and "" throws it away. `place` can be a function. */
export function draft(place) {
  const key = () => `draft/${typeof place === 'function' ? place() : place}`;
  return { get value() { return began.get(key()) ?? ''; }, set value(text) { if (text !== (began.get(key()) ?? '')) put(key(), text); } };
}
/** The ID under which these words go out from a place that sends them itself. It is the same one as long as they are the same words and nobody has them, also after a reload. */
export function idAt(place, words) {
  const key = `id/${place}`, was = began.get(key);
  if (was?.words === words) return was.id;
  put(key, { id: newId(), words });
  return began.get(key).id;
}
/** The words that went out from there and nobody has answered. */
export const goingFrom = (place) => began.get(`id/${place}`)?.words ?? '';
/** The daemon has said something to them, so the next ones are another message. */
export const answeredAt = (place) => put(`id/${place}`, null);

/** Whose words these are, for the daemon: it does not take them in the name of somebody else. */
export const writer = () => by || undefined;
// crypto.randomUUID is not there on a page without https, as in a network at home.
export function newId() {
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = (b[6] & 15) | 64;
  b[8] = (b[8] & 63) | 128;
  return [...b].map((x, i) => ([4, 6, 8, 10].includes(i) ? '-' : '') + x.toString(16).padStart(2, '0')).join('');
}

// What has not arrived: { to, body, answers, place, at, noLine, why } by its ID. `to` is an agent. Or it is for something in the Inbox: `question` is what it answers, with what was `given` to its
// form, and `under` is where the person asks back. `noLine`: it found nobody, and waits for the line. `why` is what the daemon said when it did not take it: then it waits for the person.
const outbox = () => [...out].map(([k, m]) => ({ ...m, id: k.slice(4) })).sort((a, b) => (a.at < b.at ? -1 : 1));
const lane = (m) => (m.question || m.under ? `question ${m.question || m.under}` : `to ${m.to}`);
let newest = 0;

/** Writes to an agent, answers something in the Inbox, or asks back there. It goes out as soon as it can. `id`: it has been on its way already under this one. */
export function sends(m, id = newId()) {
  newest = Math.max(Date.now(), newest + 1);
  put(`out/${id}`, { ...m, place: m.to && inFront(), at: new Date(newest).toISOString() });
  goOut(lane(m));
}
/** The person sends once more what the daemon did not take. */
export function sendsAgain(id) {
  const { why, noLine, ...m } = out.get(`out/${id}`) ?? {};
  if (!m.at) return;
  put(`out/${id}`, m);
  goOut(lane(m));
}
export const throwAway = (id) => put(`out/${id}`, null);
/** What the person wrote to an agent and the chat does not show yet, the oldest first. What `waits` has not arrived. */
export function unsent(to) {
  let noLine = false; // what stands behind one that waits for the line waits for it too
  const waits = outbox().filter((m) => m.to === to).map((m) => ({ ...m, waits: !m.why, noLine: !m.why && (noLine ||= !!m.noLine) }));
  return [...waits, ...[...arrived.values()].filter((m) => m.to === to && !m.shown)];
}
/** What was not taken, for whoever is not where they wrote it. */
export const notTaken = () => outbox().filter((m) => m.why);
/** How much a sign-out would take away. */
export const notArrived = () => outbox().length;
/** What they have asked back under something in the Inbox, and what is not there yet or was not taken. */
export const sayingUnder = (id) => [...outbox().filter((m) => m.under === id), ...[...arrived.values()].filter((m) => m.under === id || (m.said && m.question === id))];
/** The answer to a question that this page has sent, or is about to, as above. `arrived`: the daemon has it. null while there is none. */
export function answering(question) {
  const those = [...outbox(), ...arrived.values()].filter((m) => !m.said && (m.question === question || m.answers?.includes(question)));
  return those.find((m) => !m.why) ?? those[0] ?? null;
}
/** The chat with this agent shows these messages now. */
export function hasThem(ids) {
  for (const id of ids) {
    const m = arrived.get(id);
    if (m && !m.shown) if (m.answers?.length) arrived.set(id, { ...m, shown: true }); else arrived.delete(id); // Home can still show the question
  }
}
/** Agents have another name now: a Map of the old ones to the new ones. */
export function renamedTo(names) {
  for (const [old, name] of names) {
    const words = began.get(`draft/to ${old}`);
    if (words && !began.has(`draft/to ${name}`)) { put(`draft/to ${old}`, null); put(`draft/to ${name}`, words); }
    for (const [k, m] of [...out]) if (m.to === old) put(k, { ...m, to: name });
  }
}

let asksWho = () => {};
/** What asks the daemon who is signed in here. */
export function asksWhoBy(call) { asksWho = call; }

/** Sends what waits: all of it, or what the person has just written to one. */
export function goOut(only = '') {
  if (!sure && (who === null || notArrived())) asksWho();
  if (!sure && who !== null) return;
  for (const one of only ? [only] : new Set(outbox().map(lane))) goesTo(one, !!only);
}
/** The line is back: nobody waits for the next try. */
export function goesOnNow() { tries.clear(); goOut(); }

async function goesTo(one, now) {
  if (busy.has(one)) return;
  busy.add(one);
  try {
    for (;;) {
      const m = outbox().find((o) => lane(o) === one && !o.why);
      if (!m || (who !== null && !sure) || (!now && (tries.get(m.id)?.next ?? 0) > Date.now()) || !await arrives(m)) return;
    }
  } finally { busy.delete(one); }
}

/** Whether this is what the daemon has already: then the answer had arrived, and only the word of it was lost. */
function had(item, { body, given = {} }) {
  if (item?.how !== 'answered') return false;
  const { choices, date, text, files } = given, says = (part) => !part || item.said.includes(part);
  return item.said === body || ((choices || date || files) && (!choices || `${item.chose}` === `${choices}`) && says(date) && says(text) && (files || []).every((f) => says(f.name)));
}
/** Whether the next one can go: this one has arrived, or the daemon does not take it. */
async function arrives({ id, ...m }) {
  const person = who, key = `out/${id}`;
  const [to, body] = m.question ? [`/api/v1/inbox/${encodeURIComponent(m.question)}/answer`, asMessage(undefined, undefined, { ...(m.given ?? { text: m.body }), id, by: writer(), place: undefined })]
    : m.under ? [`/api/v1/inbox/${encodeURIComponent(m.under)}/say`, asMessage(undefined, undefined, { text: m.body, id, by: writer(), place: undefined })]
    : [chatAddress(m.to, 'messages'), asMessage(m.body, m.answers, { id, by: writer(), place: m.place })];
  const r = await fetch(to, { method: 'POST', headers: { 'content-type': 'application/json' }, body }).catch(() => null);
  const says = await r?.json().catch(() => null);
  const here = person === who && out.has(key);
  if ((r?.ok && (says?.id || says?.item || says?.line)) || (m.question && had(says?.item, m))) { // a gate in front can say 200 too, with its own page
    if (here) { out.delete(key); arrived.set(id, { ...m, given: undefined, id, arrived: true, arrivedAt: Date.now(), noLine: false, missed: says.missed, said: !!says.line }); } // said: they asked back, and it is open still
    lays(person, key, null);
    tries.delete(id);
    loadChats();
    return true;
  }
  if (says?.other) { doubted(); asksWho(); }
  else if (says?.error && r.status !== 401 && !says.closed) {
    if (here) put(key, { ...out.get(key), why: says.error });
    loadChats();
    return true;
  }
  const n = (tries.get(id)?.n ?? 0) + 1;
  tries.set(id, { n, next: Date.now() + Math.min(LONGEST, 1000 * 2 ** n) * (0.75 + Math.random() / 2) });
  if (here && !says?.other && !out.get(key).noLine) put(key, { ...out.get(key), noLine: true });
  return false;
}
