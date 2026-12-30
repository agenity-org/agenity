<!--
  PastBoard: the board as it was at the moment that the page shows. It comes out of the same course as the numbers
  (lib/course.js), so both say the same. Nothing can be moved here.

    team   "" for agents without a project
-->
<script>
  import { courseOf, follow } from '../../lib/courses.svelte.js';
  import { momentAt, sinceWhen, ticketsAt } from '../../lib/course.js';
  import { seen } from '../../lib/moment.svelte.js';
  import { want, wanted } from '../../lib/work.svelte.js';
  import w from '../../words/state.js';
  import './look.css';

  let { team } = $props();
  const MOST = 60; // cards of a column. More nobody reads, and each costs time while the point moves

  $effect(() => follow(team));
  const course = $derived(courseOf(team)?.course), place = $derived(course ? momentAt(course, seen()) : -1);
  const columns = $derived.by(() => {
    const all = w.columns.map(([name, places]) => ({ name, places, cards: [] }));
    if (course) for (const t of ticketsAt(course, place)) all.find((c) => c.places.includes(t.place))?.cards.push(t);
    for (const c of all) c.cards.sort((a, b) => b.from - a.from || b.number - a.number);
    return all;
  });

  // The ticket that the person came for.
  let meant = $state(0), board = $state();
  $effect(() => { const work = wanted(); if (work?.ticket && course) { meant = work.ticket; want(null); } });
  $effect(() => { if (meant) board?.querySelector(`[data-ticket="${meant}"]`)?.scrollIntoView({ block: 'nearest', inline: 'center' }); });
  const shown = (cards) => (cards.length <= MOST ? cards : cards.filter((c, i) => i < MOST || c.number === meant));
</script>

<section class="then" aria-label={w.boardThen(seen())} data-testid="past-board">
  {#if !team}<p class="alone">{w.noPast}</p>{:else if !course}<p class="alone" role="status">{courseOf(team)?.failed || w.looking}</p>{/if}
  <div class="board" class:hides={!course} bind:this={board}>
    {#each columns as c (c.name)}
      <section class="col" aria-label={c.name}>
        <h3>{c.name} <span class="many">{w.number(c.cards.reduce((sum, t) => sum + t.points, 0))}</span></h3>
        <div class="cards">
          {#each shown(c.cards) as t (t.number)}
            <article class="card" class:meant={t.number === meant} data-ticket={t.number}>
              <h4>{t.title || `Ticket ${t.number}`}</h4>
              <p><span>#{t.number}</span><span>{w.size(t)}</span>{#if t.place === 'review'}<span class="strong">{w.handedIn}</span>{/if}{#if t.back}<span class="strong">{w.cameBack(t.back)}</span>{/if}</p>
              {#if !['wishes', 'ready', 'parked'].includes(t.place)}<p>{w.since(t.name ? (t.model ? `${t.name}, ${t.model}` : t.name) : '', seen() - sinceWhen(course, t, place))}</p>{/if}
            </article>
          {:else}<p class="none">{w.nothingHere}</p>{/each}
          {#if c.cards.length > MOST}<p class="none">{w.others(c.cards.length - shown(c.cards).length)}</p>{/if}
        </div>
      </section>
    {/each}
  </div>
</section>

<style>
  .then { height: 100%; min-height: 0; background: var(--ground); color: var(--ink); }
  .board { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(200px, 1fr); gap: 10px; height: 100%; padding: 14px 18px; overflow-x: auto; }
  .col { display: flex; flex-direction: column; min-height: 0; padding: 12px; background: var(--tint); }
  h3 { display: flex; justify-content: space-between; margin: 0; font-size: 1.0625rem; font-weight: var(--w-head); }
  .many { font-variant-numeric: tabular-nums; }
  .cards { min-height: 0; overflow-y: auto; }
  .card { margin: 9px 1px 1px; padding: 10px 12px; background: var(--ground); box-shadow: 0 0 0 1px var(--line); content-visibility: auto; contain-intrinsic-size: auto 84px; }
  .card.meant { box-shadow: 0 0 0 3px var(--ink); }
  h4 { margin: 0; font-size: 1rem; font-weight: var(--w-strong); line-height: 1.35; overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; }
  p { display: flex; flex-wrap: wrap; gap: 0 10px; margin: 3px 0 0; font-size: var(--small); color: var(--soft); }
  .strong { color: var(--ink); font-weight: var(--w-strong); }
  .none { margin-top: 12px; }
  .alone { padding: 18px; }
  .hides { display: none; }
  @media (max-width: 719px) { .board { grid-auto-columns: 78vw; scroll-snap-type: x proximity; } .col { scroll-snap-align: center; } }
</style>
