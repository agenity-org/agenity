<!--
  SprintLine: what is left of the promise of the sprint that runs, step by step, beside an even pace. The daemon says each step.

    sprint   { from, until, of, proven, steps: [{ at, left }] }
    now      the moment that is shown
    label    what a reader of the screen hears
-->
<script>
  import { w as words } from '../../words/index.js';
  import { ticksOfTime } from '../../lib/time.js';
  let { sprint, now, label } = $props();
  const w = words.state, t = words.home.numbers;
  const HIGH = 190, TOP = 16, FOOT = 24, SIDE = 30, END = 8;
  let wide = $state(320);
  const from = $derived(Date.parse(sprint.from)), until = $derived(Math.max(Date.parse(sprint.until), from + 60_000));
  const x = $derived((at) => SIDE + ((Math.min(until, Math.max(from, at)) - from) / (until - from)) * (wide - SIDE - END)), y = $derived((n) => HIGH - FOOT - (n / Math.max(1, sprint.of)) * (HIGH - FOOT - TOP));
  const px = $derived(x(now)), left = $derived(sprint.steps.at(-1).left), py = $derived(y(left));
  const way = $derived(sprint.steps.map((s, i) => (i ? `H${x(Date.parse(s.at)).toFixed(1)}V${y(s.left).toFixed(1)}` : `M${x(from).toFixed(1)} ${y(s.left).toFixed(1)}`)).join('') + `H${px.toFixed(1)}`);
  const times = $derived(ticksOfTime(from, until, 4));
  const right = $derived(px > wide - 90);
</script>

<div bind:clientWidth={wide}>
  <svg width={wide} height={HIGH} role="img" aria-label={label}>
    {#each [...new Set([0, Math.round(sprint.of / 2), sprint.of])] as n (n)}<path class="scale" d={`M${SIDE} ${y(n)}H${wide - END}`} /><text x={SIDE - 6} y={y(n) + 4} text-anchor="end">{w.number(n)}</text>{/each}
    {#each times as time (time.at)}{#if x(time.at) < wide - 36}<text x={x(time.at)} y={HIGH - 6}>{w[time.says](time.at)}</text>{/if}{/each}
    <path class="even" d={`M${SIDE} ${y(sprint.of)}L${wide - END} ${y(0)}`} />
    <text class="word" x={wide - END} y={y(0) - 26} text-anchor="end">{t.even}</text>
    <path class="now" d={`M${px} ${TOP}V${y(0)}`} />
    <path class="line" d={way} />
    <circle cx={px} cy={py} r="5" />
    <text class="left" x={px + (right ? -10 : 10)} y={Math.max(TOP + 4, py - 8)} text-anchor={right ? 'end' : 'start'}>{w.isLeft(left)}</text>
  </svg>
</div>

<style>
  div { min-width: 0; direction: ltr; }
  svg { display: block; overflow: visible; }
  path { fill: none; }
  text { font-size: var(--tiny); fill: var(--soft); font-variant-numeric: tabular-nums; }
  .word, .left { paint-order: stroke; stroke: var(--ground); stroke-width: 4px; stroke-linejoin: round; }
  .left { font-size: var(--small); font-weight: var(--w-head); fill: var(--ink); }
  .scale { stroke: var(--line); }
  .even { stroke: var(--soft); stroke-width: 1.4; }
  .now { stroke: var(--edge); stroke-dasharray: 2 4; }
  .line { stroke: var(--burn, var(--ink)); stroke-width: 3; }
  circle { fill: var(--burn, var(--ink)); }
  @media (forced-colors: active) { .line, .even { stroke: CanvasText; } text, circle { fill: CanvasText; } }
</style>
