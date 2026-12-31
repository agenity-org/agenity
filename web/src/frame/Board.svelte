<!-- Board: the tickets of one project (components/board). The sheet of a ticket lies over whatever place one is at (Dashboardws). -->
<script>
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import Tickets from '../components/board/Board.svelte';
  import OneMoment from '../components/state/OneMoment.svelte';
  import { nameOf } from '../lib/board.svelte.js';
  import { to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { project } from '../lib/project.svelte.js';
  import { openTicket } from '../lib/ticket.svelte.js';
  import { w } from '../words/index.js';
  import { newWork } from './does.svelte.js';
  import Head from './Head.svelte';
  const f = w.frame, at = $derived(project.first), repo = $derived(at?.repo_url || at?.github_url || '');
  // Agents without a project have each a repository of their own.
  const of = $derived(project.now && project.now !== 'default' ? { project: project.now } : { project: 'default', agent: at?.name });
</script>

<OneMoment>
<Head title={f.board} about />
{#if repo}
  <div class="board">{#key repo}<Tickets {repo} {...of} title={project.now ? '' : nameOf(repo, of.project)} onopen={(card) => openTicket({ ...of, number: card.number }, card.title)} />{/key}</div>
{:else if project.now}
  <div class="none"><Empty title={f.noBoard}>{f.noBoardWhy}{#snippet action()}<Button href={to('settings', 'accounts')}>{f.accounts}</Button>{/snippet}</Empty></div>
{:else if live.known}
  <div class="none"><Empty title={f.noWork}>{f.noWorkWhy}{#snippet action()}<Button full onclick={newWork}>{f.newWork}</Button>{/snippet}</Empty></div>
{/if}
</OneMoment>

<style>
  .board { flex: 1; min-height: 0; }
  .none { padding: var(--s5) var(--side); overflow-y: auto; }
</style>
