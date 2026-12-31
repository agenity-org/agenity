// The Git accounts of a person and the repositories that they see.
import { ask, stepOfAddress } from './setup.js';
import { isHere } from './work.svelte.js';

/** The server of an address, as a person knows it. */
export function hostOf(address) {
  try { return new URL(address).host; } catch { return address; }
}
/** The owner and the name of a repository, out of its address. */
export function pathOf(address) {
  try { return decodeURIComponent(new URL(address).pathname).replace(/^\/+|\/+$|\.git\/*$/g, ''); } catch { return address; }
}

/** The repositories that an account sees. */
export async function repositoriesOf(account) {
  const { orgs } = await ask('/discovery/?token-id=' + encodeURIComponent(account.id));
  return (orgs || []).flatMap((o) => o.repos || [])
    .map((r) => ({ account: account.id, on: account.name, full_name: r.full_name, name: r.full_name.split('/').at(-1), clone_url: r.clone_url }));
}

/**
 * Leaves for a Git server of the installation, where the person signs in and agrees. It sends
 * them back to this part of the page, with one word in the address (howItWas).
 */
export async function signInAt(server) {
  const { address } = await ask('/git-accounts/sign-in', 'POST', { server, from: stepOfAddress() === 'git' ? 'setup' : 'settings' });
  location.assign(address);
}
const HOW = {
  connected: 'You signed in, and your account is connected.',
  refused: 'You did not agree there, so nothing is connected.',
  again: 'This sign-in was too old, or it did not begin in this browser. Nothing is connected. Try it once more.',
  failed: 'The sign-in did not work, and nothing is connected. Try it once more. If it stays so, connect with a token.',
};
/** How a sign-in was from which the person comes back: { good, words }, else null. It says it once. */
export function howItWas() {
  const url = new URL(location.href), how = url.searchParams.get('git');
  if (!Object.hasOwn(HOW, how ?? '')) return null;
  url.searchParams.delete('git');
  history.replaceState(history.state, '', url);
  return { good: how === 'connected', words: HOW[how] };
}

export const EMBEDDED = 'embedded'; // the ID of the built-in Git server as an account
const bare = (address) => address.toLowerCase().replace(/^https?:\/\/([^/@]*@)?/, '').replace(/(\.git)?\/*$/, '');
export const sameAddress = (a, b) => bare(a) === bare(b);
/** The repository at this address as a choice: on the account that they worked with there last (recent), else on one of that server,
    their own one first. null when no account of theirs is there. */
export function choiceOf(address, recent, accounts) {
  const before = recent.find((p) => sameAddress(p.clone_url, address));
  if (before) return { ...before };
  const full_name = pathOf(address), owner = full_name.split('/')[0].toLowerCase();
  const there = isHere(address) ? accounts.filter((a) => a.id === EMBEDDED) : accounts.filter((a) => a.address && hostOf(a.address) === hostOf(address));
  const on = there.find((a) => a.login?.toLowerCase() === owner) || there[0];
  return on ? { account: on.id, on: on.name, full_name, name: full_name.split('/').at(-1), clone_url: address } : null;
}
/** The agents that work on this repository already, on whatever account they reach it. A repository of the built-in Git server that
    was made for its lead has only a name here. */
export const agentsOn = (project, sessions) => (!project || project.create ? [] : sessions.filter((s) => {
  const at = s.repo_url || s.github_url;
  if (!at || s.external || ['next', 'before'].includes(s.shift)) return false; // one that takes over, or has given over, is not asked for more
  return project.account === EMBEDDED && isHere(at) ? pathOf(at).split('/').at(-1) === project.name : !!project.clone_url && sameAddress(at, project.clone_url);
}));
/** Whether two choices are the same repository on the same account. */
export const sameProject = (a, b) => !!a && !!b && a.account === b.account
  && (a.account === EMBEDDED ? a.name === b.name : sameAddress(a.clone_url, b.clone_url));
