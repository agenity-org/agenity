// The first steps of a person, and the same parts later in the settings. The daemon says what
// is there and what is missing (GET /api/v1/setup); no component keeps that for itself.
import { NO_ANSWER } from './answer.js';
import w from '../words/setup.js';

export const STEPS = ['subscriptions', 'git', 'places', 'voice'].map((id) => ({ id, ...w.steps[id] }));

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
  switch (step) {
    case 'subscriptions': return w.some(setup.subscriptions.accounts.map((a) => (a.label && !a.installation && a.label !== a.name ? `${a.name} (${a.label})` : a.name)));
    case 'git': return w.some(setup.git.accounts.map((a) => a.name));
    case 'places': return w.some(setup.places.all.filter((p) => p.chosen).map((p) => p.name));
    default: {
      const { listen, speak } = setup.voice, name = (h) => (h.state === 'off' ? '' : h.name || w.browser);
      return [...new Set([name(listen), name(speak)])].filter(Boolean).join(', ') || w.off;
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
