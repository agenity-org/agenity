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
      <ul role="list" aria-label={w.agents.waits} data-testid="room-waits">
        {#each open.slice(0, FEW) as a (a.id)}<li><p><strong>{t.waits(projectName(a.from), projectName(a.to))}</strong> <span>{t.since(long(Math.max(0, now - new Date(a.at))))}</span></p><p class="what">{a.what}</p></li>{/each}
        <li class="all"><a href={to('waits')}>{open.length > FEW ? w.agents.waitsAll(open.length) : w.agents.look}</a></li>
      </ul>
    {/if}
  {/snippet}
</TeamTranscript>

<style>
  ul { flex: 0 0 auto; display: grid; gap: var(--s1); margin: 0; padding: var(--s2) var(--side); border-block-end: 1px solid var(--line); background: var(--tint); list-style: none; }
  p { margin: 0; overflow-wrap: anywhere; }
  span, .what { color: var(--soft); font-size: var(--small); }
  .what { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: inherit; font-weight: var(--w-strong); text-underline-offset: 3px; }
</style>
