// The first page (GET /api/v1/home, docs/adr/0031): how the projects stand, what waits for the person
// and what is new. And what the person does there: an answer, and a decision that they take back.
import { NO_ANSWER } from "./answer.js";
import { loadChats, onNews } from "./chats.svelte.js";
import { lang, w } from "../words/index.js";

const API = "/api/v1/home";
const REST = 3000; // an agent at work is news many times a second

/** The projects are the teams in which somebody works, the ones with a lead first. */
export function projectsOf(sessions) {
  const by = new Map();
  for (const s of sessions) if (s.team && s.team !== "skill-check" && s.role !== "shepherd") by.set(s.team, (by.get(s.team) || 0) + (s.plan ? 100 : 1));
  return [...by].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([name]) => name);
}

const watches = new Set();
/** There is news of the tickets of some project. */
export function ticketNews() { for (const soon of watches) soon(); }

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
    const then = at, of = new URLSearchParams({ ...(project === null ? {} : { project }), ...(then ? { at: new Date(then).toISOString() } : {}) });
    const r = await fetch(of.size ? `${API}?${of}` : API).catch(() => null);
    const got = await r?.json().catch(() => null);
    asks = false;
    if (ended) return;
    if (r?.ok && got) tells(got, "", false, then); else tells(null, got?.error || NO_ANSWER, r?.status === 404, then);
    // What was new stays so while the person is here. It is a visit only when they see the page.
    if (!ended && r?.ok && !then && document.visibilityState === "visible" && Date.now() - visited > 60_000) {
      visited = Date.now();
      fetch(`${API}/visit`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ project: got.all ? null : got.name }) }).catch(() => {});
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
    goTo(moment) { if (moment !== at) { at = moment; load(); } },
    end() { ended = true; clearTimeout(timer); quiet(); watches.delete(soon); document.removeEventListener("visibilitychange", seen); },
  };
}

async function post(id, what, body) {
  const r = await fetch(`/api/v1/for-you/${encodeURIComponent(id)}/${what}`, {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ ...body, zone: -new Date().getTimezoneOffset() }),
  }).catch(() => null);
  const got = await r?.json().catch(() => null);
  loadChats(); // the number falls on the whole page
  return r?.ok ? "" : got?.error || NO_ANSWER;
}
/** Both return why it did not go out, "" when it did. */
export const answerIt = (id, text) => post(id, "answer", { text });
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
  loadChats();
  return got;
}
/** What the person has kept for themselves: { kept, folder } or { error }. */
export const keptForMe = () => said(fetch("/api/v1/kept"));
export const dropKept = async (id) => (await said(fetch(`/api/v1/kept/${encodeURIComponent(id)}`, { method: "DELETE" }))).error || "";

/** A time as somebody says it, on the clock of this device. */
export function whenWas(at, now = Date.now()) {
  const t = new Date(at), minutes = Math.round((now - t) / 60_000);
  if (minutes < 1) return w.home.now;
  if (minutes < 60) return w.home.minutesAgo(minutes);
  const clock = t.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const days = Math.round((new Date(now).setHours(0, 0, 0, 0) - new Date(t).setHours(0, 0, 0, 0)) / 864e5);
  return days === 0 ? clock : days === 1 ? w.home.yesterday(clock) : w.home.day(t.toLocaleDateString(lang, days < 7 ? { weekday: "long" } : { day: "numeric", month: "long" }), clock);
}

/** A text without the signs of Markdown, for a line that has room for little. */
export function inOneLine(text, most = 260) {
  const words = (text || "").replace(/```[a-z]*|^\s*(?:#+|[-*+]|>)\s+|\*\*|`/gm, "").replace(/\s+/g, " ").trim();
  return words.length > most ? `${words.slice(0, most)} …` : words;
}
