// The way in by a sign-in service (docs/adr/0084). The daemon decides all of it. The page goes to the address that it names, and when the browser comes
// back, it reads one word out of its own address and takes the session, once. No code and no token is ever in an address here.
import { ask } from './setup.js';

const FROM = 'agenity-signed-from', HEARS = 'agenity-sign-in';

/** What people call the service with which one signs in here, '' where there is none. */
export const serviceHere = () => ask('/sign-in', 'GET', undefined, { waits: false }).then((is) => is.service ?? '', () => '');

/** Goes there in this tab, and comes back to where one is. what: 'begin', or 'join' for somebody who is signed in here already. */
export async function goesThere(what = 'begin') {
  const { address } = await ask(`/sign-in/${what}`, 'POST', {});
  try { sessionStorage.setItem(FROM, location.hash); } catch {}
  location.assign(address);
}

/** The word with which the browser has come back, '' when it has not. The address is then the one from which it went. */
export function cameBack() {
  const url = new URL(location.href), word = url.searchParams.get('signed');
  if (word === null) return '';
  url.searchParams.delete('signed');
  try { url.hash ||= sessionStorage.getItem(FROM) ?? ''; sessionStorage.removeItem(FROM); } catch {}
  history.replaceState(history.state, '', url);
  return word;
}

/** The session of whoever has come back. */
export const takesSession = async () => (await ask('/sign-in/session', 'POST', {})).token;

/** The tab in which somebody tried a service tells the one that opened it that it is back. */
export function tellsBack() { const all = new BroadcastChannel(HEARS); all.postMessage('back'); all.close(); }
/** Calls it then, and whenever somebody looks at this tab again. Returns what ends that. */
export function onBackHere(call) {
  const all = new BroadcastChannel(HEARS), looks = () => { if (!document.hidden) call(); };
  all.onmessage = () => call();
  window.addEventListener('focus', looks);
  document.addEventListener('visibilitychange', looks);
  return () => { all.close(); window.removeEventListener('focus', looks); document.removeEventListener('visibilitychange', looks); };
}
