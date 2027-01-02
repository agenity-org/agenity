<!--
  Job: one job of the list (docs/adr/0095), beside the page. First what there is to choose, with the one in use marked; then the connected services that do it, each
  with its accounts and each the way to its own sheet; then the way to connect another one.

    job      its line, as lib/jobs.svelte.js says it
    all      the answer of the daemon
    jobs     what lib/jobs.svelte.js knows
    may      the person may connect something here
    change   the person may change this Agenity
    onread() reads the connectors again
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Face from '../../parts/Face.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Icon from '../Icon.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Tile from '../../parts/Tile.svelte';
  import Tiles from '../../parts/Tiles.svelte';
  import { isOwn } from '../../lib/accounts.js';
  import { accountsFor, isConnected, isOff, needsNone, oneAt } from '../../lib/connectors.js';
  import { EMBEDDED } from '../../lib/git.js';
  import { to } from '../../lib/here.svelte.js';
  import { NOBODY, usedIn } from '../../lib/jobs.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { ask, setupChanged } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import Keys from '../settings/Keys.svelte';
  import Set from '../settings/Set.svelte';
  import SetupPlaces from '../setup/SetupPlaces.svelte';
  import SetupVoice from '../setup/SetupVoice.svelte';
  import WsChecks from '../ws/WsChecks.svelte';
  import WsClusters from '../ws/WsClusters.svelte';
  import Brought from './Brought.svelte';
  import Full from './Full.svelte';
  import Sign from './Sign.svelte';

  let { job, all, jobs, may = false, change = false, onread = () => {} } = $props();
  const t = w.connectors, j = t.job, MOST = 3; // accounts on a tile
  const connectedFor = (kind) => all.connectors.filter((c) => isConnected(c, kind));
  const id = $derived(job.id), its = $derived(connectedFor(id)), isKind = $derived(all.kinds.includes(id));
  let wrong = $state(''), busy = $state(''), picked = $state(''), keys = $state(false), where = $state(), clusters = $state();

  /** What there is without a connector: a part of Agenity, or something that the installation brings. What is chosen above stands there. */
  const besides = $derived.by(() => {
    const included = all.included.filter((i) => i.kind === id), server = jobs.setup?.git.accounts.find((a) => a.id === EMBEDDED), programs = jobs.setup?.tools ?? [];
    if (id === 'code') return server ? [{ title: server.name, more: t.noAccount, href: to('connectors', EMBEDDED), state: server.trouble ? t.state.wrong : '' }] : [];
    if (id === 'documents') return [{ title: t.included.documents, more: t.filesWhy, href: to('library', 'sources') }];
    if (id === 'tools') return programs.length ? [{ title: t.included.tools, more: programs.join(', ') }] : [];
    if (id === 'models') return included.filter((i) => !isOwn({ provider: i.id })).map((i) => ({ title: i.name, more: i.about || w.setup.fromInstallation }));
    if (id === 'sign-in') return included.map((i) => ({ title: i.name, more: i.about }));
    return [];
  });
  const starter = (c) => (!starts ? '' : starts.idle.includes(c.id) ? j.idle : starts.by === c.id ? j.startsNow : starts.can.some((s) => s.id === c.id && (s.missing || s.off)) ? j.cannot : '');
  const under = (c, kind) => { if (kind === 'place' && starter(c)) return starter(c); const signs = c.gives.find((g) => g.kind === kind && g.signs); if (signs) return signs.in_use ? w.signin.inUse : t.state.not; const n = accountsFor(c, kind).length; return n ? t.accounts(n) : c.ready ? t.fromStart : needsNone(c) || c.set ? t.noAccount : t.state.not; };
  const ofConnectors = $derived(all.connectors.flatMap((c) => c.accounts.map((a) => a.id)));

  // One click, and it holds. What does not work says why, and the mark goes back.
  async function does(what, it) {
    busy = what; wrong = '';
    try { await it(); } catch (e) { wrong = e.message; }
    busy = '';
  }
  const servers = $derived(jobs.setup?.git.accounts ?? []);
  async function first(one) {
    picked = one.id;
    await does(one.id, async () => { jobs.take('setup', { ...jobs.setup, ...(await ask('/setup', 'PUT', { git_account: one.id })) }); setupChanged(); });
    picked = '';
  }
  const inProject = (box, c) => does(c.id, async () => { const on = box.checked; try { await ask(oneAt(c.id), 'PUT', { project: jobs.project, on }); } catch (e) { box.checked = !on; throw e; } await onread(); });
  // What is settled when Agenity begins is the same for every project, and the daemon asks each of them, so it is a question of its own: what starts the agents on
  // this computer (docs/adr/0105), and the Git server that runs beside Agenity (docs/adr/0106), which belongs to the repositories.
  const settles = $derived({ place: 'place', code: 'git-server' }[id]);
  // A job that one tool at a time does, or each part of one that several do together: who does it in the project of the filter, '' for the one of all
  // projects; or who does it in all of them.
  const project = $derived(job.itself || settles ? '' : jobs.project), parts = $derived(job.parts ?? (job.does ? [{ id: '', now: job.does }] : []));
  const canDo = (kind, part) => connectedFor(kind).filter((c) => c.gives.some((g) => g.kind === kind && (g.part ?? '') === part)), called = (by) => all.connectors.find((c) => c.id === by)?.name ?? t.nobody;
  let given = $state({}); // by job and part, until the daemon says it too
  async function gives(kind, part, by) { given = { [`${kind}/${part}`]: by }; await does(kind, async () => { await ask(`/connectors/jobs/${kind}`, 'PUT', { by, project, ...(part && { part }) }); await Promise.all([onread(), kind === settles && asksStarts()]); }); given = {}; }
  // A language that one connector alone knows is on or off, and nobody has to choose. In a project it goes with all others until it is switched there.
  const alone = $derived(id === 'kit' ? parts.filter((part) => canDo(id, part.id).length === 1) : []), chosen = $derived(parts.filter((part) => !alone.includes(part)));
  const nowOf = (part) => given[`${id}/${part.id}`] ?? part.now[project] ?? '';
  const turns = (part, c, on) => { const off = part.now[''] === NOBODY; return gives(id, part.id, on ? (project && off ? c.id : '') : project && off ? '' : NOBODY); };
  // The jobs that belong to this one are for all projects, and somebody can choose them as soon as there is something to use them.
  const also = $derived(!jobs.project && all.connectors.some((c) => c.id === job.does?.['']) ? (job.also ?? []) : []);
  const goes = (node) => { node?.scrollIntoView({ block: 'start' }); node?.focus({ preventScroll: true }); };
  let starts = $state.raw(null);
  const asksStarts = async () => { try { starts = await ask(`/connectors/jobs/${settles}`); } catch (e) { wrong = e.message; } };
  $effect(() => { starts = null; if (settles) asksStarts(); });
  const only = $derived(id === 'code' && starts?.can.length === 1 ? starts.can[0].id : ''); // it or nobody: there is no first one among others
</script>

{#snippet can(kind, part, now, by, name, more = '', off = false)}<label class="tick"><input type="radio" name="does-{kind}-{part}" checked={(given[`${kind}/${part}`] ?? now) === by} disabled={!change || off} onchange={() => gives(kind, part, by)} /> <span>{name}{#if more}<small>{more}</small>{/if}</span></label>{/snippet}
{#snippet each(kind, part, now)}{#each canDo(kind, part) as c (c.id)}{@render can(kind, part, now, c.id, c.name, isOff(c, kind, part) ? t.off : '', isOff(c, kind, part))}{/each}{/snippet}
{#snippet another(kind, some, of = '')}<div class="another"><Button sign="plus" href={to('connectors', 'add', kind)} aria-label={of ? `${some ? j.another : j.first}: ${of}` : undefined}>{some ? j.another : j.first}</Button></div>{/snippet}
{#snippet tiles(kind, those, others)}
  <Tiles>
    {#each those as c (c.id)}
      {@const accounts = accountsFor(c, kind)}
      <Tile title={c.name} more={under(c, kind)} href={to('connectors', c.id)} state={c.trouble ? t.state.wrong : isOff(c, kind) ? t.off : ''} tone={c.trouble ? 'bad' : 'warn'}>
        {#snippet mark()}<Sign {c} />{/snippet}
        {#if accounts.length}
          <span class="accounts">
            {#each accounts.slice(0, MOST) as a (a.id)}<span class="account"><span class="name">{a.name || c.name}</span>{#if a.ended || a.rests}<span class="ended">{a.ended ? t.ended : t.rests}</span>{:else if a.used !== undefined}<Full name={a.name} used={a.used} />{:else if a.works}<span class="soft">{t.atWork(a.works)}</span>{/if}{#if a.owner}<span title={a.owner}><Face name={a.owner} person size={22} /></span>{/if}</span>{/each}
            {#if accounts.length > MOST}<span class="soft">{t.more(accounts.length - MOST)}</span>{/if}
          </span>
        {/if}
      </Tile>
    {/each}
    {#each others as b (b.title)}<Tile title={b.title} more={b.more} href={b.href} state={b.state} tone="bad">{#snippet mark()}<Icon name={job.sign} size={22} />{/snippet}</Tile>{/each}
  </Tiles>
{/snippet}

{#snippet settled(legend, next, nobody = '')}
  {@const now = starts.chosen === only ? '' : starts.chosen}
  <fieldset class="starts"><legend>{legend}</legend>
    {#if !only}{@render can(settles, '', now, '', j.startsFirst, starts.chosen ? '' : called(starts.by))}{/if}
    {#each starts.can as c (c.id)}{@render can(settles, '', now, only ? '' : c.id, c.name, c.off ? t.off : (c.missing ?? ''), c.off)}{/each}
    {#if nobody}{@render can(settles, '', now, NOBODY, t.nobody, nobody)}{/if}
  </fieldset>
  {#if starts.chosen && starts.chosen !== NOBODY && !starts.can.some((c) => c.id === starts.chosen)}<p class="bad">{t.isGone}</p>{/if}
  {#if starts.next !== undefined}<p class="soft" role="status">{next(starts.next && called(starts.next))}</p>{/if}
{/snippet}

<p class="soft about">{t.jobs[id][1]}</p>
{#if job.bad}<p class="bad">{job.bad}</p>{/if}
{#if wrong}<p class="bad" role="alert">{wrong}</p>{/if}

{#snippet chooses()}
  {#if alone.length}
    <fieldset><legend>{project ? j.inProject(projectName(project)) : j.inAll}</legend>
      {#each alone as part (part.id)}
        {@const c = canDo(id, part.id)[0]}
        {@const off = isOff(c, id, part.id)}
        {@const apart = jobs.project ? [] : Object.keys(part.now).filter(Boolean)}
        {@const more = [part.name ? '' : j.runs, off ? t.off : project && part.now[project] === undefined ? j.likeAll : '', apart.length ? j.apart(apart.map(projectName).join(', ')) : ''].filter(Boolean).join('. ')}
        <label class="tick"><input type="checkbox" checked={!off && (nowOf(part) || part.now['']) === c.id} disabled={!change || off} onchange={(e) => turns(part, c, e.currentTarget.checked)} /> <span>{part.name || c.name}{#if more}<small>{more}</small>{/if}</span></label>
      {/each}
    </fieldset>
  {/if}
  {#each chosen as part (part.id)}
    {@const now = part.now[project] ?? ''}
    {@const inIt = project && projectName(project)}
    {@const apart = jobs.project ? [] : Object.keys(part.now).filter(Boolean)}
    <fieldset><legend>{id === 'kit' ? j.knows(part.name ?? '', inIt) : part.id ? (id === 'release' ? j.brings : j.looks)(part.id, inIt) : inIt ? j.doesIn(inIt) : j.does}</legend>
      {#if project}{@render can(id, part.id, now, '', j.likeAll, called(part.now['']))}{/if}
      {#if !(project && job.forAll)}{@render each(id, part.id, now)}{/if}
      {@render can(id, part.id, now, NOBODY, job.itself ? t.itself : t.nobody)}
      {#if apart.length}<p class="soft">{j.apart(apart.map(projectName).join(', '))}</p>{/if}
    </fieldset>
  {/each}
  {#if j.stays[id]}<p class="soft">{j.stays[id]}</p>{/if}
  {#if project && job.forAll}<p class="soft">{j.forAll}</p>{/if}
{/snippet}

<Set>
  {#if id === 'models'}<div class="leads"><Button quiet href={to('me', 'accounts')}>{j.accounts}</Button><Button quiet href={to('rules', 'roles')}>{j.roles}</Button></div><Brought />
  {:else if id === 'code'}
    {#if jobs.project && jobs.server}<p>{j.keeps(projectName(jobs.project), jobs.server)}</p>{/if}
    {#if servers.length > 1}
      <fieldset><legend>{j.forNew}</legend>
        {#each servers as a (a.id)}<label class="tick"><input type="radio" name="git-for-new" checked={(picked || jobs.setup.git.default) === a.id} disabled={!may} onchange={() => first(a)} /> {a.name}</label>{/each}
      </fieldset>
    {/if}
    {#if starts && (starts.chosen || starts.can.some((c) => !c.missing && !c.off))}{@render settled(j.beside, j.besideNext, j.besideNobody)}
    {:else if starts && !starts.by}<p class="soft">{j.besideNone}</p>{/if}
  {:else if id === 'place'}<SetupPlaces onchange={() => { setupChanged(); onread(); }} />
    {#if starts && (starts.can.length > 1 || starts.chosen)}{@render settled(j.starts, j.next)}{/if}
  {:else if id === 'checks'}
    <section bind:this={where} tabindex="-1" aria-label={j.builds}><WsChecks bind:is={() => jobs.rounds, (now) => { jobs.rounds = now; }} onclusters={() => goes(clusters)} /></section>
    <section bind:this={clusters} tabindex="-1" aria-labelledby="job-clusters"><h3 id="job-clusters">{j.clusters}</h3><WsClusters onchange={() => jobs.read('rounds')} onchoose={() => goes(where)} /></section>
  {:else if id === 'tests'}<p>{job.set ? j.withChecks : j.noTests}</p><div class="leads"><Button href={to('connectors', 'job', 'checks')}>{j.checks}</Button></div>
  {:else if id === 'release'}
    {#if jobs.project}<div class="leads"><Button href={to('board', 'pipeline')}>{j.pipeline}</Button></div>
    {:else}<p>{jobs.projects.length ? j.release : j.noRelease}</p><Rows label={j.pipeline}>{#each jobs.projects as name (name)}<Row title={projectName(name)} href={to('board', 'pipeline', '', { project: name })} />{/each}</Rows>{/if}
    {#if parts.length && its.length}<p class="programs">{j.programs}</p>{@render chooses()}{/if}
  {:else if id === 'voice'}<SetupVoice onchange={() => { jobs.read('voice'); setupChanged(); }} /><div class="leads"><Button quiet href={to('me', 'voice')}>{j.voice}</Button></div>
  {:else if id === 'sign-in'}<div class="leads"><Button quiet href={to('users')}>{j.who}</Button></div>
  {:else if ['tools', 'events'].includes(id) && jobs.project && its.length}
    <fieldset><legend>{j.inProject(projectName(jobs.project))}</legend>
      {#each its as c (c.id)}<label class="tick"><input type="checkbox" checked={usedIn(c, jobs.project)} disabled={!change || c.used?.every} onchange={(e) => inProject(e.currentTarget, c)} /> <span>{c.name}{#if c.used?.every}<small>{j.everywhere}</small>{/if}</span></label>{/each}
    </fieldset>
  {:else if job.atStart}<p>{j.atStart(job.now)}</p>
  {:else if parts.length && (its.length || job.itself && job.does[''] !== NOBODY)}
    {@render chooses()}
  {/if}
</Set>

{#if its.length || besides.length}
  <h3>{j.connected}</h3>
  {@render tiles(id, its, besides)}
{/if}
{#if isKind && may}{@render another(id, its.length)}{/if}
{#each also as one (one.id)}
  {@const theirs = connectedFor(one.id)}
  <section aria-labelledby="job-{one.id}">
    <h3 id="job-{one.id}">{t.jobs[one.id][0]}</h3>
    {#if theirs.length}
      <Set><fieldset><legend class="soft">{j.which}</legend>{@render each(one.id, '', one.now[''])}</fieldset></Set>
      {@render tiles(one.id, theirs, [])}
    {/if}
    {#if may}{@render another(one.id, theirs.length, t.jobs[one.id][0])}{/if}
  </section>
{/each}
{#if id === 'tools'}<div class="keys"><Fold title={t.keys} says={t.keysWhy} level={3} open={keys} onopen={(is) => { keys = is; }}><Keys besides={ofConnectors} /></Fold></div>{/if}

<style>
  .about { margin-block: 0 var(--s3); }
  .programs { margin-bottom: var(--s3); }
  .soft { color: var(--soft); font-size: var(--small); }
  .bad { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); overflow-wrap: anywhere; }
  h3 { margin-block: var(--s4) var(--s2); font-size: 1rem; }
  section:focus { outline: 0; }
  fieldset { margin: 0 0 var(--s4); padding: 0; border: 0; }
  legend { padding: 0; font-weight: var(--w-strong); }
  .tick { border-block-end: 1px solid var(--line); overflow-wrap: anywhere; }
  .tick:has(small) { padding-block: var(--s1); }
  .tick small { display: block; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .starts { margin-block: var(--s4) var(--s2); }
  .leads { display: flex; flex-wrap: wrap; gap: 0 var(--s4); margin-block: var(--s2); }
  .another, .keys { margin-top: var(--s4); }
  .accounts { display: grid; border-top: 1px solid var(--line); }
  .account { display: flex; align-items: center; gap: var(--s2); min-height: 34px; padding-top: var(--s2); font-size: var(--small); }
  .name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ended { color: var(--red); font-weight: var(--w-strong); }
</style>
