// The conversation aloud. It listens, sends what the person has said after a short pause, and reads
// the answer. Whoever speaks into an answer ends it. The rules are those of the page
// (web/src/components/ws/WsAloud.svelte): the wave speaks with Agenity itself, the microphone with
// the agent of the open chat.
import { useSyncExternalStore } from 'react';
import { liked } from '../liked';
import { ask, chatOf, itself, look, onConnect, onSaid, send, state as app, subscribe, type Message } from '../store';
import { phoneEar } from './phone';
import { askService, pieces, say as aloud } from './service';

export type Ear = {
  whileSpeaking: boolean;
  allowed(): Promise<boolean>;
  languages(): Promise<string[]>;
  listen(o: { language: string; onWords(words: string, final: boolean): void; onLevel(level: number): void; onEnd(): void; onTrouble(why: string): void }): () => void;
};
export type Voice = {
  voices(): Promise<{ id: string; name: string; language: string; good: boolean }[]>;
  say(text: string, how: { language: string; voice: string; rate: number; deeper: boolean }): { done: Promise<void>; stop(): void };
};

export type Talk = {
  agent: string; // with whom, "" when there is none
  live: boolean; // it began with Agenity itself
  does: 'listens' | 'thinks' | 'speaks' | 'rests' | 'stopped';
  heard: string; // the words of the person: as they come, or the last ones
  says: string; // the sentence that is read
  level: number; // how loud it is, 0 to 1
  muted: boolean;
  note: string; // what a person may want to know, and nothing is wrong
  trouble: string;
};
const NONE: Talk = { agent: '', live: false, does: 'stopped', heard: '', says: '', level: 0, muted: false, note: '', trouble: '' };
let now = NONE;
const ears = new Set<() => void>();
const change = (part: Partial<Talk>) => { now = { ...now, ...part }; for (const ear of ears) ear(); };
export const useTalk = () => useSyncExternalStore((ear) => { ears.add(ear); return () => { ears.delete(ear); }; }, () => now, () => now);

const PAUSE = 1400, SOON = [1000, 600]; // so long nobody speaks, then a sentence is finished
const QUIET = 90_000; // so long nobody speaks, then it does not listen any more
const LAST_WORDS = 5000; // so long Agenity may take to say that it has connected them

let run = 0; // counts the conversations: what comes late belongs to an old one
let known: Set<string> | null = null;
let line: string[] = []; // the pieces that are still to be read
let voice: { stop(): void } | null = null;
let stopEar: (() => void) | null = null;
let ends: (() => void)[] = [];
let pause: ReturnType<typeof setTimeout> | undefined, quiet: ReturnType<typeof setTimeout> | undefined, goes: ReturnType<typeof setTimeout> | undefined;
let next = '';
let talks = false; // the person is in the middle of a sentence: nobody speaks into it
let began = Infinity, begins = 0; // when this conversation began, by the number of Agenity
let elsewhere = false; // it has ended here, because it goes on at another device

/** The phone asks whether the app may use the microphone. For Android the app is away meanwhile. */
let asks = false;

/** Begins it with this agent. goesOn: it is the same conversation, with somebody else. */
export async function talkWith(agent: string, live: boolean, goesOn = false) {
  const anew = !goesOn || elsewhere;
  stopTalk();
  const mine = ++run;
  askService();
  if (anew) tells();
  known = null;
  change({ ...NONE, agent, live, does: 'listens' });
  ends = [look(agent), onSaid(news), subscribe(givesWay), onConnect((to) => { next = to; clearTimeout(goes); goes = setTimeout(goOn, LAST_WORDS); })];
  asks = true;
  const may = await phoneEar.allowed().finally(() => { asks = false; });
  if (!may) { if (mine === run) change({ does: 'rests', trouble: 'The app may not use the microphone. Allow it in the settings of the phone.' }); return; }
  if (mine === run) hear();
}
/** The other devices of the person hear of it, and give way. An older Agenity does not know this, and then nobody does. */
async function tells() {
  const mine = ++begins;
  began = Infinity;
  const said = await ask<{ since?: number }>('POST', '/speech/begin').catch(() => null);
  if (mine === begins && said?.since) { began = said.since; givesWay(); }
}
/** Two devices in one room would both read each answer, and take the voice of the other one for the person. */
function givesWay() {
  if (!now.agent || elsewhere || app().talks <= began) return;
  const { agent, live } = now;
  stopTalk();
  elsewhere = true;
  change({ agent, live, does: 'rests', note: 'You speak on another device now, so this one is quiet.' });
}
export function stopTalk() {
  run++;
  elsewhere = false;
  for (const end of ends) end();
  ends = []; line = []; next = ''; talks = false;
  clearTimeout(pause); clearTimeout(quiet); clearTimeout(goes);
  deaf(); voice?.stop(); voice = null;
  change(NONE);
}
/** The app goes away, and nobody listens on in secret. The question of the phone itself is no going away. */
export function leaveTalk() { if (!asks) stopTalk(); }
export function mute(muted: boolean) { change({ muted }); if (muted) { deaf(); clearTimeout(pause); talks = false; } else hear(); }
/** A tap: it ends what is read, or begins to listen again. */
export function tap() { if (voice) hush(); else if (now.muted) mute(false); else hear(); }
export function backToAgenity() { const above = itself(app().chats); if (above) talkWith(above.name, true, true); }

function hush() { line = []; voice?.stop(); }
function deaf() { stopEar?.(); stopEar = null; change({ level: 0 }); }

function hear() {
  if (elsewhere) { talkWith(now.agent, now.live); return; }
  if (!now.agent || stopEar || now.muted || (voice && !phoneEar.whileSpeaking)) return;
  const mine = run;
  let before = '', words = '', empty = 0;
  if (!voice) change({ does: now.does === 'thinks' ? 'thinks' : 'listens', trouble: '' });
  const rest = () => { clearTimeout(quiet); quiet = setTimeout(() => { if (mine === run && !voice) { deaf(); change({ does: 'rests' }); } }, QUIET); };
  const all = () => `${before} ${words}`.replace(/\s+/g, ' ').trim();
  const said = () => {
    const what = all();
    talks = false; before = words = '';
    if (!what || mine !== run) return;
    deaf(); say(what); hear();
  };
  const begin = () => {
    const at = Date.now();
    stopEar = phoneEar.listen({
      language: liked.get().language,
      onWords(w, final) {
        if (mine !== run) return;
        if (voice) { if (w.length < 3) return; hush(); }
        words = w; talks = true; empty = 0;
        change({ heard: all(), does: 'listens' });
        rest(); clearTimeout(pause);
        pause = setTimeout(said, now.live ? SOON[final ? 1 : 0] : PAUSE);
      },
      onLevel(level) { if (mine === run) change({ level }); },
      onEnd() { // some phones end after each sentence, or when it is quiet
        stopEar = null;
        if (mine !== run || now.muted) return;
        before = all(); words = '';
        if (Date.now() - at < 700 && ++empty > 5) { change({ does: 'rests' }); return; }
        begin();
      },
      onTrouble(why) { stopEar = null; if (mine === run) change({ does: 'rests', trouble: why }); },
    });
  };
  rest(); begin();
}

async function say(words: string) {
  const mine = run;
  change({ heard: words, does: 'thinks', says: '' });
  try {
    const a = await send(now.agent, words);
    if (mine === run && a?.stopped) change({ trouble: 'It is stopped, and gets no messages.' });
  } catch (e) { if (mine === run) change({ does: 'listens', trouble: `That was not sent. ${e instanceof Error ? e.message : ''}` }); }
}

function news(name: string, all: Message[]) {
  if (name !== now.agent) return;
  if (!known) { known = new Set(all.map((m) => m.id)); return; } // what was there before
  const heard = known, fresh = all.filter((m) => !heard.has(m.id));
  for (const m of fresh) heard.add(m.id);
  line.push(...fresh.filter((m) => !m.by_person && m.kind !== 'shift').flatMap((m) => pieces(m.body)));
  read();
}
async function read() {
  if (voice || !line.length || talks) return;
  const mine = run, above = itself(app().chats)?.name;
  if (!phoneEar.whileSpeaking) deaf();
  while (line.length) {
    const piece = line.shift()!;
    const one = aloud(piece, above && now.agent !== above ? now.agent : '', line[0], {
      onSound: () => { if (mine === run) change({ does: 'speaks', says: piece }); },
      onNote: (note) => { if (mine === run) change({ note }); },
    });
    voice = one;
    hear();
    await one.done;
    if (mine !== run) return;
  }
  voice = null;
  if (next) return goOn();
  change({ does: 'listens', says: '' });
  hear();
}
function goOn() {
  if (!next || voice || line.length) return; // it comes back when that is read
  talkWith(next, true, true);
}
/** What the person calls the one they speak with. */
export const partner = (t: Talk) => { const c = chatOf(app().chats, t.agent); return c?.lead ? `Tech Lead · ${c.team}` : t.agent; };
