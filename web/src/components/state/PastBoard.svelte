<!--
  PastBoard: the board as it was at the moment that the page shows. It comes out of the same course as the numbers
  (lib/course.js), so both say the same. Nothing can be moved here.

    team   "" for agents without a project
-->
<script>
  import { calledOf } from '../../lib/chats.svelte.js';
  import { courseOf, follow } from '../../lib/courses.svelte.js';
  import { line } from '../../lib/line.svelte.js';
  import { momentAt, sinceWhen, ticketsAt } from '../../lib/course.js';
  import { seen } from '../../lib/moment.svelte.js';
  import { want, wanted } from '../../lib/work.svelte.js';
  import { w as words } from '../../words/index.js';

  let { team } = $props();
  const w = words.state;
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
  {#if !team}<p class="alone">{w.noPast}</p>{:else if !course}<p class="alone" role="status">{courseOf(team)?.failed || (line.cut ? words.parts.comes : words.parts.loading(w.what))}</p>{/if}
  <div class="board" class:hides={!course} bind:this={board}>
    {#each columns as c (c.name)}
      <section class="col" aria-label={c.name}>
        <h3>{c.name}</h3>
        <p class="many">{w.sum(c.cards.reduce((sum, t) => sum + (t.guessed || t.own ? 0 : t.points), 0), c.cards.filter((t) => t.guessed && !t.own).length)}</p>
        <div class="cards">
          {#each shown(c.cards) as t (t.number)}
            <article class="card" class:meant={t.number === meant} data-ticket={t.number}>
              <h4>{t.title || `Ticket ${t.number}`}</h4>
              <p><span>#{t.number}</span><span>{w.size(t)}</span>{#if t.place === 'review'}<span class="strong">{w.handedIn}</span>{/if}{#if t.back}<span class="strong">{w.cameBack(t.back)}</span>{/if}</p>
              {#if !['wishes', 'ready', 'parked'].includes(t.place)}<p>{w.since(t.name ? [calledOf(t.name), course.models[t.model]].filter(Boolean).join(', ') : '', seen() - sinceWhen(course, t, place))}</p>{/if}
            </article>
          {:else}<p class="none">{w.nothingHere}</p>{/each}
          {#if c.cards.length > MOST}<p class="none">{w.others(c.cards.length - shown(c.cards).length)}</p>{/if}
        </div>
      </section>
    {/each}
  </div>
</section>

<style>
  .then { container: past / inline-size; height: 100%; min-height: 0; background: var(--ground); color: var(--ink); }
  .board { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(200px, 1fr); gap: 10px; height: 100%; padding: 14px 18px; overflow-x: auto; }
  .col { display: flex; flex-direction: column; min-height: 0; padding: 12px; background: var(--tint); }
  .cards { min-height: 0; overflow-y: auto; }
  .card { margin: 9px 1px 1px; padding: 10px 12px; background: var(--ground); box-shadow: 0 0 0 1px var(--line); content-visibility: auto; contain-intrinsic-size: auto 84px; }
  .card.meant { box-shadow: 0 0 0 3px var(--ink); }
  h4 { font-size: var(--text); font-weight: var(--w-strong); line-height: 1.35; overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; }
  p { display: flex; flex-wrap: wrap; gap: 0 10px; margin: 3px 0 0; font-size: var(--small); color: var(--soft); }
  .many { margin: 0; font-variant-numeric: tabular-nums; }
  .strong { color: var(--ink); font-weight: var(--w-strong); }
  .none { margin-top: 12px; }
  .alone { padding: 18px; }
  .hides { display: none; }
  @container past (max-width: 1019px) { .board { grid-auto-columns: minmax(110px, 1fr); gap: 4px; padding-inline: 16px; } .col { padding: 10px 6px; } .card { padding: 9px 8px; } h4 { font-size: .9375rem; hyphens: auto; hyphenate-limit-chars: 11 4 4; -webkit-hyphenate-limit-before: 5; -webkit-hyphenate-limit-after: 5; -webkit-line-clamp: 5; line-clamp: 5; } }
  @container past (max-width: 639px) { .board { grid-auto-columns: 78vw; gap: 10px; padding-inline: 18px; scroll-snap-type: x proximity; } .col { padding: 12px; scroll-snap-align: center; } }
</style>
