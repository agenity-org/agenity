<!--
  Room: the Team room of a project: who waits for whom and since when, and below it what its agents write each other, and what a person writes among them.

    only   the number of a ticket: only what names it, 0 for all
-->
<script>
  import TeamTranscript from '../TeamTranscript.svelte';
  import { asksAt, asksOf, followAsks } from '../../lib/asks.svelte.js';
  import { go, here, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { choose, project, projectName } from '../../lib/project.svelte.js';
  import { long } from '../../words/state.js';
  import { w } from '../../words/index.js';
  let { only = 0 } = $props();
  const t = w.waits, FEW = 3;
  const one = $derived(here.project || project.now), path = $derived(one ? asksAt(one) : '');
  $effect(() => (path ? followAsks(path) : undefined));
  const open = $derived((path && asksOf(path)?.value?.open) || []);
  let now = $state(Date.now());
  $effect(() => { const each = setInterval(() => (now = Date.now()), 30_000); return () => clearInterval(each); });
</script>

<TeamTranscript bare {only} onall={() => go(to('agents', 'room'))} team={here.project} known={live.teams} sessions={live.sessions} onteam={(name) => choose(name, { replace: true })}>
  {#snippet above()}
    {#if open.length && !only}
      <div class="waits" data-testid="room-waits">
      <ul role="list" aria-label={w.agents.waits}>
        {#each open.slice(0, FEW) as a (a.id)}<li><strong>{t.waits(projectName(a.from), projectName(a.to))}</strong> <span class="what">{a.what}</span> <span class="since">{t.since(long(Math.max(0, now - new Date(a.at))))}</span></li>{/each}
      </ul>
      <a href={to('waits')}>{open.length > FEW ? w.agents.waitsAll(open.length) : w.agents.look}</a>
      </div>
    {/if}
  {/snippet}
</TeamTranscript>

<style>
  .waits { flex: 0 0 auto; container: waits / inline-size; display: flex; align-items: center; gap: var(--s4); padding: var(--s1) var(--side); border-block-end: 1px solid var(--line); background: var(--tint); }
  ul { flex: 1; min-width: 0; margin: 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: baseline; gap: 0 var(--s3); padding-block: var(--s2); overflow-wrap: anywhere; }
  li + li { border-block-start: 1px solid var(--line); }
  span { color: var(--soft); font-size: var(--small); }
  .what { grid-row: 2; grid-column: 1 / -1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  @container waits (min-width: 640px) { li { grid-template-columns: minmax(0, 2fr) minmax(0, 3fr) 9rem; } .what { grid-row: auto; grid-column: auto; } .since { text-align: end; } }
  a { flex: none; display: inline-flex; align-items: center; min-height: var(--size-tap); color: inherit; font-weight: var(--w-strong); text-underline-offset: 3px; }
</style>
