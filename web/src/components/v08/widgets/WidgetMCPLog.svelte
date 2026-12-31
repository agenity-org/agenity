<!--
  WidgetMCPLog: what the agents did with the tools of Agenity (a verdict, a note, a message to a person), newest first, out of the
  events of the daemon. For who wants to know which agent called what; it can be searched by any word in it.
    events   as they come from GET /api/v1/events
-->
<script>
  import { w } from '../../../words/index.js';
  const a = w.agent;
  let { events } = $props();
  let filter = $state('');

  const MCP_KINDS = new Set([
    'scorecard', 'verdict', 'note', 'alert_human', 'review_axis',
    'prompt_poke', 'shepherd_handoff', 'shepherd_kickoff_retry',
    'template_applied', 'pause', 'unpause',
  ]);

  let filtered = $derived.by(() => {
    const f = (filter || '').trim().toLowerCase();
    return (events || [])
      .filter(e => MCP_KINDS.has(e.kind) || (e.actor && e.actor !== 'runtime' && e.actor !== 'operator'))
      .filter(e => !f || [e.kind, e.actor, e.body].join(' ').toLowerCase().includes(f))
      .slice(-200).reverse();
  });
</script>

<div class="log">
  <header>
    <h2>{a.toolLog} <small>{filtered.length}</small></h2>
    <input type="search" bind:value={filter} placeholder={a.filterEvents} aria-label={a.filterEvents} />
  </header>
  <ul>
    {#each filtered as e}<li><span>{(e.at || '').slice(11, 19)}</span><b>{e.kind}</b><b>{e.actor}</b><span class="what">{e.body}</span></li>
    {:else}<li>{a.noEventLike}</li>{/each}
  </ul>
</div>

<style>
  .log { display: flex; flex-direction: column; height: 100%; overflow: hidden; }
  header { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); padding: var(--s2) var(--s3); border-bottom: 1px solid var(--line); }
  h2 { margin: 0; font-size: var(--name); }
  small { font-size: var(--small); font-weight: var(--w-text); color: var(--soft); }
  input { flex: 1 1 12rem; min-width: 0; min-height: var(--size-tap); padding: 0 var(--s3); border: var(--size-stroke) solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font: inherit; }
  ul { flex: 1; margin: 0; padding: 0; overflow-y: auto; list-style: none; }
  li { display: flex; flex-wrap: wrap; gap: 0 var(--s3); padding: var(--s2) var(--s3); border-bottom: 1px solid var(--line); font-size: var(--small); color: var(--soft); }
  b { color: var(--ink); font-weight: var(--w-strong); }
  .what { flex: 1 1 14rem; min-width: 0; overflow-wrap: anywhere; }
</style>
