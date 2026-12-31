// What projects ask each other, as the daemon says it (GET /api/v1/asks, docs/adr/0054).
import { followed } from './followed.svelte.js';

const asks = followed();
/** Of one project, or of all of them (''). */
export const asksAt = (project = '') => `/api/v1/asks${project ? `?project=${encodeURIComponent(project)}` : ''}`;
export const asksOf = asks.of, followAsks = asks.follow, askAsks = asks.again;
