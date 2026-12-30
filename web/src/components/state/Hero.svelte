<!--
  Hero: how far a project is, in one sentence, with its burn-down. Its point goes back in time, and with it all
  of the page (lib/moment.svelte.js).

    team        the project
    onticket    (number): show this ticket
-->
<script>
  import { onMount } from 'svelte';
  import Burn from './Burn.svelte';
  import { askAgain, courseOf, follow } from '../../lib/courses.svelte.js';
  import { linesAt, momentAt, stoodAt } from '../../lib/course.js';
  import { goTo, kept, seen } from '../../lib/moment.svelte.js';
  import w from '../../words/state.js';
  import './look.css';

  let { team, onticket = () => {} } = $props();

  $effect(() => follow(team));
  const known = $derived(courseOf(team)), course = $derived(known?.course);

  let now = $state(Date.now()), waited = $state(0); // 1: one sees that it takes a moment, 2: it is long
  onMount(() => {
    const timers = [setInterval(() => (now = Date.now()), 20_000), setTimeout(() => (waited = 1), 300), setTimeout(() => (waited = 2), 5000)];
    return () => { timers.forEach(clearInterval); cancelAnimationFrame(frame); clearTimeout(step); };
  });

  // While nobody has sized a ticket each one counts as one, and then they are called tickets.
  const unit = $derived(!course?.many || course.lines.guessed[course.many - 1] === course.lines.scope[course.many - 1] ? 'ticket' : 'point');
  const at = $derived(seen()), place = $derived(course ? momentAt(course, at) : -1);
  const lines = $derived(course ? linesAt(course, place) : null);
  const event = $derived(place >= 0 ? course.event(place) : null);
  const ticket = $derived(event?.ticket ? course.byNumber.get(event.ticket) : null);
  const what = $derived(event ? w.happened(event, ticket, ticket && stoodAt(ticket, place)) : '');

  // The film of the project: nine seconds from its first moment to now. Whoever wants less motion gets twelve pictures.
  let plays = $state(false), frame = 0, step = 0;
  function replay() {
    if (plays) return rest();
    const begin = course.at[0], end = Math.max(Date.now(), course.at[course.many - 1]);
    plays = true;
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) {
      const show = (n) => { if (n > 12) return ends(); goTo(begin + ((end - begin) * n) / 12); step = setTimeout(show, 750, n + 1); };
      return show(0);
    }
    const from = performance.now();
    const show = (t) => { const part = (t - from) / 9000; if (part >= 1) return ends(); goTo(begin + (end - begin) * Math.max(0, part)); frame = requestAnimationFrame(show); };
    frame = requestAnimationFrame(show);
  }
  function halt() { plays = false; cancelAnimationFrame(frame); clearTimeout(step); }
  function rest() { halt(); kept(); }
  function ends() { goTo(0); rest(); }
</script>

<section class="hero" data-testid="hero" aria-label={w.hero}>
  {#if course?.many}
    <h2>{place < 0 ? w.before : w.far(lines.proven, lines.scope, unit)}</h2>
    <p class="says">
      {#if place >= 0}{lines.scope === 0 ? w.nothingOpen : lines.left === 0 ? w.allDone : w.left(lines)}{/if}
      {#if !at && unit === 'point' && lines.guessed}{w.notSized(lines.guessed)}{/if}
    </p>
    <Burn {course} {at} {now} {unit} ongo={(t) => { if (plays) halt(); goTo(t); }} onrest={kept}>
      {#snippet side()}<button class="btn" onclick={replay}>{plays ? w.stop : w.replay}</button>{/snippet}
    </Burn>
    <p class="hint">{w.drag}</p>
    {#if event}
      <button class="event" data-testid="happened" disabled={!ticket} onclick={() => onticket(event.ticket)}>
        <b>{at ? w.here : w.last}</b><span title={what}>{what}</span><small>{w.when(event.happened)}</small>
      </button>
    {/if}
    {#if known.failed}<p class="note" role="status">{w.notFresh(known.at)}</p>
    {:else if course.error}<p class="note" role="status">{w.noServer(course.server, course.asOf)}</p>{/if}
  {:else if course}
    <p class="says empty">{course.repo ? (course.error ? w.noServer(course.server, course.asOf) : w.noTickets) : w.noRepo}</p>
  {:else if known?.failed}
    <h2>{w.failed}</h2>
    <p class="says" role="alert">{known.failed}</p>
    <button class="btn" onclick={() => askAgain(team)}>{w.tryAgain}</button>
  {:else}
    <p class="says empty" role="status">{waited ? w.looking : ''} {waited > 1 ? w.slow : ''}</p>
  {/if}
</section>

<style>
  .hero { padding: 14px 18px 12px; background: var(--sun); color: var(--on-sun); overflow: clip; }
  h2 { margin: 2px 0 4px; font-size: var(--display); font-weight: var(--w-head); line-height: 1.1; text-wrap: balance; }
  .says { margin: 0; min-height: 2.9em; max-width: 60ch; line-height: 1.45; } /* two lines, so that nothing jumps while the point moves */
  .empty { min-height: 0; padding: 0.6rem 0 1rem; }
  .btn { flex: none; margin-inline-start: auto; min-height: 44px; padding: 4px 12px; font: inherit; font-weight: var(--w-strong); color: inherit; background: none; border: 2px solid currentColor; cursor: pointer; }
  p + .btn { margin: 0.8rem 0 0.6rem; }
  .hint { margin: 2px 0 6px; font-size: var(--small); }
  .event { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 0 10px; align-items: baseline; width: 100%; min-height: 44px; padding: 8px 0; font: inherit; color: inherit; text-align: start; background: none; border: 0; border-top: 1.3px solid var(--on-sun); cursor: pointer; }
  .event:disabled { cursor: default; opacity: 1; color: inherit; }
  .event span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .event:not(:disabled) span { text-decoration: underline; text-underline-offset: 3px; }
  .event b { font-weight: var(--w-strong); }
  .event small { font-size: var(--small); white-space: nowrap; }
  .note { margin: 6px 0 4px; font-weight: var(--w-strong); }
  button:focus-visible { outline: 3px solid var(--on-sun); outline-offset: 2px; }
  @media (max-width: 559px) { .event { grid-template-columns: 1fr auto; } .event span { grid-row: 2; grid-column: 1 / -1; } }
  @media (min-width: 760px) { .hero { padding: 18px 28px 14px; } }
</style>
