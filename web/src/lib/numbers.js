// The numbers of the work (GET /api/v1/progress, docs/adr/0066): what the page and the phone app both know of them. The daemon counts.

/** Since when a person can look: their last visit, today, the last seven days. */
export const SPANS = ['visit', 'today', 'week'];
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;

/** The address of the numbers of a project, null for all of them. `at`: of an earlier moment. */
export const numbersAt = (project, at = 0) => `/progress?${[['zone', zone], ...(project === null ? [] : [['project', project]]), ...(at ? [['at', new Date(at).toISOString()]] : [])].map(([k, v]) => `${k}=${encodeURIComponent(v)}`).join('&')}`;

/** How the end of a project is meant: good, late (after its plan, by more than is usual) or bad (there is none at this pace). */
export const toneOf = (end) => (end.is === 'grows' ? 'bad' : end.is === 'done' ? 'good' : end.is !== 'date' || !end.plan ? '' : end.days <= 0 ? 'good' : end.leaves ? 'late' : '');
