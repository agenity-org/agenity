<!--
  SprintTab: the sprint that runs, what the last ones brought, and the columns of the board (docs/adr/0035 and 0067). A sprint is a stretch of the clock
  and nothing waits for it. Where there is none, the columns stand alone and hold every ticket.

    repo, of, table, onopen, name   see Backlog and BoardPage
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Of from '../../parts/Of.svelte';
  import Tile from '../../parts/Tile.svelte';
  import { courseOf, follow } from '../../lib/courses.svelte.js';
  import { unitOf } from '../../lib/course.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { offers } from '../../lib/filter.svelte.js';
  import { here } from '../../lib/here.svelte.js';
  import { ended, unpackSprints } from '../../lib/sprints.js';
  import { openOf } from '../../lib/backlog.js';
  import { w as words } from '../../words/index.js';
  import Bars from '../state/Bars.svelte';
  import SprintChoice from '../state/SprintChoice.svelte';
  import SprintSheet from '../state/SprintSheet.svelte';
  import Board from './Board.svelte';

  let { repo, of, table, name = '', onopen = () => {} } = $props();
  const w = words.sprint, b = words.board, FEW = 6;
  const team = $derived(of.project === 'default' ? '' : of.project); // agents without a project have no sprints
  $effect(() => follow(team));
  const course = $derived(courseOf(team)?.course), is = $derived(course?.sprints), unit = $derived(course ? unitOf(course) : 'point');
  const one = $derived(table.sprint ? unpackSprints({ all: [table.sprint] }).all[0] : null), over = $derived(ended(is));
  const title = (n) => table.cards.find((c) => c.number === n)?.title || course?.byNumber.get(n)?.title || b.ticket(n);

  const every = $derived(here.asks.columns === 'every'); // the columns have only what the sprint has, or every ticket
  offers(() => (table.sprint_columns ? [{ id: 'columns', label: b.itsTickets, usual: 'sprint', options: Object.entries(b.inSprint).map(([id, label]) => ({ id, label })) }] : []));
  let many = $state(false), read = $state.raw(null), chooses = $state(false);
  const bars = $derived((many ? over : over.slice(0, FEW)).map((s) => ({
    id: s.from, name: w.span(s, Date.now()), value: s.proven, says: w.brought(s, unit), more: w.result(s, unit), parts: w.kinds.map(([kind]) => [kind, s[kind]]), onclick: () => (read = s),
  })));
</script>

<div class="all" data-testid="sprint">
  {#if one || is}
    <div class="two">
      {#snippet length()}{#if is && mayIn(of.project, 'work.order')}<Button onclick={() => (chooses = true)}>{is.off ? w.switchOn : w.howLong}</Button>{/if}{/snippet}
      <Tile title={one ? b.when_('now', one.until) : w.now} act={length}>
        <div class="in">
          {#if one?.promise}
            <Of n={one.kept} all={one.promise} unit={(n) => w.promises(n, unit)} />
            {#if one.goal}<p><b>{w.goal}:</b> <button type="button" class="link" onclick={() => onopen(one.goal, title(one.goal))}>{title(one.goal)}</button></p>{/if}
          {:else}<p>{one ? w.first(one, unit) : is.off ? w.off : w.none(openOf(table.backlog))}</p>{/if}
          {#if one?.added.length || one?.back.length}<p>{[w.cameIn(one, unit), w.cameBack(one, unit)].filter(Boolean).join(' ')}</p>{/if}
          {#if one}<p class="soft">{w.nothingWaits}</p>{/if}
        </div>
      </Tile>
      {#if over.length}
        <Tile title={w.past}>
          <Bars label={w.past} {bars} kinds={w.kinds} />
          {#if !many && over.length > FEW}<Button onclick={() => (many = true)}>{w.more(over.length)}</Button>{/if}
        </Tile>
      {/if}
    </div>
  {/if}
  <div class="columns"><Board {repo} project={name} bare inSprint={!every} onopen={(card) => onopen(card.number, card.title)} /></div>
</div>

{#if read}<SprintSheet sprint={read} {course} {unit} {title} onticket={(n) => { read = null; onopen(n, title(n)); }} onclose={() => (read = null)} />{/if}
{#if chooses}<SprintChoice {team} {is} onclose={() => (chooses = false)} />{/if}

<style>
  .all { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  .two { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(22rem, 100%), 1fr)); align-items: start; gap: var(--s3); }
  .in { display: grid; gap: var(--s2); }
  .soft { color: var(--soft); font-size: var(--small); }
  .in p:has(.link) { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s2); }
  .link { min-height: var(--size-tap); padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: start; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  /* The columns hold what is long, not the page: one drags a card without the page moving away under it. */
  .columns { height: max(24rem, calc(100dvh - 19rem)); }
  @media (max-width: 719px) { .columns { height: max(24rem, calc(100dvh - 21rem)); } }
  .columns :global(.whole) { --side: 0px; }
  .columns :global(.board) { padding-inline: 0; }
  /* Where a card is set aside is in sight however far down the page is. */
  .columns :global(.aside) { position: sticky; inset: auto 0 var(--s2); margin-top: -72px; }
</style>
