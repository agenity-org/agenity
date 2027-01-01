// A project that runs already comes along with what is known about it (docs/adr/0056): its files on the way to the daemon, and
// the draft that comes back.
import { NO_ANSWER } from './answer.js';
import { AT_ONCE } from './lead.js';
import { ask } from './setup.js';

export const MOST_MB = 24; // together, as the daemon takes them

/** What names the repository of a choice, see ProjectPicker. */
const whose = (p) => new URLSearchParams({ account: p.account || '', name: p.name || '', address: p.clone_url || '' });

/** { id, public, arrival, work, here }: whether others can read the repository (null: nobody could find out), the draft, what happens to it now, and what
    lies on this computer. */
export const look = (p, here = false) => ask(`/arrivals?${here ? 'here=1&' : ''}${whose(p)}`, 'GET', undefined, AT_ONCE);
/** { arrival, work }. An error with `held` says that the words could hold a secret. */
export const change = (id, body) => ask(`/arrivals/${id}`, 'PATCH', body);
export const readOn = (id) => ask(`/arrivals/${id}/sort`, 'POST', {});
/** Takes what stood ticked on the page. `keep`: the draft stays, for this person alone. */
export const begin = (id, seen, keep) => ask(`/arrivals/${id}/begin`, 'POST', { seen, keep });
export const forget = (id) => ask(`/arrivals/${id}`, 'DELETE');
export const fileOf = (id, n) => ask(`/arrivals/${id}/files/${n}`, 'GET', undefined, AT_ONCE);
/** Lines that are held back, as pieces: those below each other are one, { from, to }. 0 is the name of the file, and no line. */
export const pieces = (lines) => lines.reduce((all, n) => {
  const last = all.at(-1);
  if (last && last.to === n - 1 && last.from > 0) last.to = n; else all.push({ from: n, to: n });
  return all;
}, []);
/** One of these pieces. The page keeps it nowhere. */
export async function heldPiece(id, file, { from, to }) {
  const r = await fetch(`/api/v1/arrivals/${id}/files/${file}/held/${from}?to=${to}`, { cache: 'no-store' }).catch(() => null);
  const says = await r?.json().catch(() => null);
  if (!r?.ok) throw new Error(says?.error || NO_ANSWER);
  return says;
}
export const alongOf = (p) => `/api/v1/arrivals/along?${whose(p)}`;

/** Sends the files. They come back sorted, a little later. */
export async function bring(project, files, here = []) {
  const form = new FormData();
  form.append('about', JSON.stringify(files.map((f) => ({ name: f.name, changed: new Date(f.file.lastModified || Date.now()).toISOString(), everywhere: !!f.everywhere }))));
  for (const f of files) form.append('files', f.file, f.name.split('/').at(-1));
  for (const program of here) form.append('here', program);
  const r = await fetch(`/api/v1/arrivals?${whose(project)}`, { method: 'POST', body: form }).catch(() => null);
  const says = await r?.json().catch(() => null);
  if (!r?.ok) throw Object.assign(new Error(says?.error || NO_ANSWER), { status: r?.status });
  return says;
}

// ─── What the person gives ───────────────────────────────────────

const NOT_NOTES = /(^|\/)(\.git|node_modules|vendor|dist|build|target|__pycache__|\.venv|\.next)\//;
const SECRET = /(^|\/)(\.env(\.[^/]*)?|\.netrc|\.npmrc|\.pgpass|auth\.json|credentials?(\.[^/]*)?|kubeconfig|id_(rsa|ed25519|ecdsa)[^/]*|[^/]*\.(pem|key|p12|pfx|kdbx|jks))$|(^|\/)\.(ssh|gnupg|aws|kube)\//i;

/** What of these comes along: { files, stays }. `stays` are names that can hold a sign-in: such a file never leaves the computer. */
export function sift(all) {
  const files = [], stays = [];
  for (const f of all) {
    if (NOT_NOTES.test(f.name)) continue;
    if (SECRET.test(f.name)) stays.push(f.name);
    else files.push({ ...f, everywhere: /(^|\/)\.(claude\/CLAUDE|codex\/AGENTS|config\/opencode\/AGENTS)\.md$/.test(f.name) });
  }
  return { files, stays };
}

/** The files of a field, with their folders. */
export const ofField = (list) => [...list].map((file) => ({ name: file.webkitRelativePath || file.name, file }));

/** The files of a drop, also of the folders in it. */
export async function ofDrop(data) {
  const entries = [...(data.items || [])].map((i) => i.webkitGetAsEntry?.()).filter(Boolean); // now: after the first await they are gone
  if (!entries.length) return ofField(data.files);
  const all = [];
  const walk = async (entry, at) => {
    const name = at + entry.name;
    if (NOT_NOTES.test(name + '/')) return;
    if (entry.isFile) { all.push({ name, file: await new Promise((yes, no) => entry.file(yes, no)) }); return; }
    const reader = entry.createReader();
    for (;;) { // it gives a hundred at once
      const some = await new Promise((yes, no) => reader.readEntries(yes, no));
      if (!some.length) return;
      for (const one of some) await walk(one, name + '/');
    }
  };
  for (const e of entries) await walk(e, '');
  return all;
}

// ─── What comes back ─────────────────────────────────────────────

/** The groups as they stand on the page. */
export const GROUPS = ['next', 'task', 'waits', 'rule', 'always', 'decided', 'refused', 'fact', 'stood', 'done', 'order'];

/** What the repository has already is only counted: nothing happens with it. */
export const stands = (t) => t.why === 'there' && !t.ticket;
/** The things that stand on the page. After a beginning these are the new ones. */
export const shown = (arrival) => arrival.things.filter((t) => (!arrival.begun || t.new) && !stands(t));
/** Those of them that go somewhere with the next "Begin". */
export const goes = (arrival) => shown(arrival).filter((t) => t.take && !t.became && t.way);

/** What will happen when the person begins: { tickets, pull, inside, yours }. */
export function willMake(arrival) {
  const all = goes(arrival), n = (way) => all.filter((t) => t.way === way).length;
  return { tickets: all.filter((t) => t.way === 'ticket' && !t.ticket).length, pull: n('pull'), inside: n('inside'), yours: n('person') };
}
