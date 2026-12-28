// Starting the agent that leads: on new work (LeadStart) and in a project of somebody else (WsProjects).
import { EMBEDDED, hostOf, pathOf } from './git.js';
import { leadOn, loadRegister } from './register.js';
import { NO_ANSWER } from './answer.js';
import { ask } from './setup.js';

const reason = (text) => { try { return JSON.parse(text).error || text; } catch { return text; } };

/** `taken` numbers a name until nobody has it. */
export const free = (name, taken) => { for (let n = 1; ; n++) { const one = n === 1 ? name : `${name}-${n}`; if (!taken(one)) return one; } };

/** Who and what is there: { names, used }, used(n) says whether a team or a folder has this name. */
export async function there() {
  const [all, teams] = await Promise.all([ask('/sessions'), ask('/teams')]);
  const sessions = all.sessions || [];
  return {
    names: sessions.map((s) => s.name),
    used: (n) => sessions.some((s) => s.team === n || s.cwd?.endsWith('/' + n) || s.cwd?.endsWith('embedded-' + n)) || (teams.teams || []).some((t) => (t.name || t) === n),
  };
}

/** Starts it. An error can name a folder in `trust`, whose settings the person has to allow first. */
export async function startLead({ name, team, goal, project, program, model, account }) {
  const r = await fetch('/api/v1/sessions', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({
      name, team, goal, agent: program, role: 'worker',
      cwd: `/home/chepherd/repos/${project.account === EMBEDDED ? project.name : project.full_name}`,
      provider_id: project.account,
      clone_url: project.account === EMBEDDED ? '' : project.clone_url,
      account_id: account || '', claude_token_id: account || '',
      stat_sheet: model ? { model_tier: model } : undefined,
    }),
  }).catch(() => { throw new Error(NO_ANSWER); });
  if (r.ok) return;
  const text = await r.text();
  let trust = '';
  try { trust = JSON.parse(text).trust || ''; } catch {}
  throw Object.assign(new Error(reason(text) || `HTTP ${r.status}`), { trust });
}

/** Lets programs use the settings that a repository brings. */
export async function trustFolder(folder) {
  const r = await fetch('/api/v1/folders/trusted', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ folder }) }).catch(() => null);
  if (!r?.ok) throw new Error(r ? reason(await r.text()) : NO_ANSWER);
}

/** What a lead for this repository of somebody else would be: { program, model, account, project }. It says what is missing. */
export async function leadFor(address) {
  const [setup, register] = await Promise.all([ask('/setup'), loadRegister()]);
  const best = leadOn(register), host = hostOf(address);
  if (!best?.account) throw new Error('Connect a subscription first, under “Accounts & Providers” in the settings.');
  const on = setup.git.accounts.find((a) => a.address && hostOf(a.address) === host);
  if (!on) throw new Error(`The repository of this project is at ${host}. Connect your account there first, under “Accounts & Providers” in the settings.`);
  return { ...best, project: { account: on.id, full_name: pathOf(address), clone_url: address } };
}
