// The first steps of a person, and the same parts later in the settings. The daemon says what
// is there and what is missing (GET /api/v1/setup); no component keeps that for itself.
import { NO_ANSWER } from './answer.js';
import { keep, known } from './kept.svelte.js';
import { isCut, lineBack } from './line.svelte.js';

export const STEPS = [
  { id: 'subscriptions', name: 'Subscriptions', why: 'Your agents work with your own subscriptions. One is enough to begin.', need: 'Connect a subscription first. Without one no agent can start.' },
  { id: 'git', name: 'Git accounts', why: 'A Git server keeps the code, the tasks and the board of your projects. You choose the project later, for each piece of work.', need: 'Connect a Git account first. Your agents keep their work there.' },
  { id: 'places', name: 'Where agents run', why: 'Your lead chooses one of these places for each agent.', need: 'Choose at least one place first.' },
  { id: 'voice', name: 'Voice', why: 'Talk with your agents, or keep typing. You can just go on, and change this later.' },
];

const late = new Map(); // by address: what waits for the line
const isMoment = (path) => /[?&]at=/.test(path); // a hand that draws through the past asks for many of them, and nobody comes back to one
/** Asks the daemon. What it refuses is an error with its own words. While there is no line a question gets what the page knows of it, or it waits until
 *  the line is back: the page says above everything that there is none. Something that the person does fails at once, also a question on the way to it (`waits`: false). */
export async function ask(path, method = 'GET', body = undefined, { waits = method === 'GET' } = {}) {
  const r = await fetch('/api/v1' + path, body === undefined ? { method } : { method, headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) }).catch(() => null);
  const text = (await r?.text().catch(() => ''))?.trim() ?? '';
  let answer = null;
  try { answer = JSON.parse(text); } catch {}
  if (r?.ok) {
    if (method === 'GET' && answer && !isMoment(path)) keep(path, answer);
    return answer ?? {};
  }
  if (waits && !answer && (!r || r.status >= 502) && await isCut()) {
    const was = known(path);
    if (was) return was.value;
    if (!late.has(path)) late.set(path, lineBack().then(() => { late.delete(path); return ask(path); }));
    return late.get(path);
  }
  throw Object.assign(new Error(answer?.error || (!answer && text && !text.startsWith('<') ? text : NO_ANSWER)), { status: r?.status });
}

/** What a step that is done holds, in one line. */
export function holds(setup, step) {
  const some = (names) => (names.length > 3 ? `${names.slice(0, 2).join(', ')} and ${names.length - 2} more` : names.join(', '));
  switch (step) {
    case 'subscriptions': return some(setup.subscriptions.accounts.map((a) => (a.label && !a.installation && a.label !== a.name ? `${a.name} (${a.label})` : a.name)));
    case 'git': return some(setup.git.accounts.map((a) => a.name));
    case 'places': return some(setup.places.all.filter((p) => p.chosen).map((p) => p.name));
    default: {
      const { listen, speak } = setup.voice, name = (h) => (h.state === 'off' ? '' : h.name || 'Your browser');
      return [...new Set([name(listen), name(speak)])].filter(Boolean).join(', ') || 'Off';
    }
  }
}

/** The step that the address names, so that a reload stays there. */
export function stepOfAddress() {
  const step = new URL(location.href).searchParams.get('setup');
  return STEPS.some((s) => s.id === step) ? step : '';
}
export function toAddress(step, how = 'replaceState') {
  const url = new URL(location.href);
  if ((url.searchParams.get('setup') ?? '') === step) return;
  if (step) url.searchParams.set('setup', step);
  else url.searchParams.delete('setup');
  history[how](history.state, '', url);
}

// Something of the setup changed in the settings: what is open beside them reads it again.
const CHANGED = 'agenity-setup';
export const setupChanged = () => window.dispatchEvent(new CustomEvent(CHANGED));
export function onSetupChanged(then) {
  window.addEventListener(CHANGED, then);
  return () => window.removeEventListener(CHANGED, then);
}
