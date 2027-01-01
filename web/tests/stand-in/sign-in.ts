// What the stand-in for the daemon says about the service with which people sign in (docs/adr/0084). Whom a service lets in and who may set one up is proven in
// internal/signin and internal/runtimehttp, and with a real service in sign-in-program.spec.ts. Here stands what a person sees of it.
import type { Call, Says } from './call';

/** Its state: `api.of.signIn` in a test. */
export const signIn = () => ({
  /** The answer of GET /sign-in/about. */
  about: { may_change: true, token_at: '/state/auth.printed', back: 'http://localhost:8083/api/v1/sign-in/callback', asked: 15, phone: 72 } as any,
  back: 'came', // the word with which the service sends the browser back
  no: '', // why a try does not even begin
  told: [] as any[], // the bodies of the calls that change something
});

/** What a trial brings, when the person is back in the first tab. */
export const cameWith = (extra: object = {}) => ({ done: true, name: 'Ada Example', mail: 'ada@example.com', mail_checked: true, groups: ['Bakers', 'Office'], renews: true, ...extra });
/** A service that people sign in with already. */
export const inUse = (extra: object = {}) => ({ service: 'Our company', connector: 'any-openid-connect', issuer: 'https://sign-in.example.com', client: 'agenity', anybody: true, renews: true, since: '2026-01-02T09:00:00Z', values: { name: 'Our company', address: 'https://sign-in.example.com', client: 'agenity' }, stands: 'as-shown', come: { push: true, at: 'http://localhost:8083/scim/v2' }, ...extra });

export function signInSays(s: any, { method, path, body }: Call): Says {
  const [, what = ''] = path.match(/^\/sign-in(?:\/(\w+))?$/) ?? [];
  if (!path.startsWith('/sign-in')) return undefined;
  const is = s.of.signIn as ReturnType<typeof signIn>, { about } = is;
  if (method === 'GET') return [what === 'about' ? about : { service: about.service ?? '' }];
  if (what === 'begin' || what === 'join') return [{ address: `/app/?signed=${is.back}` }];
  if (what === 'session') return [{ token: s.token, id: 'person-0' }];
  const { stands, ...told } = body ?? {};
  if ((what === '' || what === 'push') && stands !== about.stands) return [{ error: 'How people sign in here has changed since this page was opened. Look at it once more.' }, 409];
  is.told.push(what === 'push' ? `${method} push` : what ? { [what]: told } : method === 'DELETE' ? 'taken away' : told);
  if (what === 'push') { // the key itself is a new one each time, and so is how it stands
    const key = is.told.filter((one) => one === 'POST push').length;
    if (method === 'DELETE' && about.come.brought) about.anybody = false; // it opens the door to nobody
    about.stands = `as-shown-${is.told.length}`;
    about.come = { push: true, at: about.come.at, hint: about.come.hint, ...(method === 'POST' && { sends: true, since: '2026-01-02T09:00:00Z' }) };
    return method === 'POST' ? [{ address: about.come.at, key: `a-made-up-key-${key}` }, 201] : [{ ok: true, anybody: about.anybody }];
  }
  if (what === 'try') {
    if (is.no) return [{ error: is.no }, 400];
    about.trial = { id: 'trial-1', connector: body.connector, service: body.values.name || 'Our company', done: false };
    return [{ address: '/app/?signed=tried' }];
  }
  if (what === 'use' && typeof body.anybody !== 'boolean') return [{ error: 'Say first who may come in.' }, 400];
  if (what === '' && method === 'PUT' && is.no) return [{ error: is.no }, 500];
  if (what === 'use') { const { connector, service, renews } = about.trial; delete about.trial; Object.assign(about, inUse({ connector, service, renews, anybody: body.anybody })); }
  else if (method === 'PUT') about.anybody = body.anybody;
  else if (method === 'DELETE') for (const key of Object.keys(inUse())) delete about[key];
  for (const c of s.of.connectors.all) for (const g of c.gives) if (g.signs) g.in_use = c.id === about.connector;
  return [{ ok: true }];
}
