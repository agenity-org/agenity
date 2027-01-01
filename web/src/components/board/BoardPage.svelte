<!--
  BoardPage: the tickets of one project (docs/adr/0067). Backlog has all of them in the order in which they come, Sprint the columns, Pipeline what is on
  its way to its proof, Estimate what has no points. The sheet of a ticket lies over whatever page one is at (Dashboardws). An earlier moment
  has one picture: how the columns stood then.

    project   its name, "default" for agents without one, '' while there is none
    tab, id   from the address: #/board/estimate/12
    onwork    begins new work
-->
<script>
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Page from '../../parts/Page.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { openOf, partOf } from '../../lib/backlog.js';
  import { askBoard, boardAt, boardOf, followBoard, nameOf } from '../../lib/board.svelte.js';
  import { here, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { project as now } from '../../lib/project.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { openTicket } from '../../lib/ticket.svelte.js';
  import { w as words } from '../../words/index.js';
  import OneMoment from '../state/OneMoment.svelte';
  import PastBoard from '../state/PastBoard.svelte';
  import Backlog from './Backlog.svelte';
  import Estimate from './Estimate.svelte';
  import NewTicket from './NewTicket.svelte';
  import Pipeline from './Pipeline.svelte';
  import SprintTab from './SprintTab.svelte';

  let { project = '', tab = 'backlog', id = '', onwork = () => {} } = $props();
  const f = words.frame, w = words.board, TABS = { backlog: Backlog, sprint: SprintTab, pipeline: Pipeline, estimate: Estimate };
  const at = $derived(now.first), repo = $derived(at?.repo_url || at?.github_url || '');
  // Agents without a project have each a repository of their own.
  const of = $derived(project && project !== 'default' ? { project } : { project: 'default', agent: at?.name });

  // Who looks at what is done wants all of it. While it comes, the page keeps what it has.
  const every = $derived(tab === 'backlog' && ['done', 'all'].includes(here.asks.show));
  const path = $derived(isPast() ? '' : boardAt(repo, every));
  $effect(() => followBoard(path));
  const is = $derived(boardOf(path) ?? (every ? boardOf(boardAt(repo)) : null)), table = $derived(is?.value);

  const count = $derived(table ? { backlog: openOf(table.backlog), sprint: table.sprint_columns?.reduce((n, c) => n + c.tickets, 0), estimate: partOf(table.backlog, 'unsized').tickets } : {});
  // A tab begins without what the last one was searched by.
  const bare = $derived(!!table && !table.cards.length && !table.left_out && !table.epics.length); // each tab but the Pipeline would say the same: there is no ticket
  const tabs = $derived(repo && !isPast() ? Object.keys(TABS).filter((one) => !bare || one === 'backlog' || one === 'pipeline').map((one) => ({ id: one, label: w.tabs[one], href: to('board', one, '', {}), count: count[one] })) : []);
  const Shown = $derived(TABS[tab] ?? Backlog);
  const onopen = (number, title = '', step = '') => openTicket({ ...of, number }, title, step);
  let makes = $state(false);
  const orders = $derived(mayIn(of.project, 'work.order')); // who only looks at a project is offered nothing that it would refuse
</script>

<OneMoment>
  <Page title={f.board} {tabs} tab={TABS[tab] ? tab : 'backlog'} fits={isPast()} wide={isPast()} data-testid="board-page">
    {#snippet actions()}{#if table && orders && !isPast()}<Button sun sign="plus" onclick={() => (makes = true)}>{w.newOne}</Button>{/if}{/snippet}
    {#if !repo && project}
      <Empty title={f.noBoard}>{f.noBoardWhy}{#snippet action()}<Button href={to('connectors')}>{words.connectors.title}</Button>{/snippet}</Empty>
    {:else if !repo}
      {#if live.known}<Empty title={f.noWork}>{f.noWorkWhy}{#snippet action()}<Button full onclick={onwork}>{f.newWork}</Button>{/snippet}</Empty>
      {:else}<Waiting what={w.theBoard} rows={8} />{/if}
    {:else if isPast()}
      <PastBoard team={of.project === 'default' ? '' : of.project} />
    {:else if !table && is?.failed}
      <Trouble title={w.failed} why={is.failed} onagain={() => askBoard(path)} />
    {:else if !table}
      <Waiting what={w.theBoard} rows={8} />
    {:else}
      {#if is.failed}<p class="old" role="status">{w.notFresh(is.at)}</p>
      {:else if table.error}<p class="old" role="status">{w.noServer(table.server, table.as_of && new Date(table.as_of), table.error)}</p>
      {:else}<AsOf of={path} at={is.at} />{/if}
      {#if bare && tab !== 'pipeline'}
        <Empty title={w.noTickets}>{w.noTicketsWhy}{#snippet action()}{#if orders}<Button onclick={() => (makes = true)}>{w.newTicket}</Button>{/if}{/snippet}</Empty>
      {:else}{#key repo}<Shown {repo} {of} {table} {id} {onopen} name={nameOf(repo, of.project)} />{/key}{/if}
    {/if}
  </Page>
</OneMoment>
{#if makes}<NewTicket {repo} epics={table?.epics ?? []} epic={here.asks.by === 'epic' ? Number(here.asks.epic) || 0 : 0} onclose={(number, title) => { makes = false; if (number) onopen(number, title); }} />{/if}

<style>
  .old { margin-bottom: var(--s3); color: var(--soft); font-size: var(--small); max-width: 60rem; }
</style>
