<!-- Board: the tickets of one project. A ticket in the address is shown on it. -->
<script>
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import WidgetKanban from '../components/v08/widgets/WidgetKanban.svelte';
  import { here, to } from '../lib/here.svelte.js';
  import { isPast } from '../lib/moment.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { project } from '../lib/project.svelte.js';
  import { want } from '../lib/work.svelte.js';
  import { w } from '../words/index.js';
  import { newWork } from './does.svelte.js';
  import Head from './Head.svelte';
  const f = w.frame, at = $derived(project.first), repo = $derived(at?.repo_url || at?.github_url || '');

  let list = $state();
  const asked = $derived(here.place === 'ticket' ? Number(here.what) || 0 : 0);
  $effect(() => { if (asked && repo) want({ agent: at.name, repo, ticket: asked }); });
</script>

<Head title={f.board} about>{#snippet actions()}{#if repo && !isPast()}<Button onclick={() => list?.again()}>{f.loadTickets}</Button>{/if}{/snippet}</Head>
{#if repo}
  <div class="board"><WidgetKanban bind:this={list} agent={at} sessions={live.sessions} team={project.now} titled={false} /></div>
{:else if project.now}
  <div class="none"><Empty title={f.noBoard}>{f.noBoardWhy}{#snippet action()}<Button href={to('settings', 'accounts')}>{f.accounts}</Button>{/snippet}</Empty></div>
{:else if live.known}
  <div class="none"><Empty title={f.noWork}>{f.noWorkWhy}{#snippet action()}<Button full onclick={newWork}>{f.newWork}</Button>{/snippet}</Empty></div>
{/if}

<style>
  .board { flex: 1; min-height: 0; }
  .none { padding: var(--s5) var(--side); overflow-y: auto; }
</style>
