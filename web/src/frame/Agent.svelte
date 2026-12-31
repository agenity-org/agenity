<!--
  Agent: one agent. Its terminal fills the page; the files it changed and what is known of it are one step beside it. On a phone the others
  stand in a strip above, so that each terminal is one tap away.
-->
<script>
  import Face from '../components/chat/Face.svelte';
  import Tries from '../components/Tries.svelte';
  import CalmInspector from '../components/calm/CalmInspector.svelte';
  import WsAgentWork from '../components/ws/WsAgentWork.svelte';
  import WsChanges from '../components/ws/WsChanges.svelte';
  import WsItselfDetails from '../components/ws/WsItselfDetails.svelte';
  import WsItselfWork from '../components/ws/WsItselfWork.svelte';
  import { paneAgents } from '../components/ws/layoutWs.js';
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import { doesNow, faceOf } from '../lib/agent.js';
  import { calledOf, chatOf } from '../lib/chats.svelte.js';
  import { crewOf, followCrew } from '../lib/crew.svelte.js';
  import { go, here, stays, to } from '../lib/here.svelte.js';
  import { ITSELF, isItself, seenItself } from '../lib/itself.svelte.js';
  import { live, onAgents } from '../lib/live.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { w } from '../words/index.js';
  import Asked from './Asked.svelte';
  import { agentMenu, menuAt } from './does.svelte.js';
  import Head from './Head.svelte';
  import { sees } from './last.svelte.js';
  import { beside, showTalk } from './leads.svelte.js';

  const f = w.frame;
  $effect(followCrew);
  const name = $derived(here.under.what), part = $derived(here.under.part), its = $derived(isItself(name));
  const session = $derived(its ? seenItself() : live.shown.find((s) => s.name === name));
  $effect(() => { if (session) sees(name); });
  // Its name changes when a person gives it another one, or a lead hands over: the address goes with it.
  $effect(() => onAgents(({ renamed }) => { if (renamed.has(name)) go(to('agent', renamed.get(name), part), { replace: true }); }));

  const called = $derived(calledOf(name, true));
  const node = $derived({ id: 'agent', kind: 'leaf', widget: 'terminal', config: { agent: name } });
  const now = $derived(!session ? null : its ? { says: '' } : doesNow(session, f));
  const others = $derived([...(seenItself() ? [ITSELF] : []), ...paneAgents(live.sessions)]);
  let strip = $state();
  $effect(() => { name; strip?.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' }); });
</script>

{#snippet who()}
  {#if session}<Face chat={its ? session : faceOf(session)} size={36} />{/if}
  <div class="who"><h1>{part === 'files' ? f.filesOf(called) : called}</h1>{#if now?.says && !part}<p class:needs={now.needs}>{now.says}</p>{/if}</div>
{/snippet}

<Head name={who} back={part ? { to: to('agent', name), name: f.screen } : { to: to('team'), name: f.team }}>
  {#snippet actions()}
    {#if session}
      {#if !beside() && chatOf(name)}<Button onclick={() => showTalk(name)}>{f.talk}</Button>{/if}
      {#if !its && size.rail}<Button href={to('team', 'now', session.agent_id || session.id)}>{w.team.one.did}</Button>{/if}
      {#if !its}<Button href={to('agent', name, 'files')} aria-current={part === 'files' ? 'page' : undefined}>{f.files}</Button>{/if}
      <Button href={to('agent', name, 'about')} aria-current={part === 'about' ? 'page' : undefined}>{f.about}</Button>
      <Button sign="more" label={f.moreFor(called)} aria-haspopup="menu" onclick={(e) => menuAt(e, agentMenu, name)} />
    {/if}
  {/snippet}
</Head>
{#if !size.rail && !part && others.length > 1}
  <nav class="strip" aria-label={f.agentsHere} bind:this={strip} data-testid="agents-strip">
    {#each others as o (o)}<a href={to('agent', o)} aria-current={o === name ? 'page' : undefined}><Face chat={chatOf(o) || { name: o, itself: isItself(o) }} size={24} />{calledOf(o, true)}</a>{/each}
  </nav>
{/if}

{#if !session}
  {#if live.known}<div class="none"><Empty title={f.gone(name)}>{f.goneWhy}{#snippet action()}<Button href={to('team')}>{f.toTeam}</Button>{/snippet}</Empty></div>{/if}
{:else if part === 'files'}
  <div class="fills"><WsChanges agent={name} running={!session.exited && session.live !== false} sessions={live.shown} onpick={(n) => go(to('agent', n, 'files'))} /></div>
{:else if part === 'about'}
  <div class="about" {@attach stays('about')}>
    <div class="known">{#if its}<WsItselfDetails named={false} />{:else}<CalmInspector boundSession={session} sessions={live.shown} named={false} />{/if}</div>
    <Asked {name} />
  </div>
{:else}
  <div class="tries"><Tries tries={crewOf(name)?.tries} /></div>
  <div class="fills" data-testid="agent-screen">
    {#key name}{#if its}<WsItselfWork {node} refused={live.refused} />{:else}<WsAgentWork {name} {session} sessions={live.shown} {node} refused={live.refused} />{/if}{/key}
  </div>
{/if}

<style>
  .who { min-width: 0; }
  h1 { margin: 0; font-size: var(--name); font-weight: var(--w-head); line-height: 1.2; overflow-wrap: anywhere; }
  .who p { margin: 0; color: var(--soft); font-size: var(--small); line-height: 1.3; }
  .who .needs { color: var(--red); font-weight: var(--w-strong); }
  .fills { flex: 1; min-height: 0; display: flex; flex-direction: column; border-top: 1px solid var(--line); }
  .fills > :global(*) { flex: 1; min-height: 0; }
  .tries { flex: 0 0 auto; padding: 0 var(--side); }
  .tries:has(:global(li)) { padding-bottom: var(--s2); }
  .about { flex: 1; min-height: 0; overflow-y: auto; padding: 0 var(--side) var(--s6); }
  .known { max-width: 40rem; }
  .none { padding: var(--s5) var(--side); }
  .strip { flex: 0 0 auto; display: flex; gap: var(--s2); padding: 0 var(--side) var(--s2); overflow-x: auto; scrollbar-width: none; }
  .strip a { flex: 0 0 auto; display: inline-flex; align-items: center; gap: 6px; min-height: var(--size-tap); padding: 0 12px 0 6px; border: 1px solid var(--line); border-radius: 22px; color: var(--ink); font-size: var(--small); text-decoration: none; }
  .strip [aria-current] { border: 2px solid var(--ink); font-weight: var(--w-strong); }
</style>
