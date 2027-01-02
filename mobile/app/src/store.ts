// What the phone knows: how its line is, the chats and what was said in them. The screens read it
// with a hook, and everything that asks Agenity goes through here.
import { useCallback, useSyncExternalStore } from 'react';
import { AppState } from 'react-native';
import home from './words/home.js';
import { closed } from './closed';
import type { Item } from './home';
import { liked } from './liked';
import { line, type State } from './line/line';
import { memory } from './memory';
import { safe } from './safe';
import { inFront, type Where } from './where';
import { w } from './words';

export type Chat = {
  id?: string; // under which what it did is kept; an Agenity from before says none
  name: string; team: string; lead?: boolean; itself?: boolean; unread: number;
  state?: 'starts' | 'works' | 'off' | 'stopped' | 'ended'; why?: string; program?: string; model?: string; account?: string; // these three of Agenity itself
  needs?: 'sign_in' | 'plan'; // it stands still until the person signs in again or pays, as Agenity says it
  last?: { by_person?: boolean; text: string; at: string };
  calls?: { at: string }; // the last time that it called the person
};
/** A sentence of the person that holds longer (docs/adr/0042): where, '' for all their projects. */
export type Noted = { id: string; text: string; project?: string; team?: string };
export type Message = {
  id: string; by_person?: boolean; body: string; at: string; kind?: string; missed?: boolean; later?: boolean; repo?: string;
  answers?: string; // the message that this one belongs to
  item?: Item & { ended?: string; said?: string }; // what Agenity knows about a question, a decision and something to look at
  at_once?: { text: string; by?: string; at: string }; // the first word, because the agent was at work
  noted?: Noted[];
  not_noted?: boolean; // something of it looks like a password or a key, and nobody notes one
  apart?: boolean; // it stands in the Inbox alone
  waits?: boolean; unsent?: string; before?: Set<string>; // written here, and not known at Agenity yet
  says?: boolean; // the person is still saying it
  place?: Where; // where they were when they began to say it: a message can wait for the line longer than they stay there
};
export type Raci = { team: string; lead?: string; goal?: string; who: { name: string; program?: string; model?: string; model_name?: string; leads?: boolean }[]; rows: { role: string; name: string; what?: string; parts: Record<string, string> }[] };
export type Ticket = { number: number; title: string; url?: string; points?: number; column: string; created: string; closed_at?: string; dropped?: boolean };
export type Progress = { repo?: string; server?: string; tickets: Ticket[]; more?: boolean; error?: string; agents: { name: string; usd_used?: number; worth_usd?: number; tokens?: number }[] };
export type Said = { id: string; author: string; recipients?: string[]; body: string; created_at: string; kind?: string };

type Now = {
  phase: 'new' | 'ready';
  line: { state: State; why: string };
  chats: Chat[] | null;
  said: Record<string, Message[]>; // what Agenity has, by the name of the agent
  mine: Record<string, Message[]>; // what waits here
  progress: Record<string, Progress>;
  raci: Record<string, Raci>;
  rooms: Record<string, Said[]>; // what the agents of a project write each other, the newest first
  forYou: number; // what waits for the person in the Inbox, as Agenity counts it
  inbox: boolean; // this Agenity has one
  talks: number; // when the person began the last conversation aloud, on whatever device: a number of Agenity
  off: boolean; // the person speaks off the record, to every agent; each of their conversations says it
  trouble: string;
};

const NOTHING: Now = { phase: 'new', line: { state: 'calling', why: '' }, chats: null, said: {}, mine: {}, progress: {}, raci: {}, rooms: {}, forYou: 0, inbox: false, talks: 0, off: false, trouble: '' };
let now: Now = NOTHING;
const ears = new Set<() => void>();
function change(part: Partial<Now>) {
  now = { ...now, ...part };
  for (const ear of ears) ear();
}
export const subscribe = (ear: () => void) => { ears.add(ear); return () => { ears.delete(ear); }; };
export const state = () => now;
/** What `pick` finds in it. It has to return the same thing while nothing has changed. */
export function useApp<T>(pick: (now: Now) => T): T {
  return useSyncExternalStore(subscribe, () => pick(now), () => pick(now));
}

const CONNECTION = 'connection';

/** Asks Agenity. A no comes as an error in its own words. */
export async function ask<T = unknown>(method: string, path: string, body?: object): Promise<T> {
  return parsed(await askText(method, path, body)) as T;
}
/** The same as it came, for an answer that is long and often the one from before. */
export async function askText(method: string, path: string, body?: object): Promise<string> {
  const a = await line.ask(method, '/api/v1' + path, body ? JSON.stringify(body) : '');
  if (a.status < 200 || a.status > 299) throw new Refusal(parsed(a.text)?.error || 'Agenity did not answer as expected.', a.status);
  return a.text;
}
/** A picture that Agenity has, for an Image. */
export async function picture(path: string): Promise<string> {
  const a = await line.picture('/api/v1' + path);
  if (a.status !== 200) throw new Refusal('', a.status);
  return `data:image/png;base64,${a.body}`; // whoever draws it looks for itself which kind it is
}
function parsed(text: string): any { try { return JSON.parse(text); } catch { return null; /* it is not Agenity that answers */ } }
/** Agenity has heard the question and says no: 404 also when it is older than what the app asks for. Every other error is one of the line. */
export class Refusal extends Error { constructor(why: string, public status = 0) { super(why); } }
const words = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '');

// ---- The line ----

let shut = ''; // the connection, while the app has been started and nobody sees it
/** The phone has started the app for something of its own. Its screens would only ask for what nobody sees. */
export const isShut = () => !!shut;
/** At the start of the app. */
export function begin() {
  const connection = safe.get(CONNECTION);
  if (!connection) return;
  const known = memory.read<{ chats: Chat[]; said: Record<string, Message[]>; forYou?: number }>('chats');
  change({ phase: 'ready', chats: known?.chats ?? null, said: known?.said ?? {}, forYou: known?.forYou ?? 0 });
  // An iPhone starts the app also for an answer in a note, or to look what is new. The hub knows this phone by one key, so
  // the line of the screens waits until somebody sees them.
  if (AppState.currentState === 'background') { shut = connection; front = false; return; }
  if (closed.can && liked.get().tells) closed.on(connection, liked.get().lock); // the phone may have ended it
  open(connection);
  line.wake(); // somebody sees the app now, so its notes have done their work
  beat();
}
function open(connection: string) {
  line.open(connection, {
    state(state, why) {
      change({ line: { state, why } });
      if (state === 'up') { loadChats().then(loadProjects); for (const name of looked.keys()) loadChat(name); sendAgain(); }
      if (state === 'out') closed.off();
    },
    news(kind, data) {
      for (const hear of listeners) hear(kind);
      if (kind === 'chats') { loadChats(); for (const name of looked.keys()) loadChat(name); }
      if (kind === 'connect') { try { const to = JSON.parse(data); for (const go of guides) go(to.meta?.agent || to.actor || to.body); } catch { /* another version */ } }
    },
  });
}
const listeners = new Set<(kind: string) => void>();
/** Something is new at Agenity: "chats", "course", "connect". */
export const onNews = (hear: (kind: string) => void) => { listeners.add(hear); return () => { listeners.delete(hear); }; };
const guides = new Set<(agent: string) => void>();
/** Agenity connects the person with somebody. */
export const onConnect = (go: (agent: string) => void) => { guides.add(go); return () => { guides.delete(go); }; };

/** Says whether this phone has come in. When it is not wanted any more nothing changes. */
export async function connect(link: string, name: string, wanted: () => boolean) {
  const connection = await line.connect(link, name);
  if (!wanted()) return false;
  await leave();
  safe.set(CONNECTION, connection);
  begin();
  return true;
}
/** This phone forgets its Agenity. On the page it stands in the list until somebody removes it there. */
export async function leave() {
  clearInterval(beats);
  line.close();
  closed.off();
  liked.set({ tells: undefined }); // the next Agenity is another one
  await safe.remove(CONNECTION);
  memory.forget();
  change({ ...NOTHING });
}

// ---- Messages while the app is closed ----

/** Whether the app asks the person if it should tell them: once, when there is something to tell. */
export const wouldTell = (chats: Chat[] | null, tells?: boolean) => closed.can && tells === undefined && !!chats?.some((c) => c.last);
/** What is in the way comes as an error in words. */
export async function tellMe(on: boolean) {
  if (!on) {
    closed.off();
    liked.set({ tells: false });
    ask('PUT', '/phone', { rings: false }).catch(() => {});
    return;
  }
  if (!(await closed.may())) throw new Error('The phone does not let this app show notes. You can allow it in the settings of the phone, under Apps, Agenity.');
  if (!(await ask<{ rings?: boolean }>('PUT', '/phone', { rings: true })).rings) throw new Error('Your Agenity is older than 0.35 and cannot do this yet. Update it first.');
  closed.on(safe.get(CONNECTION)!, liked.get().lock);
  liked.set({ tells: true });
  closed.stayAwake();
}
/** With the lock on, a note says who has written and not what. */
export function lockApp(on: boolean) {
  liked.set({ lock: on });
  if (closed.can && liked.get().tells) closed.on(safe.get(CONNECTION)!, on);
}

// ---- The chats ----

/** What an agent is called: as a person has named it, else what it is. The rule is the page's, and holds wherever they read of one. */
export const titleOf = (c?: Chat) => home.agent(c?.name ?? '', !!c?.lead);
/** The same by the name that the agents write to each other. Somebody who is not here any more keeps that. */
export function useCalled() { const chats = useApp((a) => a.chats); return useCallback((name = '') => titleOf(chatOf(chats, name)) || name, [chats]); }
/** The same where nothing beside it says of which project it is. */
export const wholeTitle = (c: Chat) => (c.lead ? `${titleOf(c)} · ${c.team}` : titleOf(c));
export const itself = (chats: Chat[] | null) => chats?.find((c) => c.itself && c.state !== 'off');
export const chatOf = (chats: Chat[] | null, name: string) => chats?.find((c) => c.name === name);

const REST = 500; // an agent at work is news many times a second
/** One call at a time. What comes in meanwhile leads to one more. */
function paced(what: () => Promise<void>) {
  let runs = false, again = false;
  return async () => {
    if (runs) { again = true; return; }
    runs = true;
    try {
      do { again = false; await what(); if (again) await new Promise((go) => setTimeout(go, REST)); } while (again);
    } finally { runs = false; }
  };
}
export const loadChats = paced(async () => {
  try {
    const text = await askText('GET', '/chats'), got = (parsed(text) ?? {}) as { chats?: Chat[]; for_you?: number; approvals?: unknown[]; talks?: number; inbox?: { open: number } }, forYou = got.inbox?.open ?? (got.for_you ?? 0) + (got.approvals?.length ?? 0);
    change({ chats: got.chats ?? [], forYou, inbox: !!got.inbox, talks: got.talks ?? 0, trouble: '' });
    closed.count(forYou);
    if (partner) closed.hears(text, partner);
    keep();
  }
  catch (e) { change({ trouble: words(e) }); }
});

const at = (name: string, what: string) => `/chats/${encodeURIComponent(name)}/${what}`;
const loads = new Map<string, () => Promise<void>>();
export function loadChat(name: string) {
  let load = loads.get(name);
  if (!load) {
    load = paced(async () => {
      try {
        const is = await ask<{ messages: Message[]; off?: boolean }>('GET', at(name, 'messages')), got = is.messages ?? [];
        const mine = (now.mine[name] ?? []).filter((m) => m.says || !arrived(m, got));
        change({ said: { ...now.said, [name]: got }, mine: { ...now.mine, [name]: mine }, off: !!is.off });
        keep(); read(name);
        for (const hear of hears) hear(name, got);
      } catch { /* the line says what is wrong */ }
    });
    loads.set(name, load);
  }
  return load();
}
const hears = new Set<(name: string, all: Message[]) => void>();
/** The conversation aloud hears here what is new. */
export const onSaid = (hear: (name: string, all: Message[]) => void) => { hears.add(hear); return () => { hears.delete(hear); }; };

// The news can bring a message before the answer to its sending is here.
const arrived = (m: Message, all: Message[]) => all.some((r) => r.id === m.id || (!m.missed && r.by_person && r.body === m.body && !m.before?.has(r.id)));

// The conversations that are on the screen, and whether they are read there.
const looked = new Map<string, number>();
export function look(name: string) {
  looked.set(name, (looked.get(name) ?? 0) + 1);
  loadChat(name); here();
  return () => { const n = (looked.get(name) ?? 1) - 1; if (n > 0) looked.set(name, n); else looked.delete(name); here(); };
}
/** Agenity knows with whom somebody speaks right now: what stands there in front of them does not come into their Inbox too. It
    forgets that within a minute, so a phone that is gone holds nothing back. */
const page = `phone-${Math.random().toString(36).slice(2)}`;
let with_ = '', when = 0;
function here() {
  const name = front ? [...looked.keys()].at(-1) ?? '' : '';
  if (now.phase !== 'ready' || (name === with_ && (!name || Date.now() - when < 15000))) return;
  with_ = name; when = Date.now();
  ask('POST', '/here', { page, with: name }).catch(() => { when = 0; });
}
const told = new Map<string, string>(); // until when Agenity knows them as read
let front = true;
function read(name: string) {
  const last = now.said[name]?.findLast((m) => !m.by_person)?.at, unread = chatOf(now.chats, name)?.unread;
  // The list alone does not say it: it may come after the message, and still count nothing.
  if (!front || !looked.has(name) || !last || (!unread && told.get(name) === last)) return;
  told.set(name, last);
  if (unread) change({ chats: now.chats!.map((c) => (c.name === name ? { ...c, unread: 0 } : c)) });
  ask('POST', at(name, 'read'), { at: last }).catch(() => told.delete(name));
}

let n = 0;
const put = (name: string, what: (all: Message[]) => Message[]) => change({ mine: { ...now.mine, [name]: what(now.mine[name] ?? []) } });
const written = (name: string, body: string): Message => ({ id: `mine-${Date.now()}-${++n}`, by_person: true, body, at: new Date().toISOString(), before: new Set(now.said[name]?.map((r) => r.id)), place: inFront(name) });
/** What the person says stands in the chat from its first word on. send() makes the message of the same bubble. */
export function saying(name: string, body: string, bubble?: Message): Message {
  const m = bubble ? { ...bubble, body } : { ...written(name, body), says: true };
  put(name, (all) => (bubble ? all.map((x) => (x.id === m.id ? m : x)) : [...all, m]));
  return m;
}
/** It is not sent, and stays there with a way to do that. */
export const unsaid = (name: string, bubble: Message, why: string) => put(name, (all) => all.map((x) => (x.id === bubble.id ? { ...x, says: undefined, unsent: why } : x)));

const NEVER = 'It waits for the line';
export async function send(name: string, body: string, instead?: Message) {
  body = body.trim();
  if (!body) return;
  const m: Message = { ...(instead?.says ? { ...instead, body, says: undefined } : { ...written(name, body), ...(instead && { place: instead.place }) }), waits: true };
  put(name, (all) => (all.some((x) => x.id === m.id) ? all.map((x) => (x.id === m.id ? m : x)) : [...all.filter((x) => x !== instead), m]));
  try {
    const a = await ask<{ id: string; missed?: boolean; stopped?: boolean }>('POST', at(name, 'messages'), { body, zone: -new Date().getTimezoneOffset(), place: m.place }); // its clock is so many minutes ahead of UTC
    put(name, (all) => all.map((x) => (x.id === m.id ? { ...x, waits: false, id: a.id ?? x.id, missed: a.missed } : x)));
    loadChat(name);
    return a;
  } catch (e) {
    const refused = e instanceof Refusal;
    put(name, (all) => all.map((x) => (x.id === m.id ? { ...x, waits: !refused, unsent: refused ? words(e) : NEVER } : x)));
    throw e;
  }
}
/** The line is back: what has waited goes out, unless it had arrived after all. */
async function sendAgain() {
  for (const name of Object.keys(now.mine)) {
    if (!now.mine[name].some((m) => m.unsent === NEVER)) continue;
    await loadChat(name);
    for (const m of now.mine[name].filter((x) => x.unsent === NEVER)) await send(name, m.body, m).catch(() => {});
  }
}

// ---- The projects ----

/** The projects are the teams in which somebody works, in the order of their names. */
export const projectsOf = (chats: Chat[] | null) => [...new Set((chats ?? []).filter((c) => !c.itself && c.team && c.team !== 'skill-check').map((c) => c.team))].sort();
export const loadProjects = async () => { await Promise.all(projectsOf(now.chats).map(loadProgress)); };
export async function loadProgress(team: string) {
  try { const p = await ask<Progress>('GET', `/teams/${encodeURIComponent(team)}/progress`); change({ progress: { ...now.progress, [team]: p } }); } catch { /* as above */ }
}
export async function loadRaci(team: string) {
  try { const r = await ask<Raci>('GET', `/teams/${encodeURIComponent(team)}/raci`); change({ raci: { ...now.raci, [team]: r } }); } catch { /* as above */ }
}
export async function loadRoom(team: string) {
  try { const r = await ask<{ messages: Said[] }>('GET', `/teams/${encodeURIComponent(team)}/messages`); change({ rooms: { ...now.rooms, [team]: r.messages ?? [] } }); } catch { /* as above */ }
}

// ---- The app on the screen, and away from it ----

const LOOK = 5000; // nobody says when an agent begins or ends its work, so the list is read again
let beats: ReturnType<typeof setInterval> | undefined;
function beat() { clearInterval(beats); beats = setInterval(() => { if (front && now.line.state === 'up') { loadChats(); here(); } }, LOOK); }

let partner = ''; // with whom one speaks while nobody sees the app
/** When the newest thing was written that the person has seen in the list. */
const newest = () => (now.chats ?? []).flatMap((c) => [c.last?.at, c.calls?.at]).reduce<string>((most, at) => (at && Date.parse(at) > (Date.parse(most) || 0) ? at : most), '');
export function toFront() {
  front = true; partner = '';
  if (shut) { shut = ''; return begin(); }
  if (now.phase === 'ready') { line.wake(); beat(); here(); for (const name of looked.keys()) read(name); }
}
export function toBack() {
  // Who has spoken until now has not seen what came meanwhile.
  const seen = partner ? '' : newest();
  front = false; partner = '';
  clearInterval(beats); here();
  for (const leave of leaves) leave();
  if (now.phase === 'ready') line.sleep(seen);
}
/** The app goes away and one speaks on: the line stays, and what calls the person comes as a note. */
export function stay(name: string) {
  const c = chatOf(now.chats, name), seen = partner ? '' : newest();
  partner = name;
  closed.stays(c ? wholeTitle(c) : name, seen);
}
const leaves = new Set<() => void>();
/** The app goes away: the moment to keep what is large. */
export const onLeave = (keeps: () => void) => { leaves.add(keeps); return () => { leaves.delete(keeps); }; };
export const wake = () => line.wake();

const MOST = 60; // messages of a chat that are there before the line is
let later: ReturnType<typeof setTimeout> | undefined;
/** What the phone shows at its next start, before Agenity has answered. What was noted of the person is not in it: that lies
    locked at Agenity, and nowhere else (./mine.ts). */
function keep() {
  clearTimeout(later);
  later = setTimeout(() => {
    if (now.phase !== 'ready') return;
    const said = Object.fromEntries(Object.entries(now.said).map(([name, all]) => [name, all.slice(-MOST).map((m) => ({ ...m, noted: undefined, not_noted: undefined }))]));
    memory.write('chats', { chats: now.chats, said, forYou: now.forYou });
  }, 1000);
}
