// What a person can do with an agent: start, start fresh, restart, stop, delete.
// The right-click menu and the Details panel both take it from here, so that they
// offer the same, ask the same and say the same.

const API = '/api/v1/sessions/';

export const isStopped = (s) => s?.coming_back?.state === 'stopped';

// atWork is an agent whose screen has just moved, as the daemon says it to the chats too (chats.go).
export const atWork = (s) => !!s && !s.exited && s.live !== false && s.idle_seconds < 6 && s.bytes_5m > 0;

// lifecycle lists what can be done with the agent now: [{ kind, label, danger?, disabled? }].
export function lifecycle(s) {
  const state = s?.coming_back?.state;
  const runs = !s?.exited && (!state || state === 'starting'); // the program of one that is still listed can have ended
  // The program of an agent from elsewhere is not in our hands, and one that is starting has to come up first.
  const off = !s || s.external || s.agent === 'external-a2a' || state === 'starting';
  const list = [
    runs ? { kind: 'restart', label: 'Restart' } : { kind: 'start', label: 'Start' },
    { kind: 'fresh', label: 'Start fresh' },
  ];
  if (runs || state === 'queued' || state === 'waiting') list.push({ kind: 'stop', label: 'Stop' });
  list.push({ kind: 'delete', label: 'Delete', danger: true });
  return off ? list.map((x) => ({ ...x, disabled: true })) : list;
}

// question is what a person is asked first: { title, text, yes, danger? }. null: nothing
// is lost, so nothing is asked.
export function question(kind, s, name = s?.name) {
  const goesOn = !s?.agent || s.agent === 'claude-code'; // the others cannot go on with a conversation
  switch (kind) {
    case 'fresh': return { title: `Start ${name} fresh?`, text: `${name} forgets this conversation and begins a new one. Its files stay.`, yes: 'Start fresh' };
    case 'delete': return {
      title: `Delete ${name}?`,
      text: `${name} goes out of the list and its conversation ends for good. ` + (s?.own_folder ? `The files it made stay in ${s.cwd}, where Agenity runs. To have them on your computer, use “Download all” under Changes first.` : 'The files it worked on stay.') + (isStopped(s) || s?.exited ? '' : ' To go on later, use Stop instead.'),
      yes: 'Delete', danger: true,
    };
    case 'restart': return goesOn ? null : { title: `Restart ${name}?`, text: `${name} cannot go on with its conversation, it begins a new one. Its files stay.`, yes: 'Restart' };
    case 'stop': return goesOn ? null : { title: `Stop ${name}?`, text: `${name} cannot go on with its conversation. When you start it again, it begins a new one. Its files stay.`, yes: 'Stop' };
    default: return null;
  }
}

const calls = { start: ['POST', '/start'], restart: ['POST', '/restart'], fresh: ['POST', '/start-fresh'], stop: ['POST', '/stop'], delete: ['DELETE', ''] };

// sentence makes a sentence of what the daemon says.
export const sentence = (text) => text && text[0].toUpperCase() + text.slice(1) + (/[.!?…]$/.test(text) ? '' : '.');

// callAgent does it. '' when it worked, else what went wrong, in words for the person. When only
// memory is missing and nobody would be ended for it, `ask` gets the question for AskFirst; after a
// yes the caller comes again with `anyway`.
export async function callAgent(name, kind, { anyway = false, ask, called = name } = {}) {
  const [method, path] = calls[kind];
  try {
    const r = await fetch(API + encodeURIComponent(name) + path + (anyway ? '?anyway=true' : ''), { method });
    if (r.ok) return '';
    const e = await r.json().catch(() => ({}));
    if (e.anyway && ask) {
      ask({ title: `Start ${called} anyway?`, text: sentence(e.error), yes: 'Start it anyway' });
      return `${called} has not started.`;
    }
    return sentence(e.error) || `This did not work (${r.status}). Try again.`;
  } catch {
    return 'No connection to Agenity. Try again.';
  }
}

export const doing = (kind, name) => ({ start: `Starting ${name} …`, restart: `Restarting ${name} …`, fresh: `Starting ${name} fresh …`, stop: `Stopping ${name} …`, delete: `Deleting ${name} …` })[kind];
export const done = (kind, name) => ({ start: `${name} is started.`, restart: `${name} is restarted.`, fresh: `${name} begins anew.`, stop: `${name} is stopped.`, delete: `${name} is deleted.` })[kind];

// keyboardTo gives the keyboard to the terminal of an agent that is about to start, when
// a pane shows it. The pane keeps it over the new run, so a person can write on.
export function keyboardTo(name) {
  document.querySelector(`.term-pane[data-agent="${CSS.escape(name)}"] .xterm-helper-textarea`)?.focus();
}
