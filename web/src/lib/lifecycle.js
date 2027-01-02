// What a person can do with an agent: start, start fresh, restart, stop, delete.
// The right-click menu and the Details panel both take it from here, so that they
// offer the same, ask the same and say the same.

import w from '../words/works.js';

const API = '/api/v1/sessions/';

export const isStopped = (s) => s?.coming_back?.state === 'stopped';

// atWork is an agent whose screen has just moved, as the daemon says it to the chats too (chats.go): not one whose model
// is refused, which only prints that.
export const atWork = (s) => !!s && !s.exited && s.live !== false && !s.halt && s.idle_seconds < 6 && s.bytes_5m > 0;

// lifecycle lists what can be done with the agent now: [{ kind, label, danger?, disabled? }].
export function lifecycle(s) {
  const state = s?.coming_back?.state;
  const runs = !s?.exited && (!state || state === 'starting'); // the program of one that is still listed can have ended
  // The program of an agent from elsewhere is not in our hands, and one that is starting has to come up first.
  const off = !s || s.external || s.agent === 'external-a2a' || state === 'starting';
  const list = [
    runs ? { kind: 'restart', label: w.does.restart } : { kind: 'start', label: w.does.start },
    { kind: 'fresh', label: w.does.fresh },
  ];
  if (runs || state === 'queued' || state === 'waiting') list.push({ kind: 'stop', label: w.does.stop });
  list.push({ kind: 'delete', label: w.does.delete, danger: true });
  return off ? list.map((x) => ({ ...x, disabled: true })) : list;
}

// question is what a person is asked first: { title, text, yes, danger? }. null: nothing
// is lost, so nothing is asked.
export function question(kind, s, name = s?.name) {
  const goesOn = !s?.agent || s.agent === 'claude-code'; // the others cannot go on with a conversation
  // One in a container of its own gets a new container, and its folder goes along (internal/runtime/keeps_work.go).
  const files = s?.coming_back?.without || (s?.where ? w.files.goAlong : w.files.stay);
  switch (kind) {
    case 'fresh': return w.asks.fresh(name, files);
    case 'delete': return { ...w.asks.delete(name, kept(s), isStopped(s) || s?.exited), danger: true };
    case 'restart': case 'stop': return goesOn ? null : w.asks[kind](name, files);
    default: return null;
  }
}

// kept is what stays of an agent that somebody deletes.
function kept(s) {
  if (s?.where) return w.kept.there;
  return s?.own_folder ? w.kept.folder(s.cwd) : w.kept.files;
}

const calls = { start: ['POST', '/start'], restart: ['POST', '/restart'], fresh: ['POST', '/start-fresh'], stop: ['POST', '/stop'], delete: ['DELETE', ''] };

// sentence makes a sentence of what the daemon says.
export const sentence = (text) => text && text[0].toUpperCase() + text.slice(1) + (/[.!?…]$/.test(text) ? '' : '.');

// callAgent does it. '' when it worked, else what went wrong, in words for the person. When only
// memory is missing and nobody would be ended for it, something of the agent lies nowhere else, or it could read
// what no agent may, `ask` gets the question for AskFirst; after a yes the caller comes again with the `anyway` of
// the question. What it is says the daemon: a yes to one of them is none to the others.
export async function callAgent(name, kind, { anyway = false, ask, called = name } = {}) {
  const [method, path] = calls[kind];
  try {
    const r = await fetch(API + encodeURIComponent(name) + path + (anyway ? `?anyway=${anyway}` : ''), { method });
    if (r.ok) return '';
    const e = await r.json().catch(() => ({}));
    if (e.anyway && ask) {
      ask({ ...w.asks.anyway[kind](called), text: sentence(e.error), danger: kind === 'delete', anyway: e.anyway });
      return w.notDone[kind](called);
    }
    return sentence(e.error) || w.didNot(r.status);
  } catch {
    return w.noLine;
  }
}

export const doing = (kind, name) => w.doing[kind]?.(name);
export const done = (kind, name) => w.done[kind]?.(name);

// keyboardTo gives the keyboard to the terminal of an agent that is about to start, when
// a pane shows it. The pane keeps it over the new run, so a person can write on.
export function keyboardTo(name) {
  document.querySelector(`.term-pane[data-agent="${CSS.escape(name)}"] .xterm-helper-textarea`)?.focus();
}
