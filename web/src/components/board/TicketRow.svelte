<!--
  TicketRow: a ticket in the backlog: its place in the order, its kind, what it is, its epic, its points and where it is. The whole row is a link to its
  sheet. Only what this person has to do is red.

    card      as GET /api/v1/kanban has it
    href      the address of its sheet
    epic      the name of its epic, undefined where it stands under it already
    when      also says when it comes, where the head above does not
    sprint    a sprint runs
    onopen
-->
<script module>
  import { waitsForMe } from '../../lib/board.svelte.js';
  import w from '../../words/board.js';
  import { whoHas } from './TicketCard.svelte';
  const PLAIN = ['wishes', 'ready'];
</script>

<script>
  import KindSign from '../../parts/KindSign.svelte';
  import { plain } from '../../lib/here.svelte.js';
  let { card, href, epic = undefined, when = false, sprint = false, onopen = () => {}, ...rest } = $props();
  const mine = $derived(waitsForMe(card) && !card.moves);
  const comes = $derived(when ? (sprint ? w.comes : w.comesAlone)[card.when] ?? '' : '');
  const is = $derived(mine ? w.waitsForYou : whoHas(card) || (PLAIN.includes(card.column) ? comes : w.column(card.column)));
</script>

<li>
  <a class="row" class:with={epic !== undefined} {href} onclick={(e) => { if (!plain(e)) return; e.preventDefault(); onopen(card.number, card.title); }} data-ticket={card.number} data-testid="ticket-row" {...rest}>
    <span class="rank" aria-hidden="true">{card.rank || ''}</span>
    <KindSign kind={card.kind} type={w.type(card.type)} />
    <span class="title"><b>{card.title || w.ticket(card.number)}</b> <span class="no">#{card.number}</span></span>
    {#if epic !== undefined}<span class="epic">{epic}</span>{/if}
    <span class="points">{#if card.guessed}<span aria-hidden="true">–</span><span class="heard">{w.noSize}</span>{:else}{w.say(card.points)} <span class="heard">{w.unitOf(card.points)}</span>{/if}</span>
    <span class="is" class:mine>{is}</span>
  </a>
</li>

<style>
  li { border-bottom: 1px solid var(--line); }
  .row { display: grid; grid-template-columns: 2.25rem 1.75rem minmax(0, 1fr) 3rem minmax(0, 11rem); align-items: center; gap: 0 var(--s3); min-height: 45px; padding: var(--s2) var(--s3); color: inherit; text-decoration: none; }
  .with { grid-template-columns: 2.25rem 1.75rem minmax(0, 1fr) minmax(0, 11rem) 3rem minmax(0, 11rem); }
  @media (hover: hover) { .row:hover { background: var(--tint); } .row:hover b { text-decoration: underline; text-underline-offset: 3px; } }
  .row:focus-visible { outline-offset: -3px; }
  .rank, .no, .epic, .is { color: var(--soft); font-size: var(--small); }
  .rank, .points { font-variant-numeric: tabular-nums; }
  .title { min-width: 0; overflow-wrap: anywhere; }
  .no { white-space: nowrap; }
  .epic { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .points { font-weight: var(--w-strong); text-align: end; }
  .is { overflow-wrap: anywhere; }
  .mine { color: var(--red); font-weight: var(--w-strong); }
  /* On a phone the title has the row, and under it where the ticket is. */
  @container backlog (max-width: 719px) {
    .row, .with { grid-template-columns: 1.5rem minmax(0, 1fr) max-content; gap: 2px var(--s2); padding-inline: 0; }
    .rank, .epic { display: none; }
    .is { grid-column: 2 / -1; }
    .is:empty { display: none; }
    .title { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; }
  }
</style>
