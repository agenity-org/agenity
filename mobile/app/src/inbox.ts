// The Inbox (docs/adr/0065, 0089). Agenity says what waits for the person, what they have asked and what is over, in its order
// and with its numbers. What they answer goes out like a message: where there is no line it waits for it, and goes by itself.
import { useSyncExternalStore } from 'react';
import { itemAt } from '../../../web/src/lib/inbox.js';
import { loadHome } from './home';
import { wordsOf } from './reads';
import { ask, loadChats, Refusal, state, subscribe as onStore } from './store';

export type Kind = 'question' | 'approval' | 'task' | 'answer' | 'look' | 'news';
export type Row = {
  id: string; kind: Kind; form: string; title: string; says?: string; project: string; from: string; over?: string; at: string; due?: string; later?: string; ticket?: number; unread?: boolean; acts?: boolean; group?: string;
  holds?: { tickets: number; points?: number }; how?: string; ended?: string; to?: string; state?: string; about?: string; got?: string; step?: string; on?: { ticket: number; title?: string }; answer?: { text: string; at: string; unread?: boolean };
};
export type List = { items: Row[]; more?: boolean; all: number; groups?: Record<string, number>; counts?: { open: number; asked: number; kinds: Record<string, number> } };
export type Item = Row & {
  text: string; question?: string; asked?: string; why?: string; meanwhile?: string; facts?: { name: string; text: string; warns?: boolean; rows?: { name: string; text: string }[] }[]; lasts?: string; choices?: string[]; number?: { is: number; step?: number; from?: number; to?: number; unit?: string };
  files?: { name: string; size: number }[]; opens?: string[]; artifact?: { id: string }; thread?: { id: string; from?: string; me?: boolean; text: string; at: string }[]; path?: { what: string; who?: string; at: string }[];
  said?: string; chose?: string[]; did?: boolean; came?: string; trouble?: string; kept?: string; link?: string; shown: string; back?: boolean; ticket_title?: string; run?: string;
};
/** What an answer gives: exactly what the form of the item asks for. */
export type Given = { choices?: string[]; text?: string; number?: number; date?: string };

/** What they have said and Agenity does not have yet, or has just got. says: it in words. typed: what stands in the field again when it was refused. */
export type Out = { id: string; of: string; what: 'answer' | 'say'; says: string; typed: string; body: object; at: string; noLine?: boolean; why?: string; arrived?: number; missed?: boolean };
let out: Out[] = [];
const ears = new Set<() => void>();
const change = (to: Out[]) => { out = to; for (const ear of ears) ear(); };
const subscribe = (ear: () => void) => { ears.add(ear); return () => { ears.delete(ear); }; };
export const useOut = () => useSyncExternalStore(subscribe, () => out, () => out);
const alter = (id: string, part: Partial<Out>) => change(out.map((o) => (o.id === id ? { ...o, ...part } : o)));
export const drop = (id: string) => change(out.filter((o) => o.id !== id));

const newId = () => 'xxxxxxxx-xxxx-4xxx-8xxx-xxxxxxxxxxxx'.replace(/x/g, () => Math.floor(Math.random() * 16).toString(16)); // the same one on a second try, so nothing is said twice
async function goes(o: Out) {
  try {
    const a = await ask<{ missed?: boolean } | null>('POST', `${itemAt(o.of)}/${o.what}`, { ...o.body, id: o.id, zone: -new Date().getTimezoneOffset() });
    alter(o.id, { noLine: false, arrived: Date.now(), missed: a?.missed });
  } catch (e) { alter(o.id, e instanceof Refusal ? { noLine: false, why: wordsOf(e) } : { noLine: true }); }
  loadChats(); loadHome();
}
function sends(o: Omit<Out, 'id' | 'at'>) {
  const is = { ...o, id: newId(), at: new Date().toISOString() };
  change([...out.filter((x) => x.of !== o.of || x.what !== 'answer' || o.what !== 'answer'), is]);
  return goes(is);
}
/** The answer. shown: what stood there when they gave it, and a yes counts only for that. */
export const answers = (is: Pick<Item, 'id' | 'shown'>, says: string, given: Given, typed = '') => sends({ of: is.id, what: 'answer', says, typed, body: { ...given, shown: is.shown } });
/** They ask back: whoever wrote it hears it, and it stays open. */
export const asksBack = (id: string, text: string) => sends({ of: id, what: 'say', says: text, typed: text, body: { text } });
export function sendsAgain(id: string) { const o = out.find((x) => x.id === id); if (o) { alter(id, { why: undefined }); goes(o); } }
let up = false;
onStore(() => {
  const is = state();
  if (is.phase === 'new' && out.length) change([]);
  if ((is.line.state === 'up') !== up && (up = !up)) for (const o of out.filter((x) => x.noLine)) goes(o);
});

/** Something that they do with an item and that is no answer: read, later. */
export async function does(id: string, what: 'read' | 'later', body: object = {}) { try { return await ask<Item | null>('POST', `${itemAt(id)}/${what}`, body); } finally { loadChats(); loadHome(); } }
