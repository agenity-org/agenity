// What the stand-in for the daemon says about the roles (docs/adr/0079): those that come with Agenity, those of a person, and what was changed in all
// projects or in one. What a role means for an agent, and who may change one, is proven in the daemon (internal/rules, internal/runtimehttp).
import type { Call, Says } from './call';

type Fields = { name: string; what: string; text: string; model: string };
type Role = Fields & { id: string; own?: boolean; skills: string[] };
const SHIPPED_SKILLS = [['tdd', 'Test first'], ['code-review', 'Review of a change'], ['threat-modelling', 'Look for holes'], ['ui-look', 'Use it as a user would'], ['release', 'Put it live'], ['estimates', 'Count the points'], ['token-economy', 'Token economy']];
const role = (id: string, name: string, what: string, skills: string[], text = `${name}: ${what}`): Role => ({ id, name, what, text, model: 'size', skills });
const MODELS = [{ is: 'claude-code claude-opus-5-6', name: 'Opus 5.6', runs: 'Claude Code' }, { is: 'opencode deepseek/deepseek-flash', name: 'DeepSeek V4.1 Flash', runs: 'OpenCode' }];
/** The program and the model that a person has chosen for a role in all projects. */
export const runsOn = (is: ReturnType<typeof roles>, id: string) => {
  const [program, model] = (is.set['']?.[`${id}/model`]?.is ?? 'size').split(' ');
  return model ? { program, model } : undefined;
};
const SHIPPED = [
  role('product-owner', 'Product Owner', 'What is built, for whom and in which order', ['estimates']),
  role('architect', 'Architect', 'How the parts fit together, and what is decided about them', ['threat-modelling', 'estimates']),
  role('tech-lead', 'Tech Lead', 'Shares the work out, brings it together and answers for it', ['tdd', 'code-review', 'release', 'estimates']),
  role('backend-developer', 'Backend Developer', 'What runs on the server', ['tdd']),
  role('qa-engineer', 'QA Engineer', 'Finds what is wrong before the user does', ['tdd', 'ui-look'], 'Write the failing test first, then try to break it.'),
  role('code-reviewer', 'Code Reviewer', 'Reads each change a second time', ['code-review']),
];

/** Its state: `api.of.roles` in a test. */
export const roles = () => ({
  own: [] as Role[],
  skills: [] as { id: string; name: string; what: string; text: string; gone?: boolean }[], // those of persons
  set: {} as Record<string, Record<string, { is: string; was: string }>>, // what was changed, by project ('' for all) and by "role/field"
  gone: {} as Record<string, string>, // who was taken away, and who took over
  life: {} as Record<string, number>, // the numbers in the life of a skill that were changed
  who: {} as Record<string, Record<string, string[]>>, // the agents of a project by their role
  heir: ['tech-lead', 'code-reviewer'], // for these somebody has to take over
  told: [] as any[],
  may: true,
  mayAll: true,
  no: '', // why nothing of this can be read or changed
});

export function rolesSays(s: any, { method, path, query, body }: Call): Says {
  if (!/^\/rules\/(roles|skills|library)\b/.test(path)) return undefined;
  const is = s.of.roles as ReturnType<typeof roles>, project: string = (method === 'GET' ? query.get('project') : body.project) ?? '';
  if (is.no) return [{ error: is.no }, method === 'GET' ? 500 : 409];
  const below = (r: Role, field: string, of: string): string => (of && is.set['']?.[`${r.id}/${field}`]?.is) || (field.startsWith('skills/') ? (r.skills.includes(field.slice(7)) ? 'yes' : 'no') : (r as any)[field]);
  const holds = (r: Role, field: string, of = project) => is.set[of]?.[`${r.id}/${field}`]?.is ?? below(r, field, of);
  const now = { by: 'Ada', at: new Date().toISOString() }, SKILLS = [...SHIPPED_SKILLS, ...is.skills.filter((x) => !x.gone).map((x) => [x.id, x.name])];
  const every = () => [...SHIPPED, ...is.own], nameOf = (id: string) => { const r = every().find((x) => x.id === id); return r ? holds(r, 'name', '') : ''; };
  const answer = (made = ''): Says => {
    const mine = is.set[project] ?? {};
    return [{
      project, skills: [...SHIPPED_SKILLS.map(([id, name]) => ({ id, name })), ...is.skills.filter((x) => !x.gone).map((x) => ({ ...x, own: true, ...now }))], skillsGone: is.skills.filter((x) => x.gone).map(({ id, name }) => ({ id, name, ...now })), models: MODELS, changed: Object.keys(mine).length + (project ? 0 : Object.keys(is.gone).length), may: is.may, mayAll: is.mayAll, ...(made && { made }),
      life: [['more', 5, 50], ['days', 90, 365], ['cents', 10, 100]].map(([id, usual, most]) => ({ id, is: is.life[id] ?? usual, least: 1, most, ...(!project && id in is.life && { set: { base: String(usual), was: String(usual), by: 'Ada', at: new Date().toISOString() } }) })),
      ...(project && { file: { path: '.agenity/rules/roles.md', waits: !!Object.keys(mine).length } }),
      roles: every().filter((r) => !(r.id in is.gone)).map((r) => ({
        id: r.id, kind: 'engineering', own: r.own, name: nameOf(r.id), what: holds(r, 'what'), text: holds(r, 'text'), model: holds(r, 'model'), skills: SKILLS.filter(([id]) => holds(r, `skills/${id}`) === 'yes').map(([id]) => id),
        who: is.who[project]?.[r.id], heir: is.heir.includes(r.id), stays: r.id === 'tech-lead',
        set: Object.fromEntries(Object.entries(mine).filter(([key]) => key.startsWith(`${r.id}/`)).map(([key, one]) => { const field = key.slice(r.id.length + 1); return [field, { base: below(r, field, project), was: one.was, by: 'Ada', at: new Date().toISOString() }]; })),
      })),
      gone: Object.entries(is.gone).map(([id, heir]) => ({ id, name: nameOf(id), heir: nameOf(heir), by: 'Ada', at: new Date().toISOString() })),
    }];
  };
  if (method === 'GET') return answer();
  is.told.push(body);
  if (path === '/rules/skills') {
    if (body.value < 1 || body.value > 50) return [{ error: 'This is a number from 1 to 50.' }, 409];
    is.life[body.number] = body.value;
    return answer();
  }
  if (path.startsWith('/rules/library')) {
    const fits = s.skillFit, mine = is.skills.find((x) => x.id === body.skill);
    if (path.endsWith('/library') && method === 'POST') {
      if (!body.to.length) return [{ error: 'Tick a role that it comes with. Without one no agent gets it.' }, 409];
      const id = `user-${is.skills.length + 1}`, { name, what, text } = body;
      is.skills.push({ id, name, what, text });
      for (const role of body.to) (is.set[''] ??= {})[`${role}/skills/${id}`] = { is: 'yes', was: 'no' };
      fits.skills.push({ id, name, what, full: text, everybody: false, always: false, measurable: false, own: true });
      for (const m of fits.models) { m.fits[id] = { level: 'full', by: '' }; (m.states ??= {})[id] = 'tried'; }
      return rolesSays(s, { method: 'GET', path: '/rules/roles', query, body: {} } as Call)!.map((x: any, i: number) => (i ? x : { ...x, made: id })) as Says;
    }
    if (method === 'PUT') Object.assign(mine!, { name: body.name ?? mine!.name, what: body.what ?? mine!.what, text: body.text ?? mine!.text });
    else mine!.gone = path.endsWith('/remove');
    return rolesSays(s, { method: 'GET', path: '/rules/roles', query, body: {} } as Call);
  }
  const one = every().find((r) => r.id === body.role), taken = body.name && every().some((r) => r.id !== body.role && !(r.id in is.gone) && nameOf(r.id).toLowerCase() === body.name.toLowerCase());
  if (taken) return [{ error: `There is a role ${body.name} already.` }, 409];
  if (path === '/rules/roles' && method === 'POST') {
    const id = `user-${is.own.length + 1}`;
    is.own.push({ id, own: true, name: body.name, what: body.what, text: body.text, model: body.model ?? 'size', skills: body.skills ?? [] });
    return answer(id);
  }
  if (!one && body.role) return [{ error: 'There is no such role.' }, 409];
  if (path.endsWith('/remove')) {
    if (is.heir.includes(body.role) && !body.heir) return [{ error: 'Say who takes over.' }, 409];
    is.gone[body.role] = body.heir;
  } else if (path.endsWith('/back')) {
    const mine = is.set[project] ?? {};
    for (const id of Object.keys(is.life)) if (!project && !body.role && ['skills', `life/${id}`].includes(body.field)) delete is.life[id];
    if (body.field === 'removed' || (!body.role && !body.field)) for (const id of Object.keys(is.gone)) if (!body.role || id === body.role) delete is.gone[id];
    for (const key of Object.keys(mine)) if ((!body.role || key.startsWith(`${body.role}/`)) && (!body.field || key.endsWith(`/${body.field}`) || (body.field === 'skills' && key.includes('/skills/')))) delete mine[key];
  } else {
    const gets: Record<string, string> = { ...(body.name && { name: body.name }), ...(body.what && { what: body.what }), ...(body.text && { text: body.text }), ...(body.model && { model: body.model }) };
    if (body.skills) for (const [id] of SKILLS) gets[`skills/${id}`] = body.skills.includes(id) ? 'yes' : 'no';
    for (const [field, to] of Object.entries(gets)) {
      const was = holds(one!, field), mine = (is.set[project] ??= {}), key = `${one!.id}/${field}`;
      if (one!.own && !project) { if (field.startsWith('skills/')) one!.skills = body.skills; else (one as any)[field] = to; } else if (to === below(one!, field, project)) delete mine[key]; else if (to !== was) mine[key] = { is: to, was };
    }
  }
  return answer();
}
