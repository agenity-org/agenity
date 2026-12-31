// The conversation aloud. It listens, sends what the person has said after a short pause, and reads
// the answer. Whoever speaks into an answer ends it. The rules are those of the page
// (web/src/components/ws/WsAloud.svelte): the wave speaks with Agenity itself, the microphone with
// the agent of the open chat.
import { useSyncExternalStore } from 'react';
import { liked } from '../liked';
import { ask, chatOf, itself, look, onConnect, onSaid, saying, send, state as app, stay, subscribe, toBack, unsaid, type Message } from '../store';
import { net } from '../net';
import { w } from '../words';
import { passes, type Lack } from './lack';
import { phoneEar, phoneVoice } from './phone';
import { askService, pieces, records, say as aloud, understood } from './service';

/** A WAV of what the microphone heard, and when that began. */
export type Recording = { bytes: Uint8Array; since: number };
export type Hearing = {
  stop(): void;
  /** Ends it too, and gives the recording, or null when there is none. */
  finish(): Promise<Recording | null>;
};
export type Ear = {
  whileSpeaking: boolean;
  unseen: boolean; // it hears on while the screen is off, or another app is in front
  records: boolean; // it can keep the sound
  allowed(): Promise<boolean>;
  languages(): Promise<string[]>;
  /** onLack: it does not listen, and has ended. */
  listen(o: { language: string; records: boolean; onBegin(): void; onWords(words: string, final: boolean): void; onLevel(level: number): void; onEnd(): void; onLack(what: Lack): void }): Hearing;
};
export type Voice = {
  voices(): Promise<{ id: string; name: string; language: string; good: boolean }[]>;
  say(text: string, how: { language: string; voice: string; rate: number; deeper: boolean }): { done: Promise<void>; stop(): void };
};

export type Talk = {
  agent: string; // with whom, "" when there is none
  live: boolean; // it began with Agenity itself
  does: 'begins' | 'listens' | 'thinks' | 'speaks' | 'rests' | 'stopped';
  heard: string; // the words of the person: as they come, or the last ones
  open: boolean; // they are not sent yet
  says: string; // the sentence that is read
  level: number; // how loud it is, 0 to 1
  muted: boolean;
  note: string; // what a person may want to know, and nothing is wrong
  lack: Lack | null; // why the phone does not listen, once the person has to know it
  trouble: string;
};
const NONE: Talk = { agent: '', live: false, does: 'stopped', heard: '', open: false, says: '', level: 0, muted: false, note: '', lack: null, trouble: '' };
let now = NONE;
const ears = new Set<() => void>();
const change = (part: Partial<Talk>) => { now = { ...now, ...part }; for (const ear of ears) ear(); };
export const useTalk = () => useSyncExternalStore((ear) => { ears.add(ear); return () => { ears.delete(ear); }; }, () => now, () => now);

const THOUGHT = 2000; // so long nobody speaks, then it was all: who thinks aloud pauses for a second and more, as in web/src/lib/speech.js
const STILL = 3000; // and where it is never quiet, when so long no new word has come
const KNOWN = 500; // so long after its sound the phone knows a word
const FAINT = 1 / 3; // what is so much below the loudest, 20 dB, is not the person
const FADES = 0.002; // before a sentence the loudest counts a little less with each level, ten in a second: a door slams only once
const QUIET = 90_000; // so long nobody speaks, then it does not listen any more
const TRIES = [500, 1000, 2000, 4000, 5000]; // what passes by itself is tried again after these, and then after the last one again and again
const LASTS = 5000; // so long it is not worth a word
const WORKS = 700; // so long after it has begun a recognizer that cannot do it has said so
const BACK = 60_000; // who comes back from the settings within this time goes on
const LAST_WORDS = 5000; // so long Agenity may take to say that it has connected them
const LAST_OUT = 10_000; // so long the last sentence may take to go out before the app sleeps

let run = 0; // counts the conversations: what comes late belongs to an old one
let known: Set<string> | null = null;
let line: { text: string; answer: string }[] = []; // the pieces that are still to be read
let voice: { stop(): void; done: Promise<void> } | null = null;
let ear: Hearing | null = null;
let ends: (() => void)[] = [];
let pause: ReturnType<typeof setTimeout> | undefined, quiet: ReturnType<typeof setTimeout> | undefined, goes: ReturnType<typeof setTimeout> | undefined;
let next = '';
let talks = false; // the person is in the middle of a sentence: nobody speaks into it
/** That one: when its first word was known, its recordings, and the one before them, in which it may have begun. */
let sentence: { to: string; bubble: Message; first: number; early: Promise<Recording | null> | null; sounds: Promise<Recording | null>[] } | null = null;
let order: Promise<unknown> = Promise.resolve(); // what is said goes out in its order
let goesOut: Promise<unknown> = Promise.resolve(); // the last of it
let pocket = false; // it has ended while nobody sees the app, which sleeps when the last words are out
let began = Infinity, begins = 0; // when this conversation began, by the number of Agenity
/** What is missing now, since when, and how often it was tried. away is when the person has left the app to put it right. */
let missing: { what: Lack; since: number; tries: number; away: number } | null = null;
let tries: ReturnType<typeof setTimeout> | undefined, lasts: ReturnType<typeof setTimeout> | undefined;
let elsewhere = false; // it has ended here, because it goes on at another device
let unseen = false; // nobody sees the app, and one speaks on

/** The phone asks whether the app may use the microphone. For Android the app is away meanwhile. */
let asks = false;

/** Begins it with this agent. goesOn: it is the same conversation, with somebody else. */
export async function talkWith(agent: string, live: boolean, goesOn = false) {
  const anew = !goesOn || elsewhere;
  over();
  if (unseen) stay(agent);
  const mine = ++run;
  askService();
  if (anew) tells();
  known = null;
  change({ ...NONE, agent, live, does: 'begins' });
  ends = [look(agent), onSaid(news), subscribe(givesWay), onConnect((to) => { next = to; clearTimeout(goes); goes = setTimeout(goOn, LAST_WORDS); }), net.heard((online) => { if (online && missing && passes(missing.what)) hear(); })];
  asks = true;
  const may = await phoneEar.allowed().finally(() => { asks = false; });
  if (!may) { if (mine === run) lacks('forbidden'); return; }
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
  stopTalk('You spoke on another device.');
  elsewhere = true;
  change({ agent, live, does: 'rests', note: 'You speak on another device now, so this one is quiet.' });
}
/** Ends it. What the person is saying is said then, or with a reason it is not sent. */
export function stopTalk(why = '') {
  over(why);
  if (!unseen) return;
  unseen = false; pocket = true;
  Promise.race([order.then(() => goesOut), new Promise((go) => { setTimeout(go, LAST_OUT); })]).then(() => { if (pocket) { pocket = false; toBack(); } });
}
function over(why = '') {
  if (why) aside(why); else said();
  run++;
  elsewhere = false;
  for (const end of ends) end();
  ends = []; line = []; next = ''; talks = false;
  clearTimeout(pause); clearTimeout(quiet); clearTimeout(goes); enough();
  deaf(); voice?.stop(); voice = null;
  change(NONE);
}
/**
 * The app goes away. An iPhone hears on, as in a call, and shows it; true says that it does. Otherwise nobody listens on in
 * secret. The question of the phone itself is no going away, and who goes to the settings, because something is missing there, comes back.
 */
export function leaveTalk(): boolean {
  if (asks) return false;
  if (missing && !passes(missing.what)) { missing.away = Date.now(); hush(); return false; }
  if (phoneEar.unseen && now.agent && !missing && !elsewhere && !now.muted && now.does !== 'rests') { unseen = true; stay(now.agent); return true; }
  stopTalk('You left the app while you spoke.');
  return false;
}
/** Nobody sees why it does not hear any more. So it is said aloud, and then it ends: an iPhone would stop the app without a word. */
function bye(why: string) {
  if (sentence) said();
  const mine = run;
  clearTimeout(tries); clearTimeout(lasts); clearTimeout(quiet);
  line = []; deaf(); voice?.stop();
  voice = phoneVoice.say(why, { language: 'en-US', voice: '', rate: 1, deeper: false }); // it is English, whatever language one speaks
  voice.done.then(() => { if (mine !== run) return; voice = null; if (unseen) stopTalk(); else change({ does: 'rests' }); });
}
/** The app is there again. */
export function backToTalk() {
  unseen = pocket = false;
  const away = missing?.away;
  if (!away) return;
  missing!.away = 0;
  if (Date.now() - away < BACK) hear();
}
export function mute(muted: boolean) {
  change({ muted, note: '', trouble: '' });
  if (muted) enough();
  if (!muted) return hear();
  if (sentence) change({ heard: '', open: false, note: 'What you had begun to say was not sent. It stands in the chat.' });
  aside('You turned the microphone off while you spoke.');
  deaf(); clearTimeout(pause); talks = false;
}
/** A tap: it ends what is read, or begins to listen again. */
export function tap() { if (voice) hush(); else if (now.muted) mute(false); else hear(); }
export function backToAgenity() { const above = itself(app().chats); if (above) talkWith(above.name, true, true); }

function hush() { line = []; voice?.stop(); }
/** The phone does not listen. What passes by itself is tried again, quietly; the rest waits for the person. */
function lacks(what: Lack) {
  const again = passes(what);
  clearTimeout(quiet); clearTimeout(tries); clearTimeout(lasts);
  missing = { what, since: missing?.since ?? Date.now(), tries: (missing?.tries ?? 0) + 1, away: 0 };
  if (!voice && (!again || now.does !== 'thinks')) change({ does: again ? 'begins' : 'rests' });
  const say = () => { if (unseen) bye(w.live.unseen.lacks); else change({ lack: what }); }, left = missing.since + LASTS - Date.now();
  if (!again || (what === 'offline' && !unseen) || left <= 0) say(); else { if (now.lack) change({ lack: null }); lasts = setTimeout(say, left); }
  if (again) tries = setTimeout(hear, TRIES[Math.min(missing.tries, TRIES.length) - 1]);
}
/** Nothing is missing any more, or nobody wants to know. */
function enough() { missing = null; clearTimeout(tries); clearTimeout(lasts); if (now.lack) change({ lack: null }); }
function deaf() { ear?.stop(); ear = null; change({ level: 0 }); }
/** The person has said all of a sentence. */
function said() {
  if (!sentence) return;
  const mine = run, { to, bubble, first, early, sounds } = sentence;
  if (ear) sounds.push(ear.finish());
  sentence = null; ear = null; talks = false;
  change({ does: 'thinks', says: '', level: 0 });
  order = order.then(async () => {
    const start = await early, all = await Promise.all(sounds);
    const words = await understood(bubble.body, start ? [start, ...all] : all, first, (note) => { if (mine === run) change({ note }); })
      .catch(() => bubble.body); // whatever happens, what was said is sent
    if (mine === run && !sentence) change({ heard: words, open: false });
    goesOut = say(to, words, bubble, mine);
  });
}
/** They have not, and it stays in the chat. */
function aside(why: string) { if (sentence) unsaid(sentence.to, sentence.bubble, why); sentence = null; talks = false; }

function hear() {
  if (elsewhere) { talkWith(now.agent, now.live); return; }
  if (!now.agent || ear || now.muted || missing?.away || (voice && !phoneEar.whileSpeaking)) return;
  const mine = run;
  let before = '', words = '', whole = false, empty = 0;
  let early: Promise<Recording | null> | null = null; // an iPhone ends after six quiet seconds, also when somebody just begins to speak
  let loudest = 0, loud = 0, news = 0; // when somebody was loud, and when a word was new
  clearTimeout(tries);
  if (!voice && now.does !== 'thinks') change({ does: missing || now.does === 'begins' ? 'begins' : 'listens' });
  change({ trouble: '' });
  const rests = () => { if (unseen) bye(w.live.unseen.quiet); else change({ does: 'rests' }); };
  const rest = () => { clearTimeout(quiet); quiet = setTimeout(() => { if (mine === run && !voice) { deaf(); rests(); } }, QUIET); };
  const all = () => `${before} ${words}`.replace(/\s+/g, ' ').trim();
  const waits = () => {
    clearTimeout(pause);
    pause = setTimeout(() => { if (mine === run) { said(); hear(); } }, Math.min(news + STILL, Math.max(loud, news - KNOWN) + THOUGHT) - Date.now());
  };
  let works: ReturnType<typeof setTimeout> | undefined;
  const begin = () => {
    const at = Date.now();
    const one = ear = phoneEar.listen({
      language: liked.get().language,
      records: records(),
      onBegin() {
        if (mine !== run) return;
        const good = () => { if (mine !== run || ear !== one) return; enough(); if (now.does === 'begins') change({ does: 'listens' }); };
        if (missing) works = setTimeout(good, WORKS); else good();
      },
      onWords(w, final) {
        if (mine !== run) return;
        if (missing) enough();
        if (voice) { if (w.length < 3) return; hush(); }
        const was = plain(all());
        if (whole && !same(words, w)) before = all(); // an iPhone begins its words anew after a short pause
        words = w; whole = final; talks = true; empty = 0;
        sentence = { to: now.agent, first: Date.now(), early, sounds: [], ...sentence, bubble: saying(now.agent, all(), sentence?.bubble) };
        change({ heard: all(), open: true, does: 'listens' });
        if (!news || plain(all()) !== was) news = Date.now(); // an iPhone says the last words once more when it is quiet
        rest(); waits();
      },
      onLevel(level) {
        if (mine !== run) return;
        change({ level });
        loudest = Math.max(level, sentence ? loudest : loudest - FADES);
        if (level > loudest - FAINT) { loud = Date.now(); if (sentence) waits(); }
      },
      onEnd() { // some phones end after each sentence, or when it is quiet
        ear = null; clearTimeout(works);
        if (sentence) sentence.sounds.push(one.finish()); else early = one.finish();
        if (mine !== run || now.muted) return;
        before = all(); words = ''; whole = false;
        if (Date.now() - at < 700 && ++empty > 5) { rests(); return; }
        begin();
      },
      onLack(what) { clearTimeout(works); if (mine === run) { said(); deaf(); lacks(what); } },
    });
  };
  rest(); begin();
}

const plain = (words: string) => words.toLowerCase().replace(/[^\p{L}\p{N} ]+/gu, '');
/** Whether the phone says the same once more, and does not go on with the next words. */
const same = (was: string, is: string) => {
  const [a, b] = [was, is].map((w) => plain(w).split(' '));
  return b.length >= a.length * 0.6 && a[0] === b[0] && a[1] === b[1];
};

async function say(to: string, words: string, bubble: Message, mine: number) {
  try {
    const a = await send(to, words, bubble);
    if (mine === run && a?.stopped) change({ trouble: 'It is stopped, and gets no messages.' });
  } catch (e) { if (mine === run) change({ does: 'listens', trouble: `That was not sent. ${e instanceof Error ? e.message : ''}` }); }
}

function news(name: string, said: Message[]) {
  if (name !== now.agent) return;
  // What Agenity says at once for somebody who is at work is read out as well, as on the page.
  const all = said.flatMap((m) => (m.at_once ? [m, { id: `${m.id} at once`, body: m.at_once.text, at: m.at_once.at }] : [m])) as Message[];
  if (!known) { known = new Set(all.map((m) => m.id)); return; } // what was there before
  const heard = known, fresh = all.filter((m) => !heard.has(m.id));
  for (const m of fresh) heard.add(m.id);
  line.push(...fresh.filter((m) => !m.by_person && !['shift', 'passed', 'theirs'].includes(m.kind || '')).flatMap((m) => pieces(m.body).map((text) => ({ text, answer: m.id }))));
  read();
}
async function read() {
  if (voice || !line.length || talks) return;
  const mine = run, above = itself(app().chats)?.name;
  if (!phoneEar.whileSpeaking) deaf();
  while (line.length) {
    const { text, answer } = line.shift()!;
    const one = aloud(text, above && now.agent !== above ? now.agent : '', line[0]?.text, {
      onSound: () => { if (mine === run) change({ does: 'speaks', says: text }); },
      onNote: (note) => { if (mine === run) change({ note }); },
    }, answer);
    voice = one;
    hear();
    await one.done;
    if (mine !== run) return;
  }
  voice = null;
  if (next) return goOn();
  change({ does: missing ? 'begins' : 'listens', says: '' });
  hear();
}
function goOn() {
  if (!next || voice || line.length) return; // it comes back when that is read
  talkWith(next, true, true);
}
/** What the person calls the one they speak with. */
export const partner = (t: Talk) => { const c = chatOf(app().chats, t.agent); return c?.lead ? `${w.head.lead} · ${c.team}` : t.agent; };
