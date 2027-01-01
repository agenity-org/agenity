// What the stand-in for the daemon says about the rules (docs/adr/0075): who does what, in all projects and in one. It gives the last word on as the
// daemon does; what a part means and what an agent may is proven there (internal/rules, internal/mcpserver). Asked before everything else: see call.ts.
import type { Call, Says } from './call';

const ROLES = [['product-owner', 'Product Owner'], ['architect', 'Architect'], ['tech-lead', 'Tech Lead'], ['scrum-master', 'Scrum Master'], ['finance-manager', 'Finance Manager'], ['frontend-developer', 'Frontend Developer'], ['backend-developer', 'Backend Developer'], ['devops-sre', 'DevOps and Reliability'], ['qa-engineer', 'QA Engineer'], ['security-engineer', 'Security Engineer'], ['code-reviewer', 'Code Reviewer']];
// You, and the roles in the order above; "." is nothing to do with it.
const WORKS = [
  ['stories', 'Write the stories', 'A R I C I C . . . C . .'], ['order', 'Put them in order', 'A R . C I C . . . . . .'], ['points', 'Count the points', '. C R A I . R R . R . .'], ['shape', 'Decide the shape', 'I C AR C . . C C I . C I'],
  ['test', 'Write the test first', '. C . A . . I I . R . .'], ['code', 'Write the code', '. . C A . . R R . I . I'], ['look', 'Use it as a user would', '. I . A . . C . . R . .'], ['holes', 'Look for holes', '. . . A . . . I C . R I'],
  ['read', 'Read it a second time', '. . C A . . I I . . . R'], ['merge', 'Merge it', '. . . AR I . . . I C . C'], ['live', 'Put it live', 'A I . C I . . . R . C .'], ['money', 'Spend more than planned', 'A . . C I R . . . . . .'], ['report', 'Tell you what happened', 'I I . A R C . . . . . .'],
];
type Column = { id: string; name: string; agent?: boolean; roles?: string[]; leads?: boolean };

/** Its state: `api.of.rules` in a test. */
export const rules = () => ({
  agents: {} as Record<string, Column[]>, // the agents of a project
  set: {} as Record<string, Record<string, { part: string; was: string }>>, // what was changed, by project ('' for all) and by "work/column"
  told: [] as any[], // the bodies of the calls that change something
  may: true,
  by: 'Ada',
  file: null as any, // how the file in the repository of a project stands
  no: '', // why nothing of this can be read or changed
  costly: {} as Record<string, Record<string, string[]>>, // the lists of what is read a second time that were changed, by project
});
const COSTLY: Record<string, string[]> = { labels: ['security', 'access', 'payments', 'migration'], paths: ['auth/', 'login/', 'permissions/', 'rights/', 'secrets/', 'payments/', 'billing/', 'migrations/'] };
const stronger = ['', 'I', 'C', 'R', 'A', 'AR'];

export function rulesSays(s: any, { method, path, query, body }: Call): Says {
  const lists = path === '/rules/second-reader';
  if (!lists && !path.startsWith('/rules/who-does-what')) return undefined;
  const is = s.of.rules as ReturnType<typeof rules>, project = (method === 'GET' ? query.get('project') : body.project) ?? '';
  if (is.no) return [{ error: is.no }, method === 'GET' ? 500 : 409];
  const agents = is.agents[project] ?? [], columns: Column[] = [{ id: 'person', name: '' }, ...(agents.length ? agents : ROLES.map(([id, name]) => ({ id, name })))];
  const table = () => WORKS.map(([id, name, parts]) => {
    const shipped = Object.fromEntries(['person', ...ROLES.map(([r]) => r)].map((r, i) => [r, parts.split(' ')[i].replace('.', '')]));
    const holds = (of: string, who: string) => is.set[of]?.[`${id}/${who}`]?.part ?? (of ? (is.set['']?.[`${id}/${who}`]?.part ?? shipped[who]) : shipped[who]) ?? '';
    const base = (c: Column) => (c.agent ? (c.roles ?? []).map((r) => holds('', ROLES.find(([, n]) => n === r)![0])).sort((a, b) => stronger.indexOf(b) - stronger.indexOf(a))[0] ?? '' : project ? holds('', c.id) : shipped[c.id]);
    const cells: Record<string, any> = {};
    for (const c of columns) {
      const own = is.set[project]?.[`${id}/${c.id}`], part = own?.part ?? base(c);
      if (part || own) cells[c.id] = { part, base: base(c), ...(own && { set: true, was: own.was, by: is.by, at: new Date().toISOString() }) };
    }
    return { id, name, ...(id === 'live' && { persons: true }), cells };
  });
  const base = (id: string) => (project && is.costly['']?.[id]) || COSTLY[id];
  const costly = () => Object.keys(COSTLY).map((id) => { const own = is.costly[project]?.[id]; return { id, is: own ?? base(id), base: base(id), ...(own && { set: true, by: is.by, at: new Date().toISOString() }) }; });
  const answer = (): Says => [{ project, columns, rows: table(), costly: costly(), changed: Object.keys(is.set[project] ?? {}).length + Object.keys(is.costly[project] ?? {}).length, may: is.may, ...(project && { file: is.file ?? { path: '.agenity/rules/who-does-what.md', waits: !!Object.keys(is.set[project] ?? {}).length } }) }];
  if (method === 'GET') return answer();
  is.told.push(body);
  if (lists) {
    if (body.entries.includes('**')) return [{ error: '“**” is every file. Name a folder, like payments/, or files, like *.sql.' }, 409];
    const mine = (is.costly[project] ??= {});
    if (body.entries.join() === base(body.list).join()) delete mine[body.list]; else mine[body.list] = body.entries;
    return answer();
  }
  const own = (is.set[project] ??= {}), cells = table().find((row) => row.id === body.work)?.cells ?? {};
  const put = (who: string, part: string) => { const cell = cells[who] ?? { part: '', base: '' }; if (part === cell.base) delete own[`${body.work}/${who}`]; else own[`${body.work}/${who}`] = { part, was: cell.part }; };
  if (path.endsWith('/back')) {
    if (!body.work) { is.set[project] = {}; is.costly[project] = {}; }
    else for (const [who, cell] of Object.entries(cells)) if (who === body.who || (cell.set && cells[body.who].part.includes('A') !== cells[body.who].base.includes('A') && cell.part.includes('A') !== cell.base.includes('A'))) put(who, cell.base);
    return answer();
  }
  const holder = Object.keys(cells).find((who) => cells[who].part.includes('A'))!;
  if (body.part.includes('A') && holder !== body.who) put(holder, cells[holder].part === 'AR' ? 'R' : 'I');
  if (!body.part.includes('A') && holder === body.who) {
    if (!body.last) return [{ error: 'One always has the last word. Say who has it then.' }, 409];
    put(body.last, cells[body.last]?.part === 'R' ? 'AR' : 'A');
  }
  put(body.who, body.part);
  return answer();
}
