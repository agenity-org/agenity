<!--
  Work: the terminals of the page Agents, in a file of their own because a terminal is large (frame/pieces.svelte.js, docs/adr/0078).

    view      tiles, everybody who works as tiles; terminal, one of them large; files, what one changed; about, what is known of one
    name      of the one in the middle
    session   the same one, as live.shown has it
    project   '' for all of them
    state     '' and 'now' who works, 'stopped' who is stopped
-->
<script>
  import { untrack } from 'svelte';
  import CalmInspector from '../calm/CalmInspector.svelte';
  import Tries from '../Tries.svelte';
  import Steps from '../team/Steps.svelte';
  import WidgetTerminal from '../v08/widgets/WidgetTerminal.svelte';
  import WsAgentWork from '../ws/WsAgentWork.svelte';
  import WsChanges from '../ws/WsChanges.svelte';
  import WsItselfDetails from '../ws/WsItselfDetails.svelte';
  import WsItselfWork from '../ws/WsItselfWork.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { doesNow, placeOf } from '../../lib/agent.js';
  import { calledOf, chatOf, looksAt, modelOf, runsOn } from '../../lib/chats.svelte.js';
  import { crewOf } from '../../lib/crew.svelte.js';
  import { go, here, sift, to } from '../../lib/here.svelte.js';
  import { ITSELF, isItself, seenItself, stateOf } from '../../lib/itself.svelte.js';
  import { isStopped } from '../../lib/lifecycle.js';
  import { live } from '../../lib/live.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { size } from '../../lib/size.svelte.js';
  import { agentMenu, menuAt } from '../../frame/does.svelte.js';
  import { sees } from '../../frame/last.svelte.js';
  import Asked from '../../frame/Asked.svelte';
  import { w } from '../../words/index.js';
  import { followAll, idOf, lastOf, whoRuns } from '../team/team.svelte.js';

  let { view = 'tiles', name = '', session = undefined, project = '', state: of = '' } = $props();
  const t = w.agents, f = w.frame;

  // ---- all as tiles ----
  $effect(() => (view === 'tiles' ? followAll() : undefined));
  const isOff = (s) => !!(s.exited || isStopped(s));
  const ticketOf = (s) => { const ticket = crewOf(s.name)?.ticket; return ticket ? `${w.home.ticket(ticket.number)} ${ticket.title}` : ''; };
  const who = $derived(whoRuns(project)), stopped = $derived(who.all.filter(isOff)), run = $derived(of === 'stopped' ? stopped : who.run);
  // Who has ordered it is said where more than one person has agents at work, and on whose subscription it is where that is somebody else's.
  const several = $derived(run.some((s) => { const its = lastOf(idOf(s)); return its?.by || its?.account_of; }) || who.runs.some(({ of }) => !of.mine && of.owner_name));
  const ordered = (by = '', whose = undefined) => (whose !== undefined && whose !== by ? w.team.orderedOn(by, whose) : several ? w.team.ordered(by) : '');
  const tiles = $derived.by(() => {
    if (view !== 'tiles') return [];
    const itself = !project && of !== 'stopped' && seenItself();
    return [
      ...(itself && itself.state !== 'off' ? [{ key: ITSELF, name: calledOf(ITSELF), under: f.knowsAll, runs: runsOn(itself), now: { says: stateOf(itself), works: itself.state === 'works' }, screen: !itself.paid && itself, steps: [], href: to('agents', 'terminal', ITSELF) }] : []),
      ...run.map((s) => { const its = lastOf(idOf(s)); return {
        key: s.name, name: calledOf(s.name), under: [project ? '' : projectName(s.team), ticketOf(s), ordered(its?.by, its?.account_of)].filter(Boolean).join(' · '), runs: [modelOf(s) || its?.program_name, placeOf(s)].filter(Boolean).join(' · '),
        now: doesNow(s, f), screen: !s.exited && s.live !== false && s, steps: its?.steps ?? [], theirs: its?.theirs, menu: s.name, href: to('agents', 'terminal', s.name),
      }; }),
      ...(of === 'stopped' ? [] : who.runs).map(({ run, of: auto }) => ({
        key: `run-${run.id}`, name: auto.name, under: [auto.project?.split('/').pop(), run.why, ordered(auto.mine ? '' : auto.owner_name)].filter(Boolean).join(' · '), runs: run.on ?? '', now: { says: f.works, works: true },
        steps: (run.steps ?? []).map((s, n) => ({ n, at: s.at, kind: 'called', of: 'tool', title: s.what })), href: to('agents', 'steps', `run-${run.id}`),
      })),
    ];
  });
  // A terminal is a connection of its own: only those that somebody sees have one.
  let seen = $state({});
  const inSight = (key) => (el) => {
    const eye = new IntersectionObserver((all) => { const is = all.at(-1).isIntersecting; if (!!seen[key] !== is) seen[key] = is; }, { rootMargin: '200px' });
    eye.observe(el);
    return () => eye.disconnect();
  };
  const nodeOf = (agent) => ({ id: `tile-${agent}`, kind: 'leaf', widget: 'terminal', config: { agent } });

  // ---- one of them ----
  const its = $derived(isItself(name)), one = $derived(its ? seenItself() : session), called = $derived(calledOf(name, true));
  const node = $derived({ id: 'agent', kind: 'leaf', widget: 'terminal', config: { agent: name } });
  const now = $derived(!one ? null : its ? { says: stateOf(one), works: one.state === 'works' } : doesNow(one, f));
  $effect(() => { if (view === 'terminal' && one) sees(name); });
  // What one says in the field at the bottom goes to the one whose terminal is there.
  const speaks = $derived(view === 'terminal' && chatOf(name) ? name : '');
  $effect(() => (speaks ? untrack(() => looksAt(speaks)) : undefined));
</script>

{#snippet head(one)}
  <i class:works={one.now?.works} class:needs={one.now?.needs} aria-hidden="true"></i>
  <span class="name">{one.name}</span><span class="under">{one.under}</span>{#if one.runs}<span class="runs">{one.runs}</span>{/if}
{/snippet}

{#if view === 'tiles'}
  <div class="all">
    {#if !live.known}<Waiting what={f.the.team} rows={4} />
    {:else if !tiles.length}
      <Empty title={of === 'stopped' ? t.nobodyStopped : t.nobodyRuns}>{of !== 'stopped' && stopped.length ? t.nobodyRunsWhy(stopped.length) : ''}{#snippet action()}{#if of !== 'stopped' && stopped.length}<Button onclick={() => sift({ state: 'stopped' })}>{t.toStopped}</Button>{/if}{/snippet}</Empty>
    {:else}
      <ul class="tiles" role="list" aria-label={of === 'stopped' ? t.states.stopped : t.atWork}>
        {#each tiles as one (one.key)}
          <li class="tile" class:dark={one.screen} data-testid="agent-tile" data-agent={one.key} {@attach inSight(one.key)}>
            <a href={one.href} aria-label={[one.name, one.under, one.now.says].filter(Boolean).join(', ')} oncontextmenu={one.menu ? (e) => menuAt(e, agentMenu, one.menu) : undefined}></a>
            <p class="strip">{@render head(one)}</p>
            {#if one.screen}<div class="screen" inert><div class="small">{#if seen[one.key]}<WidgetTerminal selectedAgent={one.key} sessions={[one.screen]} node={nodeOf(one.key)} refused={live.refused} looks />{/if}</div></div>
            {:else}<div class="did">{#if one.theirs}<p class="theirs">{one.theirs}</p>{:else}<Steps steps={one.steps} tile />{/if}</div>{/if}
            {#if one.now.needs || !one.screen}<p class="now" class:needs={one.now.needs}>{one.now.says}</p>{/if}
          </li>
        {/each}
      </ul>
    {/if}
  </div>
{:else if view === 'about'}
  {#if one}<div class="about">{#if its}<WsItselfDetails named={false} />{:else}<CalmInspector boundSession={one} sessions={live.shown} named={false} />{/if}</div>{#if !its}<Asked {name} />{/if}{/if}
{:else if !one}
  {#if live.known}<div class="all"><Empty title={f.gone(called || name)}>{f.goneWhy}{#snippet action()}<Button href={to('agents', 'terminal')}>{t.tiles}</Button>{/snippet}</Empty></div>{/if}
{:else if view === 'files'}
  <div class="files"><WsChanges agent={name} running={!one.exited && one.live !== false} sessions={live.shown} onpick={(n) => go(to('agents', here.tab, n))} /></div>
{:else}
  <div class="large">
    <div class="strip">
      {@render head({ name: called, under: its ? f.knowsAll : [ticketOf(one), now.says].filter(Boolean).join(' · '), runs: size.rail ? (its ? runsOn(one) : [modelOf(one), placeOf(one)].filter(Boolean).join(' · ')) : '', now })}
      {#if !size.rail}<Button sign="tiles" label={t.tiles} href={to('agents', 'terminal')} />{/if}
      {#if !its}<Button sign="more" label={f.moreFor(called)} aria-haspopup="menu" onclick={(e) => menuAt(e, agentMenu, name)} />{/if}
    </div>
    <div class="tries"><Tries tries={crewOf(name)?.tries} /></div>
    <div class="fills" data-testid="agent-screen">
      {#key name}{#if its}<WsItselfWork {node} refused={live.refused} />{:else}<WsAgentWork {name} session={one} sessions={live.shown} {node} refused={live.refused} />{/if}{/key}
    </div>
  </div>
{/if}

<style>
  .all { overflow-y: auto; padding: var(--s4) var(--side) var(--s6); }
  .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr)); gap: var(--s3); margin: 0; padding: 0; list-style: none; }
  .tile { position: relative; display: flex; flex-direction: column; min-width: 0; height: 305px; box-sizing: border-box; overflow: hidden; border: 1px solid var(--line); border-radius: var(--round); background: var(--ground); }
  .tile a { position: absolute; inset: 0; z-index: 1; border-radius: var(--round); }
  .tile a:focus-visible { outline: var(--size-ring) solid var(--sun); outline-offset: -3px; }
  @media (hover: hover) { .tile:hover { border-color: var(--sun); } }
  p { margin: 0; }
  .strip { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s2); min-width: 0; box-sizing: border-box; min-height: 40px; padding: 0 var(--s3); border-block-end: 1px solid var(--line); background: var(--tint); }
  .large .strip { min-height: var(--size-tap); padding-inline: var(--side); }
  .name { flex: 0 1 auto; overflow: hidden; font-weight: var(--w-strong); text-overflow: ellipsis; white-space: nowrap; }
  .under { flex: 1 1 0; min-width: 0; overflow: hidden; color: var(--soft); font-size: var(--small); text-overflow: ellipsis; white-space: nowrap; }
  .runs { flex: 0 1 auto; max-width: 45%; overflow: hidden; color: var(--soft); font-size: var(--tiny); text-overflow: ellipsis; white-space: nowrap; }
  i { flex: 0 0 auto; box-sizing: border-box; width: 10px; height: 10px; border: 2px solid var(--edge); border-radius: 50%; }
  i.works { border-color: var(--sea); background: var(--sea); }
  i.needs { border-color: var(--red); background: var(--red); }
  /* The terminal as it is, smaller: about eighty letters stand in one line of a tile. */
  .screen { --less: 0.6; flex: 1; min-height: 0; overflow: hidden; background: var(--term-ground, #101418); }
  .small { width: calc(100% / var(--less)); height: calc(100% / var(--less)); transform: scale(var(--less)); transform-origin: 0 0; }
  .small > :global(*) { height: 100%; }
  .did { flex: 1; min-height: 0; overflow: hidden; padding: var(--s3); }
  .theirs { color: var(--soft); font-size: var(--small); }
  .now { flex: 0 0 auto; padding: var(--s1) var(--s3); overflow: hidden; color: var(--soft); font-size: var(--small); text-overflow: ellipsis; white-space: nowrap; }
  .now.needs { border-block-start: 1px solid var(--line); color: var(--red); font-weight: var(--w-strong); }
  .large { display: flex; flex-direction: column; min-height: 0; }
  .fills { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .fills > :global(*) { flex: 1; min-height: 0; }
  .tries { flex: 0 0 auto; padding: 0 var(--side); }
  .tries:has(:global(li)) { padding-block: var(--s2); }
  .about { max-width: 40rem; }
  .files { display: flex; flex-direction: column; height: min(36rem, 70vh); border: 1px solid var(--line); border-radius: var(--round); overflow: hidden; }
  .files > :global(*) { flex: 1; min-height: 0; }
</style>
