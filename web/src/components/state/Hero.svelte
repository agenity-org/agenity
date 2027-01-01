<!--
  Hero: how far a project is, in one sentence, with its burn-down. Its point goes back in time, and with it all
  of the page (lib/moment.svelte.js).

    team        the project
    onticket    (number): show this ticket. Without it, what happened is told and cannot be opened
    tile        it is one of the pictures of a page that says the numbers itself (home/OneProject.svelte)
    burn        what more the picture shows then: see Burn
    top, foot   what stands above the picture and under it then
-->
<script>
  import { onMount } from 'svelte';
  import Burn from './Burn.svelte';
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { askAgain, courseOf, follow } from '../../lib/courses.svelte.js';
  import { linesAt, momentAt, stoodAt, unitOf } from '../../lib/course.js';
  import { to } from '../../lib/here.svelte.js';
  import { goTo, kept, seen } from '../../lib/moment.svelte.js';
  import { w as words } from '../../words/index.js';

  let { team, onticket = null, tile = false, burn = {}, top, foot } = $props();
  const w = words.state;

  $effect(() => follow(team));
  const known = $derived(courseOf(team)), course = $derived(known?.course);

  let now = $state(Date.now());
  onMount(() => {
    const clock = setInterval(() => (now = Date.now()), 20_000);
    return () => { clearInterval(clock); cancelAnimationFrame(frame); clearTimeout(step); };
  });

  const unit = $derived(course ? unitOf(course) : 'ticket');
  const at = $derived(seen()), place = $derived(course ? momentAt(course, at) : -1);
  const lines = $derived(course ? linesAt(course, place) : null);
  const last = $derived(course?.many ? linesAt(course, course.many - 1) : null);
  const planned = $derived(!!course?.lines.scope.some((n) => n > 0)); // else there is no way to draw yet
  const event = $derived(place >= 0 ? course.event(place) : null);
  const ticket = $derived(event?.ticket ? course.byNumber.get(event.ticket) : null);
  const what = $derived(event ? w.happened({ ...event, name: calledOf(event.name) }, ticket, ticket && stoodAt(ticket, place)) : '');
  const whys = $derived(course ? [...new Set(course.alone.map((a) => (['rests', 'halted'].includes(a.why) ? '' : w.why({ ...a, who: calledOf(a.who), for: calledOf(a.for) }, now))))] : []); // one reason for all of them is said here. Why an agent rests stands under the picture (Rests.svelte)
  const none = $derived(course?.repo ? (course.error ? [w.notRead, w.noServer(course.server, course.asOf)] : w.noTickets) : course?.error ? [w.notRead, course.error] : w.noRepo);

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

{#snippet connects()}<Button href={to('connectors')}>{words.connectors.title}</Button>{/snippet}
<section class="hero" class:tile data-on={tile ? undefined : 'sun'} data-testid="hero" aria-label={w.hero}>
  {#if course?.many && !at && !tile}<AsOf of={team} at={known.at} />{/if}
  {#if course?.many}
    <!-- What is said of now keeps its place while an earlier moment is shown, so that the picture stays where the hand is. -->
    {@render top?.()}
    <div class="both" class:heard={tile}>
      <h2>{place < 0 ? w.before : w.head(lines, unit)}</h2>
      {#if at}<p class="far hides" aria-hidden="true">{w.head(last, unit)}</p>{/if}
      <!-- "All 34" is shorter than "10 of 34": on a phone the second line that an earlier moment needs has its room from the start. -->
      {#if last.scope && !last.left}<p class="far hides" aria-hidden="true">{w.head({ ...last, proven: last.scope - 1 }, unit)}</p>{/if}
    </div>
    {#if course.alone.length}<p class="alone" class:hides={at} aria-hidden={at ? 'true' : undefined} data-testid="hero-alone">{w.alone(course.alone.length)}{#if whys.length === 1 && whys[0]}{' '}{whys[0]}{/if}</p>{/if}
    {#if course.when}
      {@const end = w.done(course.when, now)}
      <div class="both ends" class:dated={course.when.likely}>
        <p class="when">{at ? w.fromNow : end}</p>
        <p class="hides" aria-hidden="true">{at ? end : w.fromNow}</p>
      </div>
    {/if}
    <div class="both" class:heard={tile}>
      <p class="says">{place < 0 ? '' : w.stands(lines, unit, !at)}</p>
      {#if at}<p class="says hides" aria-hidden="true">{w.stands(last, unit, true)}</p>{/if}
    </div>
    {#if planned}
      <Burn {...burn} {course} {at} {now} {unit} ongo={(t) => { if (plays) halt(); goTo(t); }} onrest={kept}>
        {#snippet side()}<Button onclick={replay} data-leads>{plays ? w.stop : w.replay}</Button>{/snippet}
      </Burn>
      <p class="hint">{w.drag}</p>
    {/if}
    {@render foot?.()}
    {#if planned && course.onceSince > course.at[0]}<p class="small" data-testid="counts-since">{words.once.since(course.onceSince)}</p>{/if}
    {#if tile}<p class="small">{place < 0 ? '' : w.stands(lines, unit, !at)}</p>{/if}
    {#if event}
      <button class="event" data-leads data-testid="happened" disabled={!ticket || !onticket} onclick={() => onticket(event.ticket)}>
        <b>{at ? w.here : w.last}</b><span title={what}>{what}</span><small>{w.when(event.happened)}</small>
      </button>
    {/if}
    {#if at && at <= (course.error ? +new Date(course.asOf) : known.at)}<!-- the log has all of that moment -->
    {:else if known.failed}<p class="note" role="status">{w.notFresh(known.at)}</p>
    {:else if course.error}<p class="note" role="status">{w.noServer(course.server, course.asOf)}</p>{/if}
  {:else if course}
    <Empty title={none[0]} action={tile && !course.repo && !course.error ? connects : undefined}>{none[1]}</Empty>
  {:else if known?.failed}
    <div data-leads><Trouble title={w.failed} why={known.failed} onagain={() => askAgain(team)} /></div>
  {:else}
    <Waiting what={w.what} />
  {/if}
</section>

<style>
  .hero { padding: var(--s3) var(--size-side); overflow: clip; }
  .tile { padding: 0; }
  .tile .ends { font-size: var(--small); }
  .small { margin-top: var(--s2); font-size: var(--small); color: var(--soft); }
  .tile .hint { color: var(--soft); }
  .tile .event { margin-top: var(--s2); border-top: 1px solid var(--line); }
  h2, .far { margin: 2px 0 var(--s1); font-size: var(--display); }
  .far { font-weight: var(--w-head); line-height: var(--l-head); text-wrap: balance; }
  .both { display: grid; }
  .both > * { grid-area: 1 / 1; }
  .ends { max-width: 72ch; }
  .dated { font-weight: var(--w-strong); } /* a date is what they look for, and why there is none is not */
  .alone { max-width: 60ch; margin: 0 0 var(--s1); font-size: var(--name); font-weight: var(--w-strong); line-height: var(--l-head); }
  .hides { visibility: hidden; }
  .says { min-height: 2.9em; max-width: 60ch; } /* two lines, so that nothing jumps while the point moves */
  .hint { margin: 2px 0 6px; font-size: var(--small); }
  .event { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 0 10px; align-items: baseline; width: 100%; min-height: var(--size-tap); padding: var(--s2) 0; text-align: start; background: none; border: 0; border-top: 1.3px solid var(--ink); cursor: pointer; }
  .event:disabled { cursor: default; }
  .event span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .event:not(:disabled) span { text-decoration: underline; text-underline-offset: 3px; }
  .event small { font-size: var(--small); white-space: nowrap; }
  .note { margin: 6px 0 var(--s1); font-weight: var(--w-strong); }
  .hero :global(.scrub .button) { margin-inline-start: auto; flex: none; }
  @media (max-width: 559px) { .event { grid-template-columns: 1fr auto; } .event span { grid-row: 2; grid-column: 1 / -1; } }
  @media (min-width: 760px) { .hero:not(.tile) { padding: var(--s4) var(--size-sideWide) 14px; } }
</style>
