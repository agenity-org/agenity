<!--
  Board: the tickets of a project by where they stand, with the points of each column. A tap on a card opens
  the ticket; a card can be put into another column by hand, and from the keyboard with the menu of the card
  (the menu key, or Shift and F10) or out of the ticket. What the person puts under Proven is proven, by their word.

    repo      the address of its repository
    project   its name, "default" for agents without one
    agent     whose repository it is, only where there is no project
    title     its name above the board, "" where that stands there already
    bare      the page around it says what it is and how fresh: here are only its columns
    inSprint  only what the sprint has that runs
    onopen    (card): the person wants to read it
-->
<script>
  import { flushSync, tick, untrack } from 'svelte';
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Menu from '../../parts/Menu.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import PastBoard from '../state/PastBoard.svelte';
  import TicketCard from './TicketCard.svelte';
  import { askBoard, boardAt, boardOf, followBoard, put, shown, waitsForMe } from '../../lib/board.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import { to as addressOf } from '../../lib/ticket.svelte.js';
  import w from '../../words/board.js';
  import sprint from '../../words/sprint.js';

  let { repo, project, agent = '', title = w.board, bare = false, inSprint = false, onopen = () => {} } = $props();

  const orders = $derived(mayIn(project, 'work.order')); // who only looks at a project moves nothing
  let every = $state(false); // with each proven one
  const path = $derived(boardAt(repo, every));
  $effect(() => followBoard(path));
  // While all of them come, the page keeps those that it has.
  const is = $derived(boardOf(path) ?? (every ? boardOf(boardAt(repo)) : null)), table = $derived(is?.value);
  const now = $derived(shown(repo, table, inSprint && !!table?.sprint_columns));
  const columns = $derived(['wishes', 'ready', 'work', 'built', 'proven', 'parked'].map((id) => ({ id, cards: ordered(now.cards.filter((c) => c.column === id), id), ...now.sums[id] })));
  // With the tap that led here come the cards that one sees, and no others: 500 at once take a phone half a second. The rest follow a few at a
  // time, after each picture as many as leave the page free for a finger, and always in the column that has the fewest.
  let drawn = $state({}), sighted = $state(false); // by column: so many of its cards
  const lacks = $derived(columns.filter((c) => c.cards.length > (drawn[c.id] ?? 0)));
  $effect(() => {
    if (!sighted || !lacks.length) return;
    let after = 0;
    const next = requestAnimationFrame(() => { after = setTimeout(more); });
    return () => { cancelAnimationFrame(next); clearTimeout(after); };
  });
  function more() {
    const until = performance.now() + 8; // half a picture
    do {
      const { id } = lacks.reduce((a, b) => ((drawn[b.id] ?? 0) < (drawn[a.id] ?? 0) ? b : a));
      flushSync(() => { drawn[id] = (drawn[id] ?? 0) + 5; });
    } while (lacks.length && performance.now() < until);
  }
  /** Draws a card before its turn: somebody is led to it. */
  async function brings(number) {
    for (const c of columns) drawn[c.id] = Math.max(drawn[c.id] ?? 0, c.cards.findIndex((one) => one.number === number) + 1);
    await tick();
    return board?.querySelector(`[data-ticket="${number}"]`);
  }
  const nothing = $derived(!!table && !table.cards.length && !table.left_out);

  /** What waits for the person stands first, and of what is proven the newest. */
  function ordered(cards, id) {
    const mine = waitsForMe;
    return cards.sort((a, b) => mine(b) - mine(a) || (id === 'proven' ? b.updated.localeCompare(a.updated) : 0));
  }
  const cardOf = (number) => now.cards.find((c) => c.number === number);

  /** Looks again, now. */
  export const again = () => askBoard(path);

  // ─── moving ──────────────────────────────────────────────────────
  let held = $state(0), over = $state(''), menu = $state(null), refused = $state(null), board = $state();
  async function moves(number, to, byKey = false) {
    const card = cardOf(number);
    if (!card || card.column === to) return;
    refused = null;
    const there = async () => { if (byKey) (await brings(number))?.focus(); };
    const done = put(repo, number, to);
    there();
    try {
      const answer = await done;
      flash(w.moved(card.title, number, to, answer.column, answer.told));
    } catch (e) { refused = { title: w.notMoved(card.title), why: e.message }; }
    there();
  }
  function takes(e, number) {
    setTimeout(() => (held = number)); // a browser ends a drag at once when the page changes while it begins
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', `#${number}`);
  }
  function drops(e, id) {
    e.preventDefault();
    const number = held;
    held = 0; over = '';
    moves(number, id);
  }
  // Wishes and Ready are one place to put a card: which of the two it is follows from what the ticket says.
  function menuOf(e, card) {
    e.preventDefault();
    const box = e.currentTarget.getBoundingClientRect(), byKey = e.button !== 2 && !e.clientX;
    menu = {
      card, at: byKey || !e.clientX ? { x: box.left + 12, y: box.top + 12 } : { x: e.clientX, y: e.clientY },
      items: [
        { label: w.open, onpick: () => onopen(card) }, null,
        ...columns.filter((c) => c.id !== card.column && !(waits(c.id) && (waits(card.column) || c.id === 'wishes'))).map((c) => ({ label: w.moveTo(c.id), onpick: () => moves(card.number, c.id, true) })),
      ],
    };
  }
  const waits = (id) => id === 'wishes' || id === 'ready';

  // ─── to one card ─────────────────────────────────────────────────
  let meant = $state(0);
  /** Shows where a card is. */
  export async function shows(number) {
    meant = number;
    (await brings(number))?.scrollIntoView({ block: 'center', inline: 'center' });
    setTimeout(() => { if (meant === number) meant = 0; }, 2000);
  }
  // Where not all columns have room, as on a phone, the board opens at the one with something for the person.
  const LOW = 64; // no card is lower
  let opens = true;
  $effect(() => {
    if (!board || !opens) return;
    opens = false;
    const first = untrack(() => columns.find((c) => c.cards.some(waitsForMe)));
    const room = board.getBoundingClientRect();
    if (first && board.scrollWidth > board.clientWidth) { // to the side alone: the page stays where it is
      const col = board.querySelector(`[data-column="${first.id}"]`).getBoundingClientRect();
      board.scrollBy({ left: (col.left + col.right - room.left - room.right) / 2, behavior: 'instant' });
    }
    for (const c of board.querySelectorAll('[data-column]')) {
      const at = c.getBoundingClientRect();
      if (at.right > room.left && at.left < room.right) drawn[c.dataset.column] = Math.ceil(room.height / LOW);
    }
    sighted = true;
  });
  // A number in the team room shows its card, when both stand side by side.
  $effect(() => {
    const focus = (e) => { if (e.detail?.num) untrack(() => shows(e.detail.num)); };
    window.addEventListener('chepherd-ticket-focus', focus);
    return () => window.removeEventListener('chepherd-ticket-focus', focus);
  });
</script>

{#if isPast()}<PastBoard team={project === 'default' ? '' : project} />{:else}
<section class="whole" aria-label={title || w.board} data-testid="board">
  {#if !bare}<header>
    <div>{#if title}<h2>{title}</h2>{/if}<p>{w.about}</p>{#if table?.sprint}<p data-testid="board-sprint">{sprint.onBoard(table.sprint)}</p>{/if}</div>
    <Button sign="reload" label={w.again} onclick={again} />
  </header>{/if}

  {#if refused}<div class="says"><Trouble title={refused.title} why={refused.why} /></div>{/if}
  {#if bare}<!-- the page says it -->
  {:else if table && is.failed}<p class="says old" role="status">{w.notFresh(is.at)}</p>
  {:else if table?.error}<p class="says old" role="status">{w.noServer(table.server, table.as_of && new Date(table.as_of), table.error)}</p>
  {:else if table}<div class="says"><AsOf of={path} at={is.at} /></div>{/if}

  {#if !table && is?.failed}
    <div class="says"><Trouble title={w.failed} why={is.failed} onagain={again} /></div>
  {:else if !table}
    <div class="says"><Waiting what={w.theBoard} rows={4} /></div>
  {:else if nothing}
    <div class="says"><Empty title={w.noTickets}>{w.noTicketsWhy}</Empty></div>
  {:else}
    <div class="board" bind:this={board}>
      {#each columns as c (c.id)}
        {#if c.id !== 'parked' || c.cards.length}
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <section
            class="col" class:over={over === c.id} aria-label="{w.column(c.id)}, {w.sums(c.points, c.tickets, c.unsized)}" data-column={c.id}
            ondragover={(e) => { if (!held) return; e.preventDefault(); e.dataTransfer.dropEffect = 'move'; if (over !== c.id) over = c.id; }}
            ondragleave={(e) => { if (over === c.id && !e.currentTarget.contains(e.relatedTarget)) over = ''; }}
            ondrop={(e) => drops(e, c.id)}
          >
            <div class="head"><h3>{w.column(c.id)}</h3><p>{w.sum(c.points, c.unsized)}</p></div>
            {#if c.cards.length}
              <ul role="list">
                {#each c.cards.slice(0, drawn[c.id] ?? 0) as card (card.number)}
                  <li>
                    <TicketCard
                      {card} meant={meant === card.number} href={addressOf({ project, number: card.number, agent })} onopen={() => onopen(card)}
                      draggable={orders} ondragstart={(e) => takes(e, card.number)} ondragend={() => { held = 0; over = ''; }} oncontextmenu={orders ? (e) => menuOf(e, card) : undefined}
                    />
                  </li>
                {/each}
              </ul>
            {:else}<p class="empty">{held ? w.drop : w.empty}</p>{/if}
            {#if c.id === 'proven' && table.left_out && !(inSprint && table.sprint_columns)}
              <p class="empty">{w.older(table.left_out)}</p>
              <Button busy={every} onclick={() => (every = true)}>{w.showAll}</Button>
            {/if}
          </section>
        {/if}
      {/each}
    </div>
    {#if held && !columns.at(-1).cards.length}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="aside" class:over={over === 'parked'} data-testid="set-aside" ondragover={(e) => { e.preventDefault(); e.dataTransfer.dropEffect = 'move'; over = 'parked'; }} ondragleave={() => (over = '')} ondrop={(e) => drops(e, 'parked')}>{w.setAside}</div>
    {/if}
  {/if}
</section>
{/if}
{#if menu}<Menu label={w.moves(menu.card.title)} items={menu.items} at={menu.at} onclose={() => (menu = null)} />{/if}

<style>
  .aside { position: absolute; inset: auto var(--side) var(--s4); display: grid; place-items: center; min-height: 72px; border: var(--size-stroke) dashed var(--ink); background: var(--ground); font-weight: var(--w-strong); }
  .whole { container: board / inline-size; position: relative; --side: var(--size-side); display: flex; flex-direction: column; height: 100%; min-height: 0; background: var(--ground); color: var(--ink); }
  header { flex: 0 0 auto; display: flex; align-items: flex-start; justify-content: space-between; gap: var(--s3); padding: var(--s3) var(--side) var(--s2); }
  header > div { min-width: 0; min-height: var(--size-tap); display: grid; align-content: center; gap: 2px; }
  h2 { overflow-wrap: anywhere; }
  header p { color: var(--soft); font-size: var(--small); }
  .says { padding: 0 var(--side) var(--s3); }
  .old { color: var(--soft); font-size: var(--small); max-width: 60rem; }
  .board { flex: 1; min-height: 0; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(188px, 1fr); gap: 10px; padding: 0 var(--side) var(--s4); overflow-x: auto; overscroll-behavior-x: contain; }
  .col { display: flex; flex-direction: column; min-height: 0; padding: 10px 1px 0; background: var(--tint); }
  .over { box-shadow: inset 0 0 0 var(--size-stroke) var(--ink); }
  .head { flex: 0 0 auto; padding: 0 11px 3px; }
  .head h3 { overflow-wrap: anywhere; }
  .head p { color: var(--soft); font-size: var(--small); font-variant-numeric: tabular-nums; }
  ul { min-height: 0; margin: 0; padding: 0 5px 6px; list-style: none; overflow-y: auto; }
  /* A long column is drawn only where one looks. What is drawn stays inside of its box, so there is room for the ring of the keyboard. */
  li { padding: 5px; content-visibility: auto; contain-intrinsic-size: auto 80px; }
  .empty { padding: 7px 11px 11px; color: var(--soft); font-size: var(--small); }
  .col > :global(.button) { flex: 0 0 auto; margin: 0 10px 10px; }
  @media (min-width: 760px) { .whole { --side: var(--size-sideWide); } }
  /* From a tablet on all five stand side by side, also with the conversation beside them: what waits for the person is never out of sight. */
  @container board (max-width: 1019px) {
    .board { grid-auto-columns: minmax(110px, 1fr); gap: 4px; padding-inline: 16px; }
    .head { padding-inline: 8px; }
    .head h3 { font-size: var(--text); }
    ul { padding-inline: 1px; }
    li { padding: 4px 3px; }
    .empty { padding-inline: 8px; }
  }
  @container board (max-width: 639px) {
    .board { grid-auto-columns: min(82%, 300px); gap: 10px; padding-inline: var(--side); scroll-snap-type: x proximity; }
    .col { scroll-snap-align: center; }
  }
</style>
