<!--
  Paused: that a project is paused, by whom and since when (docs/adr/0083). Of all projects it names each one that is. Nothing stands here while all of them
  go on. Where it is paused, the page Agents, somebody lets it go on.

    project   '' for all of them
-->
<script>
  import { to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { pausedSince } from '../../lib/pause.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { w } from '../../words/index.js';

  let { project = '' } = $props();
  const all = $derived(live.teams.filter((t) => t.paused && (!project || t.name === project)));
</script>

{#each all as t (t.name)}
  <p role="status" data-testid="paused">{#if project}{pausedSince(t.paused)}.{:else}<a href={to('agents', '', '', { project: t.name })}>{projectName(t.name)}</a>: {w.agents.inWords(pausedSince(t.paused))}.{/if}</p>
{/each}

<style>
  p { margin: 0; }
  a { display: inline-block; min-height: var(--size-tap); line-height: var(--size-tap); font-weight: var(--w-strong); color: inherit; }
</style>
