<!--
  Chart: a column for each day, under the line when more was lost than won. With a pointer or the arrow keys it says the number of a day, and the same
  numbers stand in a table under it.

    label   what it shows, for who does not see it
    marks   [{ at, value, says }]: when the day began, how much, and what is said there
    unit    what the numbers count
-->
<script>
  import { ticks } from '../../lib/progress.js';
  import { say, w as words } from '../../words/index.js';

  let { label, marks, unit } = $props();
  const w = words.state;

  const HIGH = 200, TOP = 18, FOOT = 26, LEFT = 38, RIGHT = 24, WORD = 58;
  let wide = $state(600);
  let here = $state(-1); // the day that is looked at

  const lines = $derived.by(() => {
    const all = ticks(Math.max(1, ...marks.map((m) => m.value))), least = Math.min(0, ...marks.map((m) => m.value));
    while (all[0] > least) all.unshift(all[0] - (all.at(-1) - all.at(-2)));
    return all;
  });
  const y = (v) => TOP + ((lines.at(-1) - v) / (lines.at(-1) - lines[0])) * (HIGH - TOP - FOOT);
  const each = $derived(Math.max(1, wide - LEFT - RIGHT) / marks.length);
  const mid = (i) => LEFT + (i + 0.5) * each;
  const column = (i, value) => {
    const wd = Math.max(1, Math.min(24, each - 2)), l = mid(i) - wd / 2, h = Math.abs(y(0) - y(value)), r = Math.min(4, h, wd / 2), up = value > 0 ? -1 : 1;
    return `M${l},${y(0)}v${up * (h - r)}q0,${up * r} ${r},${up * r}h${wd - 2 * r}q${r},0 ${r},${-up * r}v${-up * (h - r)}z`;
  };
  const best = $derived(marks.reduce((a, m, i) => (m.value > (marks[a]?.value ?? 0) ? i : a), -1));
  // A date stands under the middle of its day, the last one always, and as many before it as there is room for.
  const step = $derived(Math.max(1, Math.ceil(WORD / each)));
  const dated = $derived(marks.map((_, i) => i).filter((i) => (marks.length - 1 - i) % step === 0));

  function look(e) {
    const i = Math.floor((e.clientX - e.currentTarget.getBoundingClientRect().left - LEFT) / each);
    here = marks[i] ? i : -1;
  }
  function key(e) {
    const by = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!by) return;
    e.preventDefault();
    here = Math.min(marks.length - 1, Math.max(0, here < 0 ? marks.length - 1 : here + by));
  }
  const tip = $derived(marks[here]);
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="chart" role="group" aria-label={`${label}. ${w.arrows}`} tabindex="0" bind:clientWidth={wide}
  onpointermove={look} onpointerdown={look} onpointerleave={() => (here = -1)} onkeydown={key} onblur={() => (here = -1)}>
  <svg width={wide} height={HIGH} aria-hidden="true">
    {#each lines as v (v)}
      <line x1={LEFT} x2={wide - RIGHT} y1={y(v)} y2={y(v)} />
      <text x={LEFT - 8} y={y(v) + 4} text-anchor="end">{say(v)}</text>
    {/each}
    {#each marks as m, i (m.at)}
      {#if m.value}<path data-day={i} data-value={m.value} class:lost={m.value < 0} class:dim={tip && here !== i} d={column(i, m.value)} />{/if}
    {/each}
    {#if best >= 0}<text class="best" x={mid(best)} y={y(marks[best].value) - 5} text-anchor="middle">{say(marks[best].value)}</text>{/if}
    {#each dated as i (i)}<text data-date={i} x={mid(i)} y={HIGH - 7} text-anchor="middle">{w.date(marks[i].at)}</text>{/each}
  </svg>
  {#if tip}
    <p role="status" style={mid(here) > wide / 2 ? `right:${wide - mid(here) + 16}px` : `left:${mid(here) + 16}px`}><b>{say(tip.value)} {unit}</b><span>{tip.says}</span></p>
  {/if}
</div>

<style>
  .chart { position: relative; min-width: 0; touch-action: pan-y; }
  svg { display: block; overflow: visible; }
  line { stroke: var(--line); }
  text { font-size: var(--tiny); fill: var(--soft); font-variant-numeric: tabular-nums; }
  path { fill: var(--ink); }
  .lost { fill: var(--ground); stroke: var(--ink); stroke-width: 1.3; }
  .best { font-weight: var(--w-strong); fill: var(--ink); }
  .dim { opacity: 0.45; }
  p { position: absolute; top: 0; padding: var(--s1) var(--s2); max-width: 14rem; pointer-events: none; font-size: var(--small); background: var(--ground); border: 1.3px solid var(--ink); }
  b, span { display: block; }
</style>
