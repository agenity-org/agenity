// The first page (GET /api/v1/home, docs/adr/0031): how the projects stand, what waits for the person
// and what is new. And what the person does there: an answer, and a decision that they take back.
import { NO_ANSWER } from "./answer.js";
import { tick, untrack } from "svelte";
import { loadChats, onNews } from "./chats.svelte.js";
import { known } from "./kept.svelte.js";
import { ask } from "./setup.js";
import { answering, sends } from "./written.svelte.js";
import { lang, w } from "../words/index.js";

/** The address of the first page of a project, null for all of them. `at`: of an earlier moment. */
export const homeAt = (project, at = 0) => { const q = new URLSearchParams({ ...(project === null ? {} : { project }), ...(at ? { at: new Date(at).toISOString() } : {}) }); return `/home${q.size ? `?${q}` : ""}`; };
const REST = 3000; // an agent at work is news many times a second

/** The projects are the teams in which somebody works, the ones with a lead first. */
export function projectsOf(sessions) {
  const by = new Map();
  for (const s of sessions) if (s.team && s.team !== "skill-check" && s.role !== "shepherd") by.set(s.team, (by.get(s.team) || 0) + (s.plan ? 100 : 1));
  return [...by].sort((a, b) => (a[0] === "default") - (b[0] === "default") || b[1] - a[1] || a[0].localeCompare(b[0])).map(([name]) => name);
}

const watches = new Set();
/** There is news of the tickets of some project. */
export function ticketNews() { for (const soon of watches) soon(); }
/** Calls it then. Returns what ends that. */
export function onTicketNews(call) { watches.add(call); return () => watches.delete(call); }

/** One project, or all of them (null), read again whenever something may be new. `tells` gets it, or
 *  null with the reason why there is none; third whether that project is gone, and fourth of which moment
 *  the answer is. `at` is the moment to
 *  show, 0 for now: goTo shows another one. While somebody drags through the past one answer comes after
 *  the other, and the last one is that of the moment at which they stop. Returns { again, goTo, end }. */
export function watchHome(project, tells, at = 0) {
  let ended = false, asks = false, more = false, last = 0, timer, visited = 0;
  async function load() {
    clearTimeout(timer);
    if (asks) { more = true; return; }
    asks = true; more = false; last = Date.now();
    const then = at;
    let got = null, no = null;
    try { got = await ask(homeAt(project, then)); } catch (e) { no = e; }
    asks = false;
    if (ended) return;
    if (got) tells(got, "", false, then); else tells(null, no.message, no.status === 404, then);
    // What was new stays so while the person is here. It is a visit only when they see the page.
    if (!ended && got && !then && document.visibilityState === "visible" && Date.now() - visited > 60_000) {
      visited = Date.now();
      fetch("/api/v1/home/visit", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ project: got.all ? null : got.name }) }).catch(() => {});
    }
    if (at !== then) load();
    else if (more) soon();
  }
  function soon() {
    if (at) return; // what is over does not change
    clearTimeout(timer);
    timer = setTimeout(load, Math.max(0, last + REST - Date.now()));
  }
  const quiet = onNews(soon), seen = () => { if (document.visibilityState === "visible") soon(); };
  document.addEventListener("visibilitychange", seen);
  watches.add(soon);
  load();
  return {
    again: load,
    goTo(moment) {
      if (moment === at) return;
      at = moment;
      const now = !at && known(homeAt(project)); // back to now: what was known of it stands there at once
      if (now) tells(now.value, "", false, 0);
      load();
    },
    end() { ended = true; clearTimeout(timer); quiet(); watches.delete(soon); document.removeEventListener("visibilitychange", seen); },
  };
}

// What stands on Home now with its buttons, by ID. The conversation beside Home does not show the same card a second
// time, it leads there. null while Home still reads, and nothing where there is no Home.
let cards = $state.raw([]), sought = $state("");
// What the person has said to a question, or for whom they have kept something. Each place that shows it says so at once.
let done = $state.raw({});
const does = (id, what) => { done = { ...done, [id]: what }; };
export function doneWith(id) { const it = answering(id); return done[id] || (it && !it.why ? it.body : ""); }
export const onHome = {
  get reads() { return cards === null; },
  has: (id) => !!cards?.includes(id),
  /** What is done with stays, until the conversation has read it too. */
  shows(ids) { const were = untrack(() => cards || []).filter((id) => untrack(() => doneWith(id))); cards = ids && [...new Set([...ids, ...were])]; },
  /** Where something led last. A card that shows only some of its lines shows that one too. */
  get sought() { return sought; },
  async leadsTo(id) { sought = id; await tick(); const card = document.getElementById(`card-${id}`); card?.scrollIntoView({ block: "center" }); card?.focus({ preventScroll: true }); },
};

async function post(id, what, body) {
  const r = await fetch(`/api/v1/for-you/${encodeURIComponent(id)}/${what}`, {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ ...body, zone: -new Date().getTimezoneOffset() }),
  }).catch(() => null);
  const got = await r?.json().catch(() => null);
  loadChats(); // the number falls on the whole page
  return r?.ok ? "" : got?.error || NO_ANSWER;
}
/** What they answer waits for the line like a message, see answering(). `typed`: what they wrote of it, which stands in the box again when it is not taken. */
export const answerIt = (id, text, typed = "") => sends({ question: id, body: text, typed });
/** Returns why it did not go out, "" when it did. */
export const takeBack = (id, text = "") => post(id, "take-back", { text });

async function said(call) {
  const r = await call.catch(() => null);
  const got = await r?.json().catch(() => null);
  return r?.ok && got ? { ...got, ok: true } : { ok: false, error: got?.error || NO_ANSWER, item: got?.item };
}
/** Keeps something to look at for "project", "me" or "nobody". { ok, item, error }: with an item also when
 *  another device was faster. */
export async function keepIt(id, whom) {
  const got = await said(fetch(`/api/v1/for-you/${encodeURIComponent(id)}/keep`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ for: whom }) }));
  if (got.item) does(id, whom);
  loadChats();
  return got;
}
/** What the person has kept for themselves: { kept } or { error }. */
export const keptForMe = () => ask("/kept").then((got) => ({ ...got, ok: true }), (e) => ({ error: e.message }));
export const dropKept = async (id) => (await said(fetch(`/api/v1/kept/${encodeURIComponent(id)}`, { method: "DELETE" }))).error || "";

/** A time as somebody says it, on the clock of this device. */
export function whenWas(at, now = Date.now(), since = false) {
  const t = new Date(at), minutes = Math.round((now - t) / 60_000);
  if (!since && minutes < 1) return w.home.now;
  if (!since && minutes < 60) return w.home.minutesAgo(minutes);
  const clock = t.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const days = Math.round((new Date(now).setHours(0, 0, 0, 0) - new Date(t).setHours(0, 0, 0, 0)) / 864e5);
  return days === 0 ? clock : days === 1 ? w.home.yesterday(clock) : w.home.day(t.toLocaleDateString(lang, days < 7 ? { weekday: "long" } : { day: "numeric", month: "long" }), clock);
}

/** The same inside of a sentence: "at 10:42", "yesterday, 10:42". */
export function thenWas(at, now = Date.now()) {
  const when = whenWas(at, now, true);
  return new Date(at).toDateString() === new Date(now).toDateString() ? w.home.at(when) : when;
}

/** The questions as they stand on cards, each with its ID: those whether tickets of a project work are one (docs/adr/0052), every other one stands alone. */
export function cardsOf(questions) {
  const all = new Map();
  for (const q of questions) { const card = (q.proof && q.with) || q.id; all.set(card, [...(all.get(card) || []), q]); }
  return [...all];
}

/** A text without the signs of Markdown, for a line that has room for little. */
export function inOneLine(text, most = 260) {
  const words = (text || "").replace(/```[a-z]*|^\s*(?:#+|[-*+]|>)\s+|\*\*|`/gm, "").replace(/\s+/g, " ").trim();
  return words.length > most ? `${words.slice(0, most)} …` : words;
}
