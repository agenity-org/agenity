// The files that an agent shows (docs/adr/0031), as ws/WsPreview.svelte takes them.
import { looksLike } from '../../lib/preview.js';

const MOST = 10 << 20, SMALL = 2 << 20; // bytes: of one that can be looked at, and of one that is loaded without a tap

/** Each with its number as its ID, and whether it can be looked at. */
export const lyingOf = (files) => (files || []).map((f, n) => ({ id: String(n), path: f.name, size: f.size, shows: !!looksLike(f.name) && f.size <= MOST }));
/** The one that stands there small, undefined when there is none. */
export const smallOf = (lying) => lying.find((f) => f.shows && f.size <= SMALL);
