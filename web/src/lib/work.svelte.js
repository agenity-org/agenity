// Where in Agenity a person finds what a link of an agent leads to. The built-in Git server has an
// address that only Agenity and its agents reach. So a link there opens the same thing here: a file
// under Changes, a ticket on the Board.
import { gitHere } from './chats.svelte.js';

let sessions = $state.raw([]);
/** The page says here who there is, as GET /api/v1/sessions has them. */
export const theseAreHere = (all) => { sessions = all; };

let wish = $state.raw(null);
/** What the person wants to see and no view shows yet: what workAt() gave. */
export const wanted = () => wish;
export const want = (work) => { wish = work; };

// "localhost" is the same server, however the agent writes it.
const plain = (address) => { try { const u = new URL(address); if (u.hostname === 'localhost') u.hostname = '127.0.0.1'; return u; } catch { return null; } };
const named = (path) => path.split('/').filter(Boolean).map((part) => { try { return decodeURIComponent(part); } catch { return part; } });

/** Whether an address is at the built-in Git server, which only Agenity and its agents reach. */
export const isHere = (address) => { const at = plain(address), git = plain(gitHere()); return !!at && at.origin === git?.origin; };

/** Whether a person can open an address from where they are. One that means "this computer" means the computer of Agenity here. */
export const canOpen = (address) => /^https?:\/\//.test(address || '') && !isHere(address) && !/^https?:\/\/(localhost|127\.|\[::1\])/.test(address);

/** The repository of this agent when it is at the built-in Git server, else "". */
export function repoHere(agent) {
  const repo = sessions.find((s) => s.name === agent)?.repo_url, git = plain(gitHere());
  return repo && git && plain(repo)?.origin === git.origin ? repo : '';
}

/**
 * What a link of an agent leads to: { agent, repo, name } with files, the paths that it can mean,
 * the likeliest first, or with ticket. It is null when there is nothing to open, and undefined for a
 * link to anywhere else.
 */
export function workAt(to, by) {
  const of = sessions.find((s) => s.name === by);
  if (!/^([a-z][a-z\d+.-]*:|[/\\#?])/i.test(to)) { // the path of a file in the agent's own folder
    const path = named(to.split(/[?#]/)[0]).filter((part) => part !== '.').join('/');
    return of?.repo_url && path ? { agent: by, repo: of.repo_url, name: path, files: [path] } : null;
  }
  const at = plain(to), git = plain(gitHere());
  if (!at || !git || at.origin !== git.origin) return undefined;
  const [owner, project = '', what, how, ...rest] = named(at.pathname), repo = `${git.origin}/${owner}/${project.replace(/\.git$/, '')}`;
  const there = sessions.filter((s) => plain(s.repo_url)?.href === plain(repo).href && !s.exited);
  const who = there.find((s) => s.name === by) || there.find((s) => s.plan) || there.find((s) => s.live !== false) || there[0];
  if (!who) return null;
  const work = { agent: who.name, repo: who.repo_url, name: project.replace(/\.git$/, '') };
  if (!what) return { ...work, files: [] };
  if (what === 'issues' && /^\d+$/.test(how)) return { ...work, name: `#${how}`, ticket: Number(how) };
  // .../src/branch/<branch>/<path>, and a branch can have a "/" in its name.
  if (['src', 'raw', 'media', 'blame'].includes(what) && ['branch', 'commit', 'tag'].includes(how) && rest.length > 1) {
    return { ...work, name: rest.at(-1), files: rest.slice(1).map((_, i) => rest.slice(i + 1).join('/')) };
  }
  return null;
}
