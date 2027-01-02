// When and for how long, as the clock of the person shows it.
import f from '../words/frame.js';
import { lang } from '../words/lang.js';
import team from '../words/team.js';
const DAY = 86_400_000;

/** "14:02", and with the day where it is not of today. */
export function clockOf(at, now = Date.now()) {
  const when = new Date(at);
  if (!at || Number.isNaN(+when)) return '';
  const today = when.toDateString() === new Date(now).toDateString();
  return when.toLocaleString([], { ...(today ? {} : { day: 'numeric', month: 'short', ...(Math.abs(now - when) > 300 * DAY && { year: 'numeric' }) }), hour: '2-digit', minute: '2-digit' });
}
/** "18 minutes", from seconds. */
export function forTime(seconds) {
  const m = Math.round(Math.max(0, seconds) / 60);
  return m < 60 ? f.minutes(m) : m < 1440 ? f.hours(Math.round(m / 60)) : f.days(Math.round(m / 1440));
}
const short = new Intl.NumberFormat(lang, { notation: 'compact', maximumFractionDigits: 1 });
/** "1.2M" */
export const shortly = (n) => short.format(n ?? 0);
/** From when on, for a list that says 'day', 'week' or 'month'. The day begins at midnight. */
export const sinceOf = (what, now = Date.now()) => (what === 'day' ? new Date(new Date(now).setHours(0, 0, 0, 0)) : what === 'week' ? new Date(now - 7 * DAY) : what === 'month' ? new Date(now - 30 * DAY) : null);
/** Words of the daemon at the beginning of a line. */
export const begins = (words) => (words ? words[0].toUpperCase() + words.slice(1) : '');
/** What starts one that comes by itself: "Every day at 08:00", and whose times these are where the clock here shows another one. */
export function startOf(one, now = new Date()) {
  const zone = one.when?.zone || 'UTC', shown = (timeZone) => now.toLocaleString('en', { timeZone, dateStyle: 'short', timeStyle: 'short' });
  const said = begins(one.starts);
  return one.when?.clock && shown(zone) !== shown() ? team.auto.elsewhere(said, zone.split('/').pop().replaceAll('_', ' ')) : said;
}
