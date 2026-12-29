// Times as one says them.
const day = (t: Date) => new Date(t).setHours(0, 0, 0, 0);
export const daysAgo = (t: Date) => Math.round((day(new Date()) - day(t)) / 864e5);
export const clock = (at: string) => new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
export function dayOf(at: string) {
  const t = new Date(at), n = daysAgo(t);
  return n === 0 ? 'Today' : n === 1 ? 'Yesterday' : t.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' });
}
/** Short, for a list. */
export function when(at: string) {
  const t = new Date(at), n = daysAgo(t);
  return n === 0 ? clock(at) : n === 1 ? 'Yesterday' : n < 7 ? t.toLocaleDateString([], { weekday: 'short' }) : t.toLocaleDateString([], { day: 'numeric', month: 'short' });
}
