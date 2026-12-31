<!--
  Course: the way of one score from day to day, always from 0 to 100, so that two of them can be compared. Where there is no score there is no
  line. The small one is only its shape. The large one says each day: with a pointer or with the arrow keys; and a dashed line is a day from which on
  something is counted in another way.

    way       lib/scores.js, wayOf
    from, until   the time that it shows
    small     without words, for a list
    label     what it shows, for who does not see it
    changes   lib/scores.js, changesOf
-->
<script>
  import { pieces } from '../../lib/scores.js';
  import { ticksOfTime } from '../../lib/time.js';
  import { w as words } from '../../words/index.js';

  let { way, from, until, small = false, label = '', changes = [] } = $props();
  const w = words.scores;

  let measured = $state(560), here = $state(-1); // the day that is looked at
  const wide = $derived(small ? 84 : measured), high = $derived(small ? 34 : 210);
  const LEFT = $derived(small ? 2 : 34), RIGHT = $derived(small ? 6 : 16), TOP = $derived(small ? 5 : 14), FOOT = $derived(small ? 5 : 28);
  const span = $derived(Math.max(until - from, 86_400_000));
  const x = (t) => LEFT + (Math.min(Math.max(t - from, 0), span) / span) * (wide - LEFT - RIGHT);
  const y = (n) => high - FOOT - (n / 100) * (high - TOP - FOOT);
  const known = $derived(way.filter((p) => p.score !== null)), last = $derived(known.at(-1)?.at === way.at(-1)?.at ? known.at(-1) : null);
  const lines = $derived(pieces(way));
  const path = (piece) => piece.map((p, i) => `${i ? 'L' : 'M'}${x(p.at).toFixed(1)} ${y(p.score).toFixed(1)}`).join('');
  const times = $derived(small ? [] : ticksOfTime(from, until, Math.max(2, Math.floor((wide - LEFT) / 74))).filter((t) => x(t.at) < wide - 40));

  const p = $derived(way[here]);
  function look(e) {
    const t = from + ((e.clientX - e.currentTarget.getBoundingClientRect().left - LEFT) / (wide - LEFT - RIGHT)) * span;
    here = way.reduce((best, p, i) => (Math.abs(p.at - t) < Math.abs(way[best].at - t) ? i : best), 0);
  }
  function key(e) {
    const to = { ArrowLeft: (i) => i - 1, ArrowRight: (i) => i + 1, Home: () => 0, End: () => way.length - 1 }[e.key];
    if (!to) return;
    e.preventDefault();
    here = Math.min(way.length - 1, Math.max(0, here < 0 ? (e.key === 'Home' ? 0 : way.length - 1) : to(here)));
  }
</script>

{#snippet drawing()}
  <svg width={wide} height={high} viewBox={`0 0 ${wide} ${high}`} aria-hidden="true">
    {#if small}<path class="across" d={`M${LEFT} ${y(0)}H${wide - RIGHT}`} />
    {:else}
      {#each [0, 25, 50, 75, 100] as n (n)}<path class="across" d={`M${LEFT} ${y(n)}H${wide - RIGHT}`} />{#if n % 50 === 0}<text x={LEFT - 8} y={y(n) + 4} text-anchor="end">{n}</text>{/if}{/each}
      {#each times as t (t.at)}<path class="tick" d={`M${x(t.at)} ${y(0)}v6`} /><text x={x(t.at)} y={high - 6} text-anchor={x(t.at) < LEFT + 16 ? 'start' : 'middle'}>{words.state[t.says](t.at)}</text>{/each}
      {#each changes as c (c.at)}{#if c.at >= from}<path class="change" d={`M${x(c.at)} ${TOP - 6}V${y(0)}`} />{/if}{/each}
    {/if}
    {#each lines as piece, i (i)}
      {#if piece.length > 1}
        {#if !small}<path class="area" d={`${path(piece)}V${y(0)}H${x(piece[0].at).toFixed(1)}Z`} />{/if}
        <path class="line" d={path(piece)} />
      {:else}<circle cx={x(piece[0].at)} cy={y(piece[0].score)} r={small ? 1.5 : 2.5} />{/if}
    {/each}
    {#if last}<circle class="last" cx={x(last.at)} cy={y(last.score)} r={small ? 3 : 5} />{/if}
    {#if p}<path class="cross" d={`M${x(p.at)} ${TOP - 6}V${y(0)}`} />{#if p.score !== null}<circle class="last" cx={x(p.at)} cy={y(p.score)} r="5" />{/if}{/if}
  </svg>
{/snippet}

{#if small}{@render drawing()}
{:else}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div class="course" role="group" aria-label={label} tabindex="0" bind:clientWidth={measured} onpointermove={look} onpointerdown={look} onpointerleave={() => (here = -1)} onkeydown={key} onblur={() => (here = -1)}>
    {@render drawing()}
    <p role="status" class:shown={p} style={p && x(p.at) > wide / 2 ? `right:${wide - x(p.at) + 10}px` : `left:${x(p?.at ?? from) + 10}px`}>{#if p}<b>{p.score === null ? w.noScore : w.score(p.score)}</b><span>{p.isNow ? w.now : w.dayIs(p.day)}</span>{/if}</p>
  </div>
{/if}

<style>
  .course { position: relative; min-width: 0; touch-action: pan-y; direction: ltr; }
  svg { display: block; overflow: visible; }
  text { font-size: var(--tiny); fill: var(--soft); font-variant-numeric: tabular-nums; }
  .across { stroke: var(--line); }
  .tick { stroke: var(--edge); }
  .change { stroke: var(--ink); stroke-width: 1.3; stroke-dasharray: 3 4; }
  .area { fill: var(--ink); opacity: 0.1; }
  .line { fill: none; stroke: var(--ink); stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; }
  circle { fill: var(--ink); }
  .last { stroke: var(--ground); stroke-width: 2; }
  .cross { stroke: var(--ink); stroke-width: 1; }
  p { display: none; position: absolute; top: 0; margin: 0; padding: var(--s1) var(--s2); pointer-events: none; background: var(--ink); color: var(--ground); font-size: var(--small); line-height: 1.3; white-space: nowrap; }
  .shown { display: block; }
  b, span { display: block; }
  @media (forced-colors: active) { .across { stroke: GrayText; } .line, .cross, .change, .tick { stroke: CanvasText; } circle { fill: CanvasText; } .last { stroke: Canvas; } .area { fill: CanvasText; } text { fill: CanvasText; } p { border: 1px solid; } }
</style>
