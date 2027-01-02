// What the page My accounts makes of the answers of the daemon: one row for each account of the person who looks (GET /api/v1/connectors, /claude-accounts
// and /vault). It knows kinds of service and no name of any: those come from the connectors.
import { hostOf, oneAt, signsThere } from './connectors.js';
import { EMBEDDED } from './git.js';
import { ask as call } from './setup.js';
import { SIGN_INS, signInOf } from './signIn.js';

export const SUBS = '/claude-accounts', KEYS = '/vault';
/** What the installation brings is set by whoever runs it. It is no account of a person, and stands with its service on the page Connectors. */
export const isBrought = (id) => id.startsWith('installation:');
/** A source of models at an address that a person has added (OwnModels in internal/runtime/setup.go). */
export const isOwn = (key) => key.provider.startsWith('own-');
const capital = (text = '') => text.replace(/^./, (c) => c.toUpperCase());

/** A subscription as its maker calls it: the maker and the plan. */
export const planOf = (sub) => (sub.sign_in || sub.maker ? capital(sub.plan) : [signInOf('').maker, capital(sub.plan)].filter(Boolean).join(' '));

/** For what an account is good, in the order of the kinds: what of its connector works with it. */
function kindsOf(c, a, order) {
  if (a.kept === 'git') return ['code', ...given(c, a, order).filter((kind) => kind !== 'code')];
  return a.kept === 'documents' ? ['documents'] : given(c, a, order);
}
const given = (c, a, order) => order.filter((kind) => c.gives.some((g) => g.kind === kind && !g.each && !g.signs && (g.ask ? g.ask === a.ask : a.kept !== 'git')));

/** What is wrong with it, as a word of w.accounts.wrong, '' when all is well. */
function wrongOf(c, a, sub) {
  if (sub?.ended) return sub.maker && !sub.sign_in ? 'key' : 'ended';
  if (sub?.barred) return 'barred';
  if (a?.ended) return 'ended';
  if (a?.wants?.length) return 'wants';
  if (a?.rests) return 'rests';
  return c?.trouble ? 'down' : '';
}

/** How full it is, of the week. Are the five hours nearly used up before that, nobody works on it now, so they are what one wants to know. */
export function fullOf(sub) {
  const { five_hours: five, week } = sub ?? {};
  const of = five && (!week || (five.used >= 95 && five.used > week.used)) ? 'hours' : 'week', is = of === 'week' ? week : five;
  return is ? { used: is.used, of, fresh: is.reset } : null;
}

/** The rows, by kind: { kinds, name, service, c, ask, a, sub, key, wrong, full, works, n }. all: the connectors, subs and keys the other two answers. */
export function rowsOf(all, { accounts: subs = [], owners = {} }, keys) {
  const rows = new Map(), mine = subs.filter((s) => !owners[s.id] && !isBrought(s.id));
  for (const c of all.connectors) for (const a of c.accounts) {
    if (!a.mine || isBrought(a.id) || a.id === EMBEDDED || rows.has(a.id)) continue;
    const sub = mine.find((s) => s.id === a.id), name = a.name || c.asks?.find((one) => one.id === a.ask)?.name || c.name;
    const host = a.kept === 'git' ? hostOf(a.more ?? '') : a.at;
    const service = sub ? planOf(sub) || c.name : [c.name, host && !name.includes(host) && host].filter(Boolean).join(', ');
    rows.set(a.id, { id: a.id, kinds: kindsOf(c, a, all.kinds), name, service, c, a, sub, key: a.kept === 'key' ? keys.find((k) => k.id === a.id) : undefined, ask: c.asks?.find((one) => one.id === a.ask) });
  }
  // Of a subscription and of a key the connectors do not know all: one at an address of the person's own, one for a program.
  for (const sub of mine) if (!rows.has(sub.id)) rows.set(sub.id, { id: sub.id, kinds: ['models'], name: sub.label || sub.email, service: planOf(sub), sub });
  for (const key of keys) {
    if (rows.has(key.id) || key.owner || owners[key.id] || isBrought(key.id)) continue;
    rows.set(key.id, { id: key.id, kinds: [isOwn(key) ? 'models' : 'tools'], name: key.label || key.provider_label || key.provider, service: key.provider_label || key.provider, key });
  }
  return [...rows.values()].map((r) => ({
    ...r, kinds: r.kinds.length ? r.kinds : ['tools'], service: r.service === r.name ? '' : r.service, wrong: wrongOf(r.c, r.a, r.sub), full: fullOf(r.sub), works: r.sub?.agents ?? [], n: r.sub?.agents?.length ?? r.a?.works ?? 0,
  }));
}

/** Who may not change this Agenity connects no account that holds for everybody: one sign-in there, or a key that all agents use. */
const notTheirs = (c, ask, change) => !change && ((!!ask.for_all && signsThere(c, ask)) || !!ask.agents_use);
/** The ways in which this person can connect an account of it for that kind of service: 'documents', 'git', or what it asks for. */
export function waysOf(c, kind, change) {
  const gives = c.gives.filter((g) => g.kind === kind && !g.signs);
  if (!gives.length) return [];
  if (gives.some((g) => g.each)) return ['documents'];
  if (kind === 'code') return ['git'];
  return (c.asks ?? []).filter((a) => !a.signs_in && (!a.implied || signsThere(c, a)) && (a.with !== 'program' || SIGN_INS[a.id]) && gives.some((g) => !g.ask || g.ask === a.id)
    && !notTheirs(c, a, change) && !c.accounts.some((one) => one.ask === a.id && one.mine && one.kept === 'there'));
}
/** A job that one service does for all here, such as the safe for secrets: who does it is chosen on the page Connectors, and the account is given there. */
const chosenThere = (all, kind) => all.jobs.some((job) => job.id === kind && (job.now || job.parts));
/** The kinds for which a person can have an account here. */
export const kindsToAdd = (all) => (all.may_account ? all.kinds.filter((kind) => kind === 'models' || !chosenThere(all, kind) && all.connectors.some((c) => waysOf(c, kind, all.may_change).length)) : []);

/** An account goes. Whoever asks says first what ends with it. */
export const takesAway = (a) => call(a.kept === 'program' ? `${SUBS}/${encodeURIComponent(a.id)}` : `${KEYS}/${encodeURIComponent(a.id)}`, 'DELETE');
/** What goes with a row: of a source at an address of one's own the source too. */
export const removes = ({ id, a, sub, key }) => (key && isOwn(key) ? call(`/setup/models/${encodeURIComponent(key.provider)}`, 'DELETE') : takesAway(a ?? { id, kept: sub && (sub.sign_in || !sub.maker) ? 'program' : 'key' }));
/** They say yes to where the connector goes now. Has it moved on meanwhile, the account goes on resting. */
export const saysYes = (c, a) => call(oneAt(c.id, 'account'), 'POST', { ask: a.ask, account: a.id, to: a.rests });

// Whoever goes to a service from this page to sign in comes back to it. The daemon leads the browser to the page Connectors, which asks here first.
const AWAY = 'my-accounts';
/** part: what was open. had: the accounts that there were. */
export function goesAway(part, had) { try { if (part) sessionStorage.setItem(AWAY, JSON.stringify({ part, had })); else sessionStorage.removeItem(AWAY); } catch { /* then one comes back to Connectors */ } }
/** { part, had } for a browser that is back from a service, else null. */
export function backFrom() {
  const asked = new URL(location.href).searchParams;
  if (!['there', 'git', 'source'].some((name) => asked.has(name))) return null;
  try { return JSON.parse(sessionStorage.getItem(AWAY)); } catch { return null; }
}
