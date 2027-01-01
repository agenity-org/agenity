// What the stand-in for the daemon says when a person says something at the step “Second reader” of a ticket (docs/adr/0085). What comes of it stands on the sheet and on the
// board, which a test changes itself in `then`. Asked before everything else: see call.ts.
import type { Call, Says } from './call';

/** Its state: `api.of.reader` in a test. */
export const reader = () => ({
  told: [] as any[], // the bodies of the calls, with their path
  no: '', // why it is not taken
  then: (_body: any) => {},
});

export function readerSays(s: any, { method, path, body }: Call): Says {
  if (method !== 'POST' || !['/kanban/second-reader', '/kanban/read'].includes(path)) return undefined;
  const is = s.of.reader as ReturnType<typeof reader>, told = { path, ...body };
  is.told.push(told);
  if (is.no) return [{ error: is.no }, 409];
  is.then(told);
  return [{ ok: true }];
}
