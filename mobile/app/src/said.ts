// How Home says a time and a long text. As the page (web/src/lib/home.svelte.js), which only a page can read.
import t from '../../../web/src/words/home.js';
import { clock, daysAgo } from './when';

/** A time as somebody says it, on the clock of this phone. */
export function whenWas(at: string, now = Date.now()) {
  const then = new Date(at), minutes = Math.round((now - +then) / 60_000);
  if (minutes < 1) return t.now;
  if (minutes < 60) return t.minutesAgo(minutes);
  const days = daysAgo(then) - daysAgo(new Date(now)), hour = clock(at);
  return days === 0 ? hour : days === 1 ? t.yesterday(hour) : t.day(then.toLocaleDateString([], days < 7 ? { weekday: 'long' } : { day: 'numeric', month: 'long' }), hour);
}
/** A text without the signs of Markdown, for a line that has room for little. */
export function inOneLine(text: string, most = 260) {
  const words = (text || '').replace(/```[a-z]*|^\s*(?:#+|[-*+]|>)\s+|\*\*|`/gm, '').replace(/\s+/g, ' ').trim();
  return words.length > most ? `${words.slice(0, most)} …` : words;
}
