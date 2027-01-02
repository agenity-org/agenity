// What the stand-in for the daemon says about the steps with a key on the page Rules (docs/adr/0080). They are the same as in the project (`api.steps`), and the
// project of a repository is that of an agent which works there. What is asked and refused is proven in internal/steps and internal/runtimehttp.
import type { Call, Says } from './call';

/** Its state: `api.of.keys` in a test. */
export const keys = () => ({
  live: 'lea', // who puts things live by Who does what
  asks: '' as string, // whose steps these are when they are somebody else's
  may: true,
  off: '',
});

const WIDE: Record<string, string> = { every: 'Every agent of the project can ask for this step then, also one that has read pages from outside. You are asked before each run.', lead: 'Agents can ask for this step then. You are asked before each run.' };

export function keysSays(s: any, { method, path, query, body }: Call): Says {
  const is = s.of.keys as ReturnType<typeof keys>, all = s.steps, startsOf = (step: any) => (step.never ? 'person' : step.starts ?? '');
  const at = (repo: string) => s.sessions.find((x: any) => x.repo_url === repo)?.team ?? '';
  if (method === 'GET' && path === '/rules/keys') {
    const project = query.get('project') ?? '', wanted = (one: any) => !project || at(one.repo) === project;
    const row = (step: any) => ({ project: at(step.repo), repo: step.repo, name: step.name, does: step.does });
    const label = (k: any) => (k.from?.kind === 'vault' ? all.keys.find((o: any) => o.id === k.from.id)?.label : k.from?.kind === 'mounted' ? k.from.id : '') || k.name;
    const repos = new Map(s.sessions.filter((x: any) => x.repo_url).map((x: any) => [x.team, x.repo_url]));
    return [{
      project, ...(is.off && { off: is.off }),
      projects: !is.may ? [] : [...repos].filter(([name]) => !project || name === project).map(([name, repo]) => ({ project: name, repo })),
      proposals: all.proposals.filter(wanted).map((step: any) => ({ ...row(step), starts: '', by_rules: '', agent: step.proposed.agent })),
      steps: all.steps.filter(wanted).map((step: any) => {
        const last = all.runs.find((r: any) => r.step === step.name && r.began);
        return { ...row(step), keys: (step.keys ?? []).map(label), starts: startsOf(step), by_rules: is.live, standing: step.standing, each: step.each, nobodys: !step.accepted, mine: !!step.accepted && !is.asks, may: is.may, asks: is.asks, ...(last && { last: { state: last.state, at: last.began } }) };
      }),
    }];
  }
  if (method !== 'POST' || !/^\/steps\/(starts|stands|allow)$/.test(path)) return undefined;
  s.stepSaid.push([path.slice('/steps'.length), body]);
  if (s.stepNo) return [{ error: s.stepNo }, 409];
  const step = all.steps.find((one: any) => one.name === body.name);
  if (path.endsWith('/stands')) step.standing = [{ sum: body.sum, choices: body.choices, since: { wall: new Date().toISOString() }, person: '', ...body.from }];
  else if (path.endsWith('/allow')) Object.assign(step, { never: !!body.never, each: !body.never, standing: undefined });
  else {
    const to = body.who, from = startsOf(step);
    if (to !== from && to !== 'person' && (to === 'every' || from === 'person') && !body.known) return [{ error: WIDE[to] ?? WIDE.lead, loose: '' }, 409];
    Object.assign(step, { never: to === 'person', starts: to === 'person' ? '' : to }, to === 'person' && { standing: undefined });
  }
  return [{ ok: true }];
}
