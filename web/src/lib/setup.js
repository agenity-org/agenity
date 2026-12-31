// The first steps of a person, and the same parts later in the settings. The daemon says what
// is there and what is missing (GET /api/v1/setup); no component keeps that for itself.
import { NO_ANSWER } from './answer.js';

export const STEPS = [
  { id: 'subscriptions', name: 'Subscriptions', why: 'Your agents work with your own subscriptions. One is enough to begin.', need: 'Connect a subscription first. Without one no agent can start.' },
  { id: 'git', name: 'Git accounts', why: 'A Git server keeps the code, the tasks and the board of your projects. You choose the project later, for each piece of work.', need: 'Connect a Git account first. Your agents keep their work there.' },
  { id: 'places', name: 'Where agents run', why: 'Your lead chooses one of these places for each agent.', need: 'Choose at least one place first.' },
  { id: 'voice', name: 'Voice', why: 'Talk with your agents, or keep typing. You can just go on, and change this later.' },
];

/** Asks the daemon. What it refuses is an error with its own words. */
export async function ask(path, method = 'GET', body = undefined) {
  const r = await fetch('/api/v1' + path, body === undefined ? { method } : { method, headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) })
    .catch(() => { throw new Error(NO_ANSWER); });
  const text = (await r.text().catch(() => '')).trim();
  let answer = null;
  try { answer = JSON.parse(text); } catch {}
  if (r.ok) return answer ?? {};
  throw Object.assign(new Error(answer?.error || (!answer && text && !text.startsWith('<') ? text : NO_ANSWER)), { status: r.status, anyway: !!answer?.anyway });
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
