// What the stand-in for the daemon says of documents that lie elsewhere (docs/adr/0050, 0086, 0097), as internal/runtimehttp/sources.go does.
export type Place = { id: string; title: string; project?: string; url?: string; whole?: boolean; new?: boolean; state?: string; goes?: number; of?: number; files: number; unread: number };
export type Connection = { id: string; kind: string; at?: string; account: string; service?: string; sites?: boolean; state?: string; until?: string; read?: string; reads?: boolean; places: Place[]; beside?: Place[] };

const step = (back: string, sites: string) => [{ does: 'Make a new application at the Cabinet.' }, { does: 'Let it come back to this address:', code: back }, { does: `Allow it ${sites}.` }];
/** The connector of a made-up place at which each person signs in for what is theirs, as GET /api/v1/connectors gives it. */
export const CABINET = {
  id: 'cabinet', name: 'Cabinet', about: 'The documents in your Cabinet, and those on its sites.', page: 'https://cabinet.example.com', sign: true, origin: 'built-in', accounts: [], asks: null, talks: ['cabinet.example.com'], does: [],
  gives: [{ kind: 'documents', id: 'cabinet-own', name: 'Cabinet', about: 'Folders of your own.', form: 'cabinet', each: true, on: true }, { kind: 'documents', id: 'cabinet-shared', name: 'Cabinet and its sites', about: 'Folders of your own, and libraries of sites.', form: 'cabinet', each: true, on: true }],
};

export const sources = () => ({
  registration: { client: '11111111-2222-3333-4444-555555555555', tenant: 'bakery.example', all: false, carried: false, back: 'http://localhost:9090/api/v1/sources/callback', browser: true, may: true },
  connections: [] as Connection[],
  services: [] as { id: string; connector: string; name: string; account: boolean }[], // that a connector brings
  on: {} as Record<string, boolean>, // what of the Cabinet is switched on
  rests: false, // several people are here, and the agents are not kept apart
  contained: true,
  drives: { '': [{ id: 'own', title: 'Cabinet', own: true }] } as Record<string, { id: string; title: string; own?: boolean }[]>, // by the address of a site
  folders: {} as Record<string, { id: string; title: string; url?: string; holds: number }[]>, // by library/folder
  address: 'https://login.example.com/authorize', // where one signs in
  code: { id: 'c1', code: 'KTR4 9QXZ', at: 'https://login.example.com/device', ends: '2027-01-06T09:27:00Z', how: '' },
  kept: true, // the sign-in can be destroyed
  refuses: {} as Record<string, [number, Record<string, unknown>]>, // by "METHOD path", behind /sources
  asked: [] as { what: string; body: any }[], // what changes something
});
export type Sources = ReturnType<typeof sources>;

const none = [{ error: 'You have no such connection.' }, 404] as [unknown, number];
/** The answer to a question behind /api/v1/sources, with its status. */
export function sourcesSay(s: Sources, method: string, path: string, query: URLSearchParams, body: any): [unknown, number] {
  const what = `${method} ${path}`;
  if (method !== 'GET') s.asked.push({ what, body });
  if (s.refuses[what]) return [s.refuses[what][1], s.refuses[what][0]];
  const all = { project: query.get('team') ? 'example/shop' : '', signs: [{
    kind: 'cabinet', name: 'Cabinet', registers: true, registration: s.registration, gives: CABINET.gives.map((g) => ({ id: g.id, name: g.name, on: s.on[g.id] ?? true, sites: g.id === 'cabinet-shared' })),
    page: { permissions: 'https://cabinet.example.com/allowed', registers: 'https://cabinet.example.com/applications', client: { name: 'Application ID' }, tenant: { name: 'House ID', why: 'Empty: people of every house.' }, some: step(s.registration.back, 'Sites.Opened'), all: step(s.registration.back, 'Sites.All') },
  }], connections: query.get('team') ? s.connections : s.connections.map((c) => ({ ...c, places: [], beside: [...c.places, ...(c.beside ?? [])].length ? [...c.places, ...(c.beside ?? [])] : undefined })), services: s.services, rests: s.rests, contained: s.contained };
  if (path === '') return [all, 200];
  if (what === 'PUT /registration') { Object.assign(s.registration, { client: body.client, tenant: body.tenant, all: body.all }); return [all, 200]; }
  if (what === 'POST /sign-in') return [{ address: s.address }, 200];
  if (what === 'POST /services') {
    const its = s.services.find((one) => one.id === body.service)!;
    s.connections.push({ id: 'given', kind: 'connector', service: its.id, account: its.name, places: [] });
    return [{ id: 'given' }, 200];
  }
  if (what === 'POST /code') return [{ ...s.code, how: '' }, 200];
  if (path === '/code') return query.get('id') === s.code.id ? [s.code, 200] : none;
  const [, id, part = '', place = '', answers = ''] = path.split('/'), c = s.connections.find((c) => c.id === id);
  if (!c) return none;
  if (what === `DELETE /${id}`) {
    s.connections = s.connections.filter((o) => o !== c);
    const its = [...c.places, ...(c.beside ?? [])];
    return [{ documents: its.reduce((n, p) => n + p.files, 0), folders: its.length, key: s.kept }, 200];
  }
  if (part === 'drives' && c.service) return [{ drives: [{ id: c.id, title: c.account }] }, 200];
  if (part === 'drives') { const its = s.drives[query.get('site') ?? '']; return its ? [{ drives: its }, 200] : [{ error: 'It did not work.', state: 'gone' }, 502]; }
  if (part === 'folders') return [{ folders: s.folders[`${query.get('drive')}/${query.get('in')}`] ?? [] }, 200];
  if (part === 'read') { c.reads = true; return [{}, 200]; }
  if (part !== 'places') return none;
  if (method === 'POST' && !place) { c.places.push({ id: `p${c.places.length + 1}`, title: body.title, url: body.url, new: true, files: 0, unread: 0 }); return [{}, 200]; }
  const p = [...c.places, ...(c.beside ?? [])].find((p) => p.id === place);
  if (!p) return none;
  if (answers) { p.state = undefined; p.new = true; return [{}, 200]; }
  c.places = c.places.filter((o) => o !== p);
  c.beside = c.beside?.filter((o) => o !== p);
  return [{ documents: p.files }, 200];
}
