// The people who use this Agenity (GET /api/v1/people), for the whole page: who I am here, who the
// others are, and how somebody comes in: "alone" when Agenity asks nobody, with a "link", or over the
// sign-in of a "company". The daemon says all of it; nothing of it is kept in this browser.
import { ask } from './setup.js';

const NOBODY = { how: '', me: null, people: [], links: [], browsers: [], address: '', found: false, token: false };
let all = $state.raw(NOBODY);

export const people = () => all;
/** Whether Agenity tells people apart here at all. */
export const tellsApart = () => all.how === 'link' || all.how === 'company';
/** More than one is or was here, so a name says something. */
export const several = () => all.people.length > 1;
/** What a person is called by an ID of the daemon: "" is the first person. */
export const calledBy = (id) => {
  const one = all.people.find((p) => (id ? p.id === id : p.first));
  return one?.me ? 'You' : one?.shown || 'Somebody';
};

export async function loadPeople() {
  all = { ...NOBODY, ...(await ask('/people')) };
  return all;
}
export const forgetPeople = () => { all = NOBODY; };

/** The end of the address of a link: whether it is for somebody new, or for one more browser of a person. */
const NEW = 'come-in', MINE = 'sign-in';
export const linkFor = (code, isNew) => {
  const host = location.hostname, alone = host === 'localhost' || host === '[::1]' || host.startsWith('127.');
  const from = all.address && alone ? all.address : location.origin;
  return { link: `${from.replace(/\/+$/, '')}/app/#${isNew ? NEW : MINE}=${code}`, onlyHere: alone && !all.address };
};
/** The link with which this page was opened: { code, isNew }, or null. */
export function linkHere() {
  const [, what, code] = location.hash.match(/^#(come-in|sign-in)=([\w-]+)$/) ?? [];
  return code ? { code, isNew: what === NEW } : null;
}
export const clearLink = () => { if (linkHere()) history.replaceState(history.state, '', location.pathname + location.search); };
