// What the stand-in for the daemon says about users, groups, roles and what is given to whom (docs/adr/0076). Who may see and change what, and that the
// last owner stays, is proven in the daemon (internal/rights, internal/runtimehttp): here it only answers as that does.
import type { Call, Says } from './call';

const IN = ['project.see', 'history.read', 'project.comment', 'work.order', 'project.change', 'people.change'], HERE = ['machine.use', 'installation.change', 'project.open', 'users.change'];
const NEEDS: Record<string, string[]> = { 'history.read': IN.slice(0, 1), 'project.comment': IN.slice(0, 2), 'work.order': IN.slice(0, 3), 'project.change': IN.slice(0, 1), 'people.change': IN.slice(0, 1) };
type Role = { id: string; name: string; can: string[]; built_in?: boolean; by?: string };
export type Grant = { id: string; kind: 'person' | 'mail' | 'group'; who: string; role: string; scope: 'project' | 'all'; project?: string; until?: string; since: string; by?: string };
const SHIPPED: Role[] = [{ id: 'owns', name: 'Owner', can: IN, built_in: true }, { id: 'orders', name: 'Builder', can: IN.slice(0, 4), built_in: true }, { id: 'looks', name: 'Viewer', can: IN.slice(0, 3), built_in: true }];

/** Its state: `api.of.users` in a test. */
export const users = () => ({
  can: null as string[] | null, // what whoever looks may do in this Agenity; null: all of it for the first person, nothing for anybody else
  projects: null as Record<string, string[]> | null, // the projects that they see, with what they may do there; null: as the list of the projects says it
  roles: [...SHIPPED], grants: [] as Grant[],
  groups: [] as { id: string; name: string; source: 'here' | 'sign-in'; members: string[] }[],
  elsewhere: {} as Record<string, number>,
  devices: {} as Record<string, object[]>,
  made: 0,
  told: [] as any[], // every change, as the page sent it: [method, path, body]
  no: '', // why the next change is not taken
  closed: '', // why nothing can be read
});

export function usersSays(s: any, { method, path, query, body }: Call): Says {
  const is = s.of.users as ReturnType<typeof users>, all = s.people ?? { how: 'alone', people: [] }, now = new Date().toISOString();
  const [, one, does] = path.match(/^\/people\/([^/]+)\/(block|back)$/) ?? [], [, mine] = (method === 'PATCH' && path.match(/^\/people\/(?!me$)([^/]+)$/)) || [];
  if (!path.startsWith('/access') && !(method === 'POST' && path === '/people') && !does && !mine) return undefined;
  const projects = is.projects ?? Object.fromEntries(Object.entries(s.rights ?? {}).map(([name, has]: [string, any]) => [name, has.can]));
  // What somebody has given to a group does not count for themselves.
  const given = is.grants.map((g) => ({ ...g, ...(g.kind === 'group' && g.by && g.by === all.me?.shown && is.groups.some((x) => x.id === g.who && x.members.includes(all.me.id)) && { not_for: all.me.id }) }));
  const first = !all.me || all.me.first, member = (id: string) => ({ person: id, since: now });

  if (method === 'GET' && is.closed) return [{ error: is.closed }, 500];
  if (path === '/access') return [{
    can: is.can ?? (first ? [...IN, ...HERE] : []), now, elsewhere: is.elsewhere,
    projects: Object.entries(projects).map(([name, can]) => ({ name, can })).sort((a, b) => a.name.localeCompare(b.name)),
    permissions: [...IN, ...HERE].map((id) => ({ id, ...(HERE.includes(id) && { here: true }), needs: NEEDS[id] ?? [] })),
    roles: is.roles.map((role) => ({ ...role, has: is.grants.filter((g) => g.role === role.id).length })),
    groups: is.groups.map((g) => ({ ...g, members: g.members.map(member), count: g.members.length, mine: g.members.includes(all.me?.id), since: now })),
    grants: given,
  }];
  if (path === '/access/of') {
    const who = query.get('who')!, kind = query.get('kind'), person = all.people.find((p: any) => p.id === who);
    const theirs = given.filter((g) => (g.kind === kind && g.who === who) || (kind === 'person' && g.kind === 'group' && g.not_for !== who && is.groups.some((x) => x.id === g.who && x.members.includes(who))));
    const can = (holds: (g: Grant) => boolean) => [...IN, ...HERE].filter((right) => theirs.some((g) => holds(g) && is.roles.find((r) => r.id === g.role)?.can.includes(right)));
    return [{
      can: person?.first ? HERE : can((g) => g.scope === 'all').filter((right) => HERE.includes(right)), others: is.elsewhere[who] ?? 0,
      projects: Object.keys(projects).sort().map((name) => ({ name, can: can((g) => g.scope === 'all' || g.project === name).filter((right) => IN.includes(right)) })).filter((p) => p.can.length),
      ...(kind === 'person' && { devices: is.devices[who] ?? [] }),
    }];
  }

  is.told.push([method, path, body]);
  if (is.no) { const error = is.no; is.no = ''; return [{ error }, 409]; }
  const id = (kind: string) => `${kind}-${++is.made}`;
  const gives = (kind: Grant['kind'], who: string, { role, scope, project, until }: Grant) => { const g: Grant = { id: id('g'), kind, who, role, scope, ...(project && { project }), ...(until && { until }), since: now, by: all.me?.shown }; is.grants = [...is.grants, g]; return g; };
  const sets = (who: string, more: object) => { all.people = all.people.map((p: any) => (p.id === who ? { ...p, ...more } : p)); };
  if (path === '/people') {
    if (all.how === 'company') { for (const g of body.grants) gives('mail', body.mail, g); return [{ id: body.mail }, 201]; }
    const who = id('new'), until = new Date(Date.now() + 86_400_000).toISOString(), link = id('link');
    all.people = [...all.people, { id: who, name: body.name, mail: body.mail, shown: body.name, out: true, awaited: true }];
    all.links = [...(all.links ?? []), { id: link, for: who, until }];
    for (const g of body.grants ?? []) gives('person', who, g);
    is.groups = is.groups.map((g) => (body.groups?.includes(g.id) ? { ...g, members: [...g.members, who] } : g));
    return [{ id: who, code: 'opens-once', link, until }, 201];
  }
  if (mine) { sets(mine, { ...body, ...(body.name && { shown: body.name }) }); return [{ ok: true }]; }
  if (does === 'block') { sets(one, { out: true, blocked: true, until: body.until }); return [{ ok: true }]; }
  if (does === 'back') { sets(one, { out: false, blocked: false, until: undefined }); return [{ ok: true }]; }

  const [, what, which] = path.match(/^\/access\/(\w+)(?:\/([^/]+))?$/) ?? [], at = which && decodeURIComponent(which);
  if (what === 'mail') { is.grants = is.grants.filter((g) => g.who !== at); return [{ ok: true }]; }
  if (what === 'grants') {
    is.grants = is.grants.filter((g) => g.id !== (at ?? body.instead));
    return [method === 'DELETE' ? { ok: true } : gives(body.kind, body.who, body)];
  }
  if (what === 'groups') {
    if (method === 'DELETE') { is.groups = is.groups.filter((g) => g.id !== at); is.grants = is.grants.filter((g) => g.who !== at); return [{ ok: true }]; }
    if (method === 'POST') { const g = { id: id('group'), name: body.name, source: 'here' as const, members: body.members ?? [] }; is.groups = [...is.groups, g]; return [{ ...g, members: g.members.map(member) }, 201]; }
    is.groups = is.groups.map((g) => (g.id === at ? { ...g, name: body.name ?? g.name, members: [...g.members.filter((m) => !body.out?.includes(m)), ...(body.in ?? [])] } : g));
    return [is.groups.find((g) => g.id === at)];
  }
  if (method === 'DELETE') { is.roles = is.roles.filter((r) => r.id !== at); is.grants = is.grants.map((g) => (g.role === at ? { ...g, role: body.instead } : g)); return [{ ok: true }]; }
  if (method === 'POST') { const r = { id: id('role'), name: body.name, can: body.can, by: all.me?.shown }; is.roles = [...is.roles, r]; return [r, 201]; }
  is.roles = is.roles.map((r) => (r.id === at ? { ...r, name: body.name ?? r.name, can: body.can ?? r.can } : r));
  return [is.roles.find((r) => r.id === at)];
}
