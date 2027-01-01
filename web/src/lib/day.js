// What a person calls a day, the same in every conversation: today, yesterday, or its name.
import { w } from '../words/index.js';

export function dayOf(at) {
  const then = new Date(at), days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(then).setHours(0, 0, 0, 0)) / 864e5);
  return days === 0 ? w.chat.today : days === 1 ? w.chat.yesterday : then.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' });
}
