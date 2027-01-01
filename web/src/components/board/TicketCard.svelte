<!--
  TicketCard: a ticket on the board. It is a link to its sheet, so it can be opened in another tab and sent;
  a plain tap opens the sheet over the page. Only what this person has to do makes it red.

    card      as GET /api/v1/kanban has it
    href      the address of its sheet
    meant     the person was led to it
    onopen
-->
<script module>
  import { waitsForMe } from '../../lib/board.svelte.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { long } from '../../words/state.js';
  import w from '../../words/board.js';
  import once from '../../words/once.js';

  /** Who works on it or whom it waits for, "" where there is no such thing to say. */
  export function whoHas(card) {
    if (card.moves) return w.beingMoved;
    if (card.held?.reds) return w.held(card.held.reds, card.held.by && calledOf(card.held.by));
    if (card.held?.place) return `${once.waits(card.held.place)}, #${card.held.anew}`;
    if (card.held?.test) return w.testFirst(calledOf(card.held.test));
    if (card.elsewhere?.length) return w.waitsElsewhere([...new Set(card.elsewhere.map((e) => projectName(e.project)))], long(Math.max(0, Date.now() - Date.parse(card.elsewhere[0].since))));
    if (card.waits_for) return w.waitsFor(calledOf(card.waits_for));
    if (card.column === 'built' && card.asked && !waitsForMe(card)) return w.looksAt(calledOf(card.asked));
    if (card.column !== 'work') return '';
    return card.agent ? w.worksAt(calledOf(card.agent)) : card.handed ? w.handedIn : '';
  }
</script>

<script>
  import Card from '../../parts/Card.svelte';
  import KindSign from '../../parts/KindSign.svelte';
  let { card, href, meant = false, onopen = () => {}, ...rest } = $props();

  const mine = $derived(waitsForMe(card));
  const more = $derived(whoHas(card));
  function opens(e) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return; // into another tab
    e.preventDefault();
    onopen();
  }
</script>

<div class="at" class:meant>
  <Card title={card.title || w.ticket(card.number)} {href} onclick={opens} needs={mine} data-ticket={card.number} data-testid="ticket-card" {...rest}>
    <span class="line"><span class="is"><KindSign kind={card.kind} type={w.type(card.type)} named /> <span class="no">#{card.number}</span></span><span>{card.own ? w.own : card.guessed ? w.noSize : w.points(card.points)}</span></span>
    {#if mine && !card.moves}<span class="mine">{w.waitsForYou}</span>{:else if more}<span class="more">{more}</span>{/if}
  </Card>
</div>

<style>
  .at :global(.card) { padding: 11px 12px; cursor: pointer; -webkit-touch-callout: default; }
  .at :global(.title) { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 4; line-clamp: 4; overflow: hidden; }
  .line { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 0 var(--s2); font-variant-numeric: tabular-nums; }
  .is { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s1); }
  .no { white-space: nowrap; }
  .more { display: block; }
  .mine { display: block; color: var(--red); font-weight: var(--w-strong); }
  @container board (min-width: 640px) and (max-width: 1019px) {
    .at :global(.card) { padding: 9px 8px; }
    .at :global(.title) { font-size: .9375rem; hyphens: auto; hyphenate-limit-chars: 11 4 4; -webkit-hyphenate-limit-before: 5; -webkit-hyphenate-limit-after: 5; -webkit-line-clamp: 5; line-clamp: 5; }
  }
  .meant :global(.card) { box-shadow: 0 0 0 var(--size-ring) var(--ink); }
</style>
