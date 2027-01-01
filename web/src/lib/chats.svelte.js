// The conversations of the person with their agents (GET /api/v1/chats), kept up to date for the
// whole page: the Chat shows them, its tab says how much is new, and the conversation aloud
// reads from them.
import { w } from "../words/index.js";
import { inFront } from "./here.svelte.js";

const API = "/api/v1/chats";
export const chatAddress = (name, what) => `${API}/${encodeURIComponent(name)}/${what}`;
/** What is sent with a message: the words, how many minutes this clock is ahead of UTC, the IDs of the questions that it answers, null when nobody has said it, and what the person has in front of them.
 *  `more`: its own ID, who writes it, and what they had in front of them then. */
export const asMessage = (body, answers, more = {}) => JSON.stringify({ body, answers, zone: -new Date().getTimezoneOffset(), place: inFront(), ...more });

// How much stands in the Inbox (docs/adr/0065), as the daemon has counted it: { open, asked, home, bell, kinds, projects, newest }.
const NONE = { open: 0, asked: 0, home: 0, bell: 0, kinds: {}, projects: {} };
let all = $state.raw(null), git = $state(''), talks = $state(0), counts = $state.raw(NONE);
/** One for each agent, the newest first. null before the first answer. */
export const chats = () => all;
export const inbox = () => counts;
/** How much waits for the person. It is the one red number: on the page, the phone and the icon. */
export const forYou = () => counts.open;
export const unread = () => (all || []).reduce((n, c) => n + c.unread, 0);
export const chatOf = (name) => (all || []).find((c) => c.name === name);
/** The agent stands still until whoever looks at the page signs in again or pays. Of several people it is the one who has connected the subscription, so only
 * the daemon can say it (`needs`, internal/runtimehttp/needs.go). */
export const needsYou = (s) => !!chatOf(s?.name)?.needs;
export const oneNeedsYou = () => (all || []).some((c) => c.needs);
/** The address of the built-in Git server, "" where nobody has used it. Only Agenity and its agents reach it. */
export const gitHere = () => git;

/** When the person began the last conversation aloud, on whatever device: a number that the daemon gives. */
export const talksSince = () => talks;

/** A line of the program itself in a chat: who works on, what Agenity has passed on, and what was for somebody else. */
export const ofTheProgram = (m) => ["shift", "passed", "theirs"].includes(m.kind);

/** What the agent of a chat is called: by its name, or by what it is where nobody gave it one. */
export const titleOf = (c) => w.home.agent(c?.name || "", c?.lead);
const unnamed = (c) => titleOf(c) !== (c?.name || "");
/** The same where several projects have a lead, and nothing beside it says of which one this is. */
export const wholeTitle = (c) => (unnamed(c) && w.home.called(c.team) === c.team && all?.some((o) => unnamed(o) && o.team !== c.team) ? w.frame.leadOf(c.team) : titleOf(c));
/** What an agent is called wherever a person reads of it, so that it has one name on all pages (home.js of the words). `whole`: nothing beside it says of which project
 *  it is. What the others write to it, @lead-2, stands under "About". */
export const calledOf = (name, whole = false) => (whole ? wholeTitle : titleOf)(chatOf(name) ?? { name });
/** Agenity itself: the agent above all projects (docs/adr/0019), where it runs or is about to. */
export const itself = () => (all || []).find((c) => c.itself && c.state !== "off");
/** The same also when it cannot answer now. */
export const itselfAlways = () => (all || []).find((c) => c.itself);
/** On what it runs, for a person: its program, its model and the subscription. */
export const runsOn = (c) => [c.program, c.model, c.account && `on ${c.account}`].filter(Boolean).join(" · ");
/** The model of whatever the daemon says one of, as a person reads it: "Opus 5.6". The names are made there (internal/register, NameOf), and an ID is
    never shown in the place of one. */
export const modelOf = (s) => s?.model_name || "";
/** By project: the one with the newest message first, and in it the lead does, then whoever wrote last. */
export function byProject(list) {
  const teams = new Map();
  for (const c of list || []) if (!c.itself) teams.set(c.team, [...(teams.get(c.team) || []), c]);
  return [...teams].map(([team, of]) => ({ team, of: of.sort((a, b) => (b.lead ? 1 : 0) - (a.lead ? 1 : 0)) }));
}
/** The page opens the chat with this agent, or the work that a link leads to (work.svelte.js), whatever view is in front. The dashboard sets them.
 *  turnsTo: the conversation that is in front, if one is, becomes the one with this agent. Nobody goes elsewhere for it. */
export const page = { showsChat: (_name) => {}, showsWork: (_work) => {}, showsRoom: (_project, _ticket) => {}, turnsTo: (name) => choose(name) };
/** The same where no project stands beside it. */
export const fullTitle = (c) => (c.lead ? (c.team ? `the lead of ${c.team}` : "your lead") : c.name);

/** The person has signed out: the next one in this browser can be somebody else. */
export const forgetChats = () => { all = null; git = ''; talks = 0; counts = NONE; };

const heard = new Set(), hasty = new Set();
/** Calls it whenever something may be new. Returns what ends that. soon: before the list is read. */
export function onNews(call, { soon = false } = {}) {
  const who = soon ? hasty : heard;
  who.add(call);
  return () => who.delete(call);
}

let asks = false, again = false, last = 0;
const REST = 600; // an agent at work is news many times a second

/** Reads the list. What comes in while it reads leads to one more reading. */
export async function loadChats() {
  for (const call of hasty) call();
  if (asks) { again = true; return; }
  asks = true;
  try {
    do {
      again = false;
      const wait = last + REST - Date.now();
      if (wait > 0) await new Promise((go) => setTimeout(go, wait));
      last = Date.now();
      const r = await fetch(API).catch(() => null);
      const got = r?.ok ? await r.json().catch(() => null) : null;
      if (got?.chats) { all = got.chats; git = got.git || ''; talks = got.talks || 0; counts = got.inbox ?? NONE; }
      for (const call of heard) call();
    } while (again);
  } finally { asks = false; }
}

/** Keeps the list up to date until the returned function is called, also when the stream of the
 *  events broke, which says otherwise that something is new. */
export function watchChats() {
  loadChats();
  const poll = setInterval(loadChats, 15000);
  return () => clearInterval(poll);
}

// The one that is open in this browser.
const OPEN = "ws-chat";
let open = $state((() => { try { return localStorage.getItem(OPEN) || ""; } catch { return ""; } })());
export const openChat = () => open;
// A phone shows either the list or one of them, and stays there when it loads the page again.
let shows = $state((() => { try { return sessionStorage.getItem(OPEN) === "1"; } catch { return false; } })());
export const showsOne = () => shows;
/** Opens the one with this agent. Without a name a phone goes back to the list. */
export function choose(name = "") {
  looked = "";
  if (name) open = name;
  shows = !!name;
  try { if (name) localStorage.setItem(OPEN, name); sessionStorage.setItem(OPEN, name ? "1" : ""); } catch {}
}
// The agent whose page lies open: what one says at the bottom is for it. Whoever closes the page speaks with the same one as before, unless they wrote to it.
let looked = $state("");
/** Says that the page of this agent lies open, until the returned function is called. */
export function looksAt(name) {
  looked = name;
  return () => { if (looked === name) looked = ""; };
}
// The project with which the conversation went last. A reload is no way to another one.
const WITH = "ws-chat-with";
let empty = ""; // the project in which nobody is, once the conversation has left the one of another project for it
const NOBODY = " ";
let withIt = (() => { try { return localStorage.getItem(WITH) || ""; } catch { return ""; } })();
/** The page is about this project now, "" for none or all of them. A conversation that stands beside it and is with somebody of another
 *  project becomes the one with the lead of this one: who writes "stop that" there means what they see. Where nobody is in it, that is Agenity itself, or nobody. One with Agenity itself stays, and so does
 *  one that the person opens while the page is about this project. What they began to write waits where they wrote it. */
export function goesWith(project) {
  if (!all || project === withIt) return;
  const now = stands(), its = project && byProject(all).find((p) => p.team === project)?.of[0];
  if (project && !its) {
    if (empty !== project && now && !now.itself) open = itself()?.name || NOBODY;
    empty = project;
    return;
  }
  empty = "";
  withIt = project;
  try { localStorage.setItem(WITH, project); } catch {}
  if (!its || now?.itself || now?.team === project) return;
  open = its.name;
  try { localStorage.setItem(OPEN, open); } catch {}
}
/** The one that a page shows which has room for it: the last one, else Agenity itself, else a lead. null while there is nobody to speak with. */
export const nowTalking = () => (looked && chatOf(looked)) || stands();
function stands() {
  const list = all || [], above = list.find((c) => c.itself);
  if (open === NOBODY) return null;
  return list.find((c) => c.name === open) || (above && above.state !== "off" && above) || byProject(list)[0]?.of[0] || above || null;
}

// One message that the person wants to see: with whom it is, and its ID. The frame opens the conversation,
// which goes to the message and says that it did.
let sought = $state.raw({ name: "", id: "" });
export const soughtMessage = () => sought;
export function goToMessage(name, id) { sought = { name, id }; page.showsChat(name); }
export function messageFound() { sought = { name: "", id: "" }; }
