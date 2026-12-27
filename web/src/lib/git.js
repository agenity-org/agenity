// The Git accounts of a person and the repositories that they see.
import { ask } from './setup.js';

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

export const EMBEDDED = 'embedded'; // the ID of the built-in Git server as an account
const bare = (address) => address.toLowerCase().replace(/^https?:\/\/([^/@]*@)?/, '').replace(/(\.git)?\/*$/, '');
export const sameAddress = (a, b) => bare(a) === bare(b);
/** Whether two choices are the same repository on the same account. */
export const sameProject = (a, b) => !!a && !!b && a.account === b.account
  && (a.account === EMBEDDED ? a.name === b.name : sameAddress(a.clone_url, b.clone_url));
