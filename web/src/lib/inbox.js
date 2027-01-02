// What the page and the app for phones both know of the Inbox (docs/adr/0065, 0089): its addresses, and how a moment is said that is still to come.
import { lang } from '../words/lang.js';
import t from '../words/inbox.js';

/** The address of a list. show: open, asked or done; on: only what they want to be told of at that place, home or bell. */
export function listAt({ show = 'open', project = '', kind = '', on = '', before = '' } = {}) {
  const all = { show, project, kind, on, before };
  return `/inbox?${new URLSearchParams(Object.entries(all).filter(([, is]) => is))}`;
}
export const itemAt = (id) => `/inbox/${encodeURIComponent(id)}`;

const days = (at, now) => Math.round((new Date(at).setHours(0, 0, 0, 0) - new Date(now).setHours(0, 0, 0, 0)) / 864e5);
const clock = (at) => new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
/** A moment that is still to come, as somebody says it: today, tomorrow 12:00, Friday 08:00. A day without a clock is the whole day. */
export function whenIs(at, now = Date.now()) {
  const n = days(at, now), d = new Date(at), whole = d.getHours() === 23 && d.getMinutes() === 59;
  const day = n === 0 ? t.today : n === 1 ? t.tomorrow : d.toLocaleDateString(lang, n > 0 && n < 7 ? { weekday: 'long' } : { day: 'numeric', month: 'long' });
  return whole ? day : `${day} ${clock(at)}`;
}
/** Tomorrow morning on the clock of this device. */
export function tomorrowMorning(now = new Date()) { return new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, 8).toISOString(); }
