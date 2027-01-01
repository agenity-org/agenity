// The people who use this Agenity (GET /api/v1/people), for the whole page: who I am here, who the
// others are, and how somebody comes in: "alone" when Agenity asks nobody, with a "link", or over the
// sign-in of a "company". The daemon says all of it; nothing of it is kept in this browser.
import { LINK, linkIn } from './address.js';
import { ask } from './setup.js';
import { asksWhoBy, forgetWritten, writesHere } from './written.svelte.js';

const NOBODY = { how: '', service: '', me: null, people: [], links: [], browsers: [], address: '', found: false, token: false, lets_in: false };
let all = $state.raw(NOBODY);

export const people = () => all;
/** Whether Agenity tells people apart here at all. */
export const tellsApart = () => all.how === 'link' || all.how === 'company';
/** More than one is or was here, so a name says something. */
export const several = () => all.people.length > 1;
/** Somebody was noted and has not come in, and no link lets them in now: it has ended, or they have got more since it was made than its maker could
 *  give them. Only for whoever can make another one, and never for whoever comes in by the connected service. */
export const needsLink = (one) => all.lets_in && !!one?.awaited && !one.there && !all.links.some((link) => link.for === one.id && !link.stale);
/** What a person is called by an ID of the daemon: "" is the first person. */
export const calledBy = (id) => {
  const one = all.people.find((p) => (id ? p.id === id : p.first));
  return one?.me ? 'You' : one?.shown || 'Somebody';
};

export async function loadPeople() {
  all = { ...NOBODY, ...(await ask('/people')) };
  if (all.how) writesHere(all.me);
  return all;
}
asksWhoBy(() => loadPeople().catch(() => {}));
export const forgetPeople = () => { all = NOBODY; forgetWritten(); };

/** what: one of LINK. */
export const linkFor = (code, what) => {
  const host = location.hostname, alone = host === 'localhost' || host === '[::1]' || host.startsWith('127.');
  const from = all.address && alone ? all.address : location.origin;
  return { link: `${from.replace(/\/+$/, '')}/app/#${LINK[what]}=${code}`, onlyHere: alone && !all.address };
};
/** The link with which this page was opened: { code, isNew }, or null. */
export const linkHere = () => linkIn(location.hash);
export const clearLink = () => { if (linkHere()) history.replaceState(history.state, '', location.pathname + location.search); };
