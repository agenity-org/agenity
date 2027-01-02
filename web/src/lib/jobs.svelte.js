// Who does each job for this Agenity now, in one line for each (docs/adr/0095). Which jobs there are, and who does those that are built in, says the daemon
// (GET /api/v1/connectors); every other name comes from what is set up. A part that cannot be read says so in its own line, and the others stand.
import { untrack } from 'svelte';
import { boardAt, boardOf, followBoard } from './board.svelte.js';
import { accountsFor, isConnected, isOff, SIGNS } from './connectors.js';
import { lies } from './elsewhere.js';
import { codeOf, EMBEDDED } from './git.js';
import { here } from './here.svelte.js';
import { keep, known } from './kept.svelte.js';
import { onBack } from './line.svelte.js';
import { live } from './live.svelte.js';
import { project } from './project.svelte.js';
import { ask, onSetupChanged } from './setup.js';
import { isHere } from './work.svelte.js';
import { w } from '../words/index.js';

const FIRST = { setup: '/setup', rounds: '/rounds', voice: '/voice' }, SLOW = 1500; // after this the lines stand, and say what is not known yet
const OF_A_PROJECT = ['code', 'release', 'documents', 'tools', 'events']; // all else is the same for every project
const once = (names) => [...new Set(names)].join(', ');
/** What can stand for a connector where one tool at a time does a job (docs/adr/0096): nobody does it, or who was chosen was taken away. */
export const NOBODY = 'nobody', GONE = 'gone';
/** A project uses this connector: each of them does, or this one is among those that were chosen. */
export const usedIn = (c, name) => !!c.used?.every || !!c.used?.in?.includes(name);

/** To be called while a component is made. `connectors` gives the answer of the daemon, null before there is one. */
export function jobsHere(connectors) {
  const t = w.connectors, p = w.places;
  const names = $derived(project.all.filter((one) => one !== 'default')), chosen = $derived(names.includes(here.project) ? here.project : ''), one = $derived(chosen || (names.length === 1 ? names[0] : ''));
  const at = $derived(live.sessions.filter((s) => one && s.team === one && codeOf(s)).sort((a, b) => !!b.plan - !!a.plan)[0]), repo = $derived(codeOf(at)), board = $derived(boardAt(repo)), table = $derived(boardOf(board)?.value);
  const steps = $derived(repo && `/steps?repo=${encodeURIComponent(repo)}`), sources = $derived(chosen && `/sources?team=${encodeURIComponent(chosen)}`);
  const pathOf = (what) => ({ ...FIRST, steps, sources })[what];

  let is = $state.raw(Object.fromEntries(Object.entries(FIRST).map(([what, path]) => [what, known(path)?.value ?? null]))), wrong = $state.raw({}), late = $state(false);
  // Where the code of this project is. The built-in server is known by its name here, and its address says nothing to a person.
  const server = $derived((isHere(repo) && is.setup?.git.accounts.find((a) => a.id === EMBEDDED)?.name) || table?.server || '');
  const take = (what, value) => { is = { ...is, [what]: value }; wrong = { ...wrong, [what]: '' }; };
  async function read(what) {
    const path = untrack(() => pathOf(what)), asked = Date.now();
    if (!path) return;
    try { const got = await ask(path); keep(path, got, asked); if (path === pathOf(what)) take(what, got); } catch (e) { if (path === pathOf(what)) wrong = { ...wrong, [what]: e.message }; }
  }
  const all = () => ['setup', 'rounds', 'voice', 'steps', 'sources'].forEach(read);
  $effect(() => { untrack(() => Object.keys(FIRST).forEach(read)); const slow = setTimeout(() => { late = true; }, SLOW); return () => clearTimeout(slow); });
  $effect(() => onBack(all));
  $effect(() => onSetupChanged(() => read('setup')));
  $effect(() => followBoard(board));
  const begins = (what, path) => untrack(() => { take(what, known(path)?.value ?? null); read(what); });
  $effect(() => begins('steps', steps));
  $effect(() => begins('sources', sources));

  /** What is connected for a kind of service, and what stands in its way. */
  function connected(kind, those = () => true) {
    const its = connectors().connectors.filter((c) => isConnected(c, kind) && those(c)), on = its.filter((c) => !isOff(c, kind)), accounts = on.flatMap((c) => accountsFor(c, kind));
    const ended = accounts.filter((a) => a.ended).length, rest = accounts.filter((a) => a.rests && !a.ended).length;
    return { on, names: on.map((c) => c.name), n: accounts.length, off: its.length > 0 && !on.length, bad: [...on.filter((c) => c.trouble).map((c) => t.fails(c.name)), ended && p.ended(ended), rest && t.waitsFor(rest)].filter(Boolean).join(' ') };
  }

  // What does it now: '' for nothing, null while nobody knows; the number of its accounts; what is wrong with it; and the answer that it comes from.
  const DOES = {
    models() {
      const its = connected('models'), there = new Set(connectors().connectors.flatMap((c) => c.accounts.map((a) => a.id)));
      const others = (is.setup?.subscriptions.accounts ?? []).filter((a) => !there.has(a.id) && !(a.installation && its.on.some((c) => c.ready))), ended = others.filter((a) => a.ended).length;
      const found = [...its.names, ...others.map((a) => a.name)], included = connectors().included.filter((i) => i.kind === 'models').map((i) => i.name);
      return { of: 'setup', now: once(found.length ? found : included) || (is.setup ? '' : null), n: its.n + others.length, bad: [its.bad, ended && p.ended(ended)].filter(Boolean).join(' ') };
    },
    code() {
      const its = is.setup?.git.accounts, first = (a) => a.id === is.setup.git.default, ofAll = its && once(its.filter((a) => a.id !== EMBEDDED || first(a) || its.length === 1).sort((a, b) => first(b) - first(a)).map((a) => a.name)), bad = (its ?? []).filter((a) => a.trouble || a.ended).map((a) => (a.trouble ? p.silent(a.name) : p.signsIn(a.name))).join(' ');
      return chosen && server ? { of: 'setup', now: server, bad } : { of: 'setup', now: ofAll ?? null, n: its?.filter((a) => a.id !== EMBEDDED).length, bad };
    },
    place() {
      const its = is.setup?.places.all.filter((one) => one.chosen), here = (c) => c.gives.some((g) => g.kind === 'place' && its?.some((one) => one.id === g.id));
      return { of: 'setup', now: its ? once(its.map((one) => one.name)) : null, ...counted('place', here) };
    },
    checks: () => ({ of: 'rounds', now: is.rounds && (is.rounds.off ? '' : p.runsAt(is.rounds)), bad: away() }),
    tests: () => ({ of: 'rounds', now: is.rounds && p.testsAt(is.rounds), bad: is.rounds && p.testsAt(is.rounds) ? away() : '' }),
    // Its programs are parts that are chosen (docs/adr/0101), and the line says where the work goes.
    release: () => ({ off: false, ...(one ? { of: 'steps', now: !repo ? '' : is.steps && table ? p.releasesTo(is.steps, table.steps) : null } : { now: names.length ? p.eachItself : '' }) }),
    voice() {
      const its = is.voice, there = (its?.voices ?? []).filter((v) => v.at.length), called = (half) => there.find((v) => v.id === its[half].voice)?.name ?? its[half].name;
      if (!its) return { of: 'voice', now: null };
      const listens = called('listen'), speaks = called('speak');
      return { of: 'voice', now: listens && speaks && listens !== speaks ? p.twoVoices(listens, speaks) : listens || speaks || '', ...counted('voice', (c) => [its.listen, its.speak].some((half) => half.place === c.id)) };
    },
    'sign-in'() {
      const its = connectors().connectors.filter((c) => c.gives.some((g) => g.signs && g.in_use)), gate = connectors().included.filter((i) => i.kind === 'sign-in');
      return { now: once([...gate, ...its].map((c) => c.name)) || t.byLink, bad: its.filter((c) => c.trouble).map((c) => t.fails(c.name)).join(' ') };
    },
    documents() {
      if (!chosen) { const its = connected('documents'); return { ...its, now: once(its.names) || t.included.documents, off: false }; }
      const its = (is.sources?.connections ?? []).filter((c) => c.places.length);
      return { of: 'sources', now: is.sources && once([t.included.documents, ...its.map((c) => is.sources.services?.find((s) => s.id === c.service)?.name ?? lies(c))]), n: its.length };
    },
    tools() {
      const its = connected('tools', (c) => !chosen || usedIn(c, chosen)), programs = is.setup?.tools ?? [];
      return { of: 'setup', ...its, now: once(its.names.length ? its.names : programs) || (chosen && connected('tools').on.length ? t.notHere : is.setup || its.off ? '' : null) };
    },
    events() { const its = connected('events', (c) => !chosen || usedIn(c, chosen)); return { ...its, now: once(its.names) || (chosen && connected('events').on.length ? t.notHere : '') }; },
    agents() { const its = connected('agents'); return { ...its, now: once(its.names) }; },
    way() { const its = connected('way'); return { ...its, now: once(its.names) }; },
  };
  /** The accounts of those that do it now, and what is wrong with any that is connected. */
  const counted = (kind, those) => ({ n: connected(kind, those).n, bad: connected(kind).bad });
  /** A job that one tool at a time does, or a part of one that several do together: who was chosen for the project, or else for all of them. Where Agenity does it itself, nobody else means this computer. */
  function oneDoes(kind, does, { itself = false, why = '', part = '' } = {}) {
    if (itself && does[''] === NOBODY) return { now: t.itself };
    const by = does[chosen] || does[''], c = connectors().connectors.find((a) => a.id === by), gone = by === GONE || (!!by && by !== NOBODY && !c);
    return { now: gone ? t.nobody : c && !isOff(c, kind, part) ? c.name : '', off: by === NOBODY || (c ? isOff(c, kind, part) : !gone && connected(kind).off), bad: (by && by !== NOBODY && why) || (gone ? t.isGone : c?.trouble ? t.fails(c.name) : '') };
  }
  /** All parts of such a job in one line (docs/adr/0101): who does any of them, and what is wrong with any. */
  function partsDo(kind, parts) {
    const its = parts.map((part) => oneDoes(kind, part.now, { part: part.id })), does = its.filter((one) => one.now && !one.bad.includes(t.isGone));
    return { now: once((does.length ? does : its).map((one) => one.now).filter(Boolean)), off: its.some((one) => one.off), bad: once(its.map((one) => one.bad).filter(Boolean)) };
  }
  const away = () => is.rounds?.clusters?.find((c) => c.id === is.rounds.settings?.at)?.away ?? '';

  // A job that belongs to another one has no line of its own: that one brings it along.
  const lines = $derived((connectors()?.jobs ?? []).filter((one) => !one.of).map(({ id, fixed, by, now: does, parts, itself, why: says, at_start: atStart, for_all: forAll }) => {
    const name = t.jobs[id]?.[0] ?? id, sign = SIGNS[id] ?? 'plug';
    if (fixed) return { id, name, sign, fixed, set: true, now: by?.join(', ') };
    const l = { now: '', n: 0, bad: '', ...(does ? oneDoes(id, does, { itself, why: says }) : parts && partsDo(id, parts)), ...DOES[id]?.() }, why = l.now === null ? wrong[l.of] : '';
    const ofProject = (parts ?? (does ? [{ now: does }] : [])).some((part) => part.now[chosen]);
    return { id, name, sign, set: l.now !== '' || l.off, now: l.now === null ? (why ? t.unknown : '…') : l.now || (l.off ? t.allOff : ''), n: l.n, bad: why || l.bad, all: !!chosen && !OF_A_PROJECT.includes(id) && !ofProject, does, parts, itself, atStart, forAll, also: connectors().jobs.filter((one) => one.of === id) };
  }));

  return {
    get lines() { return lines; },
    /** Enough is known for the lines to stay where they stand. */
    get settled() { return late || Object.keys(FIRST).every((what) => is[what] || wrong[what]); },
    get setup() { return is.setup; },
    get rounds() { return is.rounds; },
    set rounds(now) { take('rounds', now); },
    /** The project that is chosen, '' for none, and all that there are. */
    get project() { return chosen; },
    get projects() { return names; },
    get server() { return server; },
    read, take,
  };
}
