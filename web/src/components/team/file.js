// A file of the daemon, read with the sign-in of the page.
import { w } from '../../words/index.js';

/** { blob, cut } or { trouble } with the words of the daemon. */
export async function fileOf(path) {
  const r = await fetch(`/api/v1${path}`).catch(() => null);
  const blob = r?.ok ? await r.blob().catch(() => null) : null;
  return blob ? { blob, cut: r.headers.get('X-Agenity-Cut') === 'true' } : { trouble: (await r?.json().catch(() => null))?.error ?? w.setup.noAnswer ?? w.frame.noAnswer };
}
/** Gives it to the person under this name. */
export function give(blob, name) {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob); a.download = name; a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
}
export async function take(path, name) { const got = await fileOf(path); if (got.blob) give(got.blob, name); return got; }
