<!--
  Chart: one line of steps, or one row of columns, over time. With a pointer or the arrow keys
  it says the numbers of a place, and the same numbers stand in a table under it.

  Props:
    kind    "steps" or "columns"
    label   what it shows, for who does not see it
    marks   [{ at, to?, value, says }]: from when (to when), how much, and what is said there
    begin, end   the time from the left to the right side
    unit    what the numbers count
-->
<script>
  import { ticks } from '../../lib/progress.js';

  let { kind = 'steps', label, marks, begin, end, unit } = $props();

  const HIGH = 200, TOP = 14, FOOT = 24, LEFT = 38, RIGHT = 40;
  let wide = $state(600);
  let here = $state(-1); // the mark that is looked at

  const lines = $derived(ticks(Math.max(1, ...marks.map((m) => m.value))));
  const most = $derived(lines.at(-1));
  const span = $derived(Math.max(1, end - begin));
  const x = (at) => LEFT + ((at - begin) / span) * Math.max(1, wide - LEFT - RIGHT);
  const y = (v) => TOP + (1 - v / most) * (HIGH - TOP - FOOT);

  const path = $derived(marks.length && kind === 'steps'
    ? `M${x(marks[0].at)},${y(marks[0].value)}` + marks.slice(1).map((m) => `H${x(m.at)}V${y(m.value)}`).join('') + `H${x(end)}` : '');
  const wash = $derived(path && `${path}V${y(0)}H${x(marks[0].at)}Z`);

  const slot = (m) => [x(Math.max(m.at, begin)), x(Math.min(m.to, end))];
  const column = (m) => {
    const [a, b] = slot(m), w = Math.max(2, Math.min(24, b - a - 2)), l = (a + b) / 2 - w / 2, h = y(0) - y(m.value), r = Math.min(4, h, w / 2);
    return `M${l},${y(0)}v${-(h - r)}q0,${-r} ${r},${-r}h${w - 2 * r}q${r},0 ${r},${r}v${h - r}z`;
  };
  const best = $derived(kind === 'columns' ? marks.reduce((a, m, i) => (m.value > (marks[a]?.value ?? 0) ? i : a), -1) : -1);

  // The time under the chart: at most as many words as there is room for.
  const hours = $derived(span < 2 * 86_400_000);
  const words = $derived(new Intl.DateTimeFormat('en', hours ? { hour: '2-digit', minute: '2-digit', hour12: false } : { day: 'numeric', month: 'short' }));
  const places = $derived.by(() => {
    const n = Math.max(2, Math.min(5, Math.floor(wide / 130)));
    return Array.from({ length: n }, (_, i) => begin + (span * i) / (n - 1));
  });

  const at = (m) => (kind === 'steps' ? x(m.at) : (slot(m)[0] + slot(m)[1]) / 2);
  function look(e) {
    const px = e.clientX - e.currentTarget.getBoundingClientRect().left;
    if (kind === 'steps') here = Math.max(0, marks.map((m) => x(m.at) <= px + 4).lastIndexOf(true));
    else here = marks.findIndex((m) => px >= slot(m)[0] && px < slot(m)[1]);
  }
  function key(e) {
    const by = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!by) return;
    e.preventDefault();
    here = Math.min(marks.length - 1, Math.max(0, here < 0 ? marks.length - 1 : here + by));
  }
  const tip = $derived(here >= 0 ? marks[here] : null);
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="chart" role="group" aria-label={`${label}. The arrow keys go from one time to the next.`} tabindex="0" bind:clientWidth={wide}
  onpointermove={look} onpointerdown={look} onpointerleave={() => (here = -1)} onkeydown={key} onblur={() => (here = -1)}>
  <svg width={wide} height={HIGH} aria-hidden="true">
    {#each lines as v (v)}
      <line class="gridline" x1={LEFT} x2={wide - RIGHT} y1={y(v)} y2={y(v)} />
      <text class="num" x={LEFT - 8} y={y(v) + 4} text-anchor="end">{v.toLocaleString('en')}</text>
    {/each}
    {#each places as p, i (i)}
      <text class="num" x={x(p)} y={HIGH - 6} text-anchor={i === 0 ? 'start' : i === places.length - 1 ? 'end' : 'middle'}>{words.format(p)}</text>
    {/each}
    {#if kind === 'steps' && marks.length}
      <path class="wash" d={wash} />
      <path class="line" d={path} />
      <circle class="dot" cx={x(end)} cy={y(marks.at(-1).value)} r="4" />
      <text class="end" x={x(end) + 9} y={y(marks.at(-1).value) + 4}>{marks.at(-1).value.toLocaleString('en')}</text>
    {:else}
      {#each marks as m, i (m.at)}
        {#if m.value}<path class="col" class:dim={here >= 0 && here !== i} d={column(m)} />{/if}
        {#if i === best}<text class="end" x={at(m)} y={y(m.value) - 5} text-anchor="middle">{m.value.toLocaleString('en')}</text>{/if}
      {/each}
    {/if}
    {#if tip && kind === 'steps'}
      <line class="cross" x1={at(tip)} x2={at(tip)} y1={TOP} y2={y(0)} />
      <circle class="dot" cx={at(tip)} cy={y(tip.value)} r="4" />
    {/if}
  </svg>
  {#if tip}
    <p class="tip" role="status" class:left={at(tip) > wide / 2} style={at(tip) > wide / 2 ? `right:${wide - at(tip) + 10}px` : `left:${at(tip) + 10}px`}>
      <b>{tip.value.toLocaleString('en')} {unit}</b><span>{tip.says}</span>
    </p>
  {/if}
</div>

<style>
  .chart { position: relative; min-width: 0; border-radius: 8px; touch-action: pan-y; }
  .chart:focus-visible { outline: 2px solid var(--calm-accent); outline-offset: 2px; }
  svg { display: block; overflow: visible; }
  .gridline { stroke: var(--calm-border); stroke-width: 1; }
  .num { font-size: 11px; fill: var(--calm-fg-muted); font-variant-numeric: tabular-nums; }
  .end { font-size: 12px; font-weight: 600; fill: var(--calm-fg); }
  .line { fill: none; stroke: var(--calm-accent); stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; }
  .wash { fill: var(--calm-accent); opacity: 0.1; }
  .dot { fill: var(--calm-accent); stroke: var(--calm-surface); stroke-width: 2; }
  .cross { stroke: var(--calm-border-strong); stroke-width: 1; }
  .col { fill: var(--calm-accent); }
  .col.dim { opacity: 0.45; }
  .tip { position: absolute; top: 6px; margin: 0; padding: 0.4rem 0.6rem; max-width: 14rem; pointer-events: none; font-size: 0.8rem; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong); border-radius: 8px; box-shadow: 0 4px 14px rgb(0 0 0 / 0.18); }
  .tip b, .tip span { display: block; }
  .tip span { color: var(--calm-fg-muted); }
</style>
