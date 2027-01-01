<!--
  AtWork: everybody who runs at this moment, whatever program they are: as tiles with their last steps, or as a list. One that comes by itself stands
  here too while it works. A tap opens it beside them (One).

    agents    who runs, as the page has them
    runs      [{ run, of }] of what comes by itself, at work now
    stopped   how many agents of the project are stopped
    list      as a list
    id        the one that is open
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import { doesNow, faceOf, placeOf } from '../../lib/agent.js';
  import { calledOf, modelOf } from '../../lib/chats.svelte.js';
  import { crewOf } from '../../lib/crew.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { agentMenu, menuAt } from '../../frame/does.svelte.js';
  import { w } from '../../words/index.js';
  import Lines from './Lines.svelte';
  import Steps from './Steps.svelte';
  import { saysOf } from './steps.js';
  import { followAll, idOf, lastOf } from './team.svelte.js';
  let { agents = [], runs = [], stopped = 0, list = false, id = '' } = $props();
  const t = w.team, f = w.frame;
  $effect(followAll);

  const does = (s) => { const ticket = crewOf(s.name)?.ticket; return ticket ? `${w.home.ticket(ticket.number)} ${ticket.title}` : ''; };
  const all = $derived([
    ...agents.map((s) => { const its = lastOf(idOf(s)); return { id: idOf(s), name: calledOf(s.name), face: faceOf(s), under: projectName(s.team), does: does(s), runs: [modelOf(s) || its?.program_name, placeOf(s)].filter(Boolean).join(' · '), by: its?.by, whose: its?.account_of, now: doesNow(s, f), steps: its?.steps, theirs: its?.theirs, menu: s.name }; }),
    ...runs.map(({ run, of }) => ({ id: `run-${run.id}`, name: of.name, face: { name: of.name }, under: [t.kinds[of.when.clock ? 'scheduled' : of.when.event ? 'event' : 'call'], of.project?.split('/').pop()].filter(Boolean).join(' · '), does: run.why ?? '', runs: run.on ?? '', by: of.mine ? '' : of.owner_name, now: { says: f.works, works: true }, steps: (run.steps ?? []).map((s, n) => ({ n, at: s.at, kind: 'called', of: 'tool', title: s.what })) })),
  ]);
  /** The ticket it is at, and its last step: what stands there first says more. */
  const doing = (one) => { const step = one.steps?.at(-1), says = one.theirs ?? (step ? saysOf(step).title : ''); return one.does ? { does: one.does, doesMore: says } : { does: says, doesMore: '' }; };
  // Who has ordered it is said where more than one person has agents at work.
  const several = $derived(all.some((one) => one.by || one.whose));
  const orderedBy = (one) => (one.whose !== undefined && one.whose !== (one.by ?? '') ? t.orderedOn(one.by, one.whose) : several ? t.ordered(one.by) : '');
  const menu = (one) => (one.menu ? (e) => menuAt(e, agentMenu, one.menu) : undefined);
</script>

{#if !all.length}
  <Empty title={t.nobodyRuns}>{stopped ? t.nobodyRunsWhy(stopped) : ''}{#snippet action()}<Button href={to('team', 'agents')}>{t.toAgents}</Button>{/snippet}</Empty>
{:else if list}
  <Lines label={t.tabs.now} rows={all.map((one) => ({ ...one, href: to('team', 'now', one.id), ...doing(one), runsMore: orderedBy(one), state: one.now.says, tone: one.now.needs ? 'needs' : one.now.works ? 'works' : '', oncontextmenu: menu(one) }))} current={id} />
{:else}
  <ul class="tiles" role="list" aria-label={t.tabs.now}>
    {#each all as one (one.id)}
      <li class="tile" class:open={one.id === id} data-testid="agent-tile" data-agent={one.id}>
        <header>
          <p class="name"><i class:works={one.now.works} aria-hidden="true"></i><a href={to('team', 'now', one.id)} aria-current={one.id === id ? 'true' : undefined} oncontextmenu={menu(one)}>{one.name}</a>{#if one.runs}<span>{one.runs}</span>{/if}</p>
          <p class="on">{[one.under, one.by ? t.ordered(one.by) : '', one.does].filter(Boolean).join(' · ')}</p>
        </header>
        {#if one.theirs}<p class="theirs">{one.theirs}</p>{:else}<Steps steps={one.steps ?? []} tile />{/if}
        <p class="now" class:needs={one.now.needs}>{one.now.says}</p>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: var(--s3); margin: 0; padding: 0; list-style: none; }
  .tile { position: relative; display: grid; grid-template-rows: auto 1fr auto; gap: var(--s2); min-width: 0; min-height: 236px; box-sizing: border-box; padding: var(--s3); border: 1px solid var(--line); border-radius: var(--round); background: var(--ground); }
  .open { border-color: var(--sun); box-shadow: 0 0 0 1px var(--sun); }
  header { min-width: 0; margin: calc(-1 * var(--s3)) calc(-1 * var(--s3)) 0; padding: var(--s2) var(--s3); border-radius: var(--round) var(--round) 0 0; background: var(--tint); }
  p { margin: 0; }
  .name { display: flex; align-items: center; gap: var(--s2); min-width: 0; }
  .name a { min-width: 0; overflow: hidden; color: inherit; font-weight: var(--w-strong); text-decoration: none; text-overflow: ellipsis; white-space: nowrap; }
  .name a::after { content: ''; position: absolute; inset: 0; border-radius: var(--round); }
  .name a:focus-visible { outline: 0; }
  .name a:focus-visible::after { outline: var(--size-ring) solid var(--ink); outline-offset: 2px; }
  @media (hover: hover) { .tile:hover { border-color: var(--edge); } .tile:hover a { text-decoration: underline; text-underline-offset: 3px; } }
  .name span { flex: 0 1 auto; margin-inline-start: auto; overflow: hidden; color: var(--soft); font-size: var(--tiny); text-overflow: ellipsis; white-space: nowrap; }
  i { flex: 0 0 auto; box-sizing: border-box; width: 10px; height: 10px; border: 2px solid var(--edge); border-radius: 50%; }
  .works { border-color: var(--sea); background: var(--sea); }
  .on { overflow: hidden; color: var(--soft); font-size: var(--small); text-overflow: ellipsis; white-space: nowrap; }
  .theirs { color: var(--soft); font-size: var(--small); }
  .now { color: var(--soft); font-size: var(--tiny); }
  .needs { color: var(--red); font-weight: var(--w-strong); }
</style>
