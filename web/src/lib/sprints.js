// The sprints of a project as the daemon counts them (internal/ledger/sprint.go, docs/adr/0035). They come with the course
// and are only looked up here.
import { ask } from './setup.js';

export function unpackSprints(s) {
  if (!s) return null;
  const all = (s.all ?? []).map((one) => ({ promised: [], added: [], back: [], goal: 0, change: 0, held: '', ...one, from: +new Date(one.from), until: +new Date(one.until), held_for: (one.held_for ?? 0) * 1000 }));
  return { off: !!s.off, hours: s.hours, zone: s.zone ?? '', fits: s.fits ?? 0, all };
}

/** The one that runs, and those that were over at a moment, the last one first. `at` 0 is now: of an earlier moment nobody says how far the one was that ran then. */
export const runs = (sprints, at) => (at ? undefined : sprints?.all.find((s) => !s.over));
export const ended = (sprints, at) => (sprints?.all ?? []).filter((s) => s.over && (!at || s.until <= at)).reverse();

const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
/** Says how the person wants them: `hours` 0 is without. They end by the clock of this device. */
export const wants = (team, hours) => ask(`/teams/${encodeURIComponent(team)}/flow`, 'POST', hours ? { hours, zone } : { off: true });
