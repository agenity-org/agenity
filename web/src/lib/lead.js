// Starting an agent: the one that leads, on new work (LeadStart) and in a project of somebody else
// (WsProjects), and one more in a team (AddAgent).
import { asMessage, chatAddress, loadChats } from './chats.svelte.js';
import { EMBEDDED, hostOf, pathOf } from './git.js';
import { leadOn, loadRegister } from './register.js';
import { NO_ANSWER } from './answer.js';
import { ask } from './setup.js';
import { writer } from './written.svelte.js';

const reason = (text) => { try { return JSON.parse(text).error || text; } catch { return text; } };

/** For what the person does now: without a line it says so, and does not go on by itself when they think of something else. */
export const AT_ONCE = { waits: false };

/** `taken` numbers a name until nobody has it. */
export const free = (name, taken) => { for (let n = 1; ; n++) { const one = n === 1 ? name : `${name}-${n}`; if (!taken(one)) return one; } };

/** Who and what is there: { sessions, names, used }, used(n) says whether a team or a folder has this name. `how` as in setup.js. */
export async function there(how = undefined) {
  const [all, teams] = await Promise.all(['/sessions', '/teams'].map((path) => ask(path, 'GET', undefined, how)));
  const sessions = all.sessions || [];
  return {
    sessions,
    names: sessions.map((s) => s.name),
    used: (n) => sessions.some((s) => s.team === n || s.cwd?.endsWith('/' + n) || s.cwd?.endsWith('embedded-' + n)) || (teams.teams || []).some((t) => (t.name || t) === n),
  };
}

/** Starts it. An error can name a folder in `trust`, whose settings the person has to allow first.
    With `anyway` in it only memory is missing, and `anyway: true` starts it all the same. `said` is the ID of the goal, so that nothing begins twice. */
export const startLead = ({ goal, project, ...agent }) => start(agent, {
  goal,
  cwd: `/home/chepherd/repos/${project.account === EMBEDDED ? project.name : project.full_name}`,
  provider_id: project.account,
  clone_url: project.account === EMBEDDED ? '' : project.clone_url,
});

/** The same for one more agent, which works on the repository of the agent `beside`. */
export const startAgent = ({ roles, beside, ...agent }) => start(agent, { roles, beside });

/** How one that is there takes a message: "now", "later" when Agenity starts it again by itself, "starts" when somebody has to. */
export const takes = (s) => (s.exited || ['stopped', 'failed', 'off'].includes(s.coming_back?.state) ? 'starts' : s.coming_back?.state ? 'later' : 'now');

/** Gives a lead that is there what the person wants, as one more message. One that nobody would start again is started first.
    An error is as that of startLead. */
export async function tellLead(lead, text, { anyway = false, id } = {}) {
  if (takes(lead) === 'starts') await post(`/api/v1/sessions/${encodeURIComponent(lead.name)}/start${anyway ? '?anyway=true' : ''}`);
  await post(chatAddress(lead.name, 'messages'), asMessage(text, undefined, { id, by: writer() }));
  loadChats(); // the conversation with it can be open beside this
}

/** The agent of a team whose repository a new one gets: its lead, else one that runs. */
export const besideIn = (sessions, team) => sessions.filter((s) => s.team === team).sort((a, b) => (!!b.plan - !!a.plan) || ((b.live !== false) - (a.live !== false)))[0];

/** What is wrong with a new name, "" when nothing is. */
export function nameFault(name, taken) {
  if (!name) return 'Give it a name.';
  if (/\s/.test(name)) return `A name cannot have a space in it. Try "${name.replace(/\s+/g, '-')}".`;
  if (/[/\\]/.test(name)) return 'A name cannot have / or \\ in it.';
  return taken.includes(name) ? `The name "${name}" is taken. Choose another one.` : '';
}

async function start({ name, team, program, model, account, anyway, said }, more) {
  await post('/api/v1/sessions', JSON.stringify({
    name, team, agent: program, role: 'worker', ...more, said, anyway: anyway || undefined,
    account_id: account || '', claude_token_id: account || '',
    stat_sheet: model ? { model_tier: model } : undefined,
  }));
}

async function post(path, body) {
  const r = await fetch(path, { method: 'POST', headers: { 'content-type': 'application/json' }, body }).catch(() => { throw new Error(NO_ANSWER); });
  if (r.ok) return;
  const text = await r.text();
  let says = {};
  try { says = JSON.parse(text); } catch {}
  throw Object.assign(new Error(reason(text) || `HTTP ${r.status}`), { status: r.status, trust: says.trust || '', anyway: says.anyway === true });
}

/** Lets programs use the settings that a repository brings. */
export async function trustFolder(folder) {
  const r = await fetch('/api/v1/folders/trusted', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ folder }) }).catch(() => null);
  if (!r?.ok) throw new Error(r ? reason(await r.text()) : NO_ANSWER);
}

/** What a lead for this repository of somebody else would be: { program, model, account, project }. It says what is missing. */
export async function leadFor(address) {
  const [setup, register] = await Promise.all([ask('/setup', 'GET', undefined, AT_ONCE), loadRegister('', AT_ONCE)]);
  const best = leadOn(register), host = hostOf(address);
  if (!best?.account) throw new Error('Connect a subscription first, under More, Accounts.');
  const on = setup.git.accounts.find((a) => a.address && hostOf(a.address) === host);
  if (!on) throw new Error(`The repository of this project is at ${host}. Connect your account there first, under More, Accounts.`);
  return { ...best, project: { account: on.id, full_name: pathOf(address), clone_url: address } };
}
