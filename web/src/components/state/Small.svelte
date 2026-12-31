<!--
  Small: what was left of a project from its first moment to the one that is shown, as the big picture on State has it, in
  a few pixels. How far it is stands in words beside it, so whoever does not see it misses nothing.

    left   the numbers, at even distances
-->
<script>
  let { left } = $props();
  const WIDE = 72, HIGH = 30, EDGE = 4; // the point at the end has room there
  const most = $derived(Math.max(1, ...left));
  const x = $derived((i) => ((i / (left.length - 1)) * (WIDE - EDGE)).toFixed(1)), y = $derived((n) => (HIGH - EDGE - (n / most) * (HIGH - 2 * EDGE)).toFixed(1));
  const line = $derived(left.map((n, i) => (i ? `H${x(i)}V${y(n)}` : `M0 ${y(n)}`)).join(''));
</script>

<svg width={WIDE} height={HIGH} viewBox={`0 0 ${WIDE} ${HIGH}`} aria-hidden="true">
  <path class="area" d={`${line}V${HIGH - EDGE}H0Z`} />
  <path class="line" d={line} />
  <circle cx={WIDE - EDGE} cy={y(left.at(-1))} r="3" />
</svg>

<style>
  svg { display: block; flex: none; color: var(--ink); }
  .area { fill: currentColor; opacity: 0.14; }
  .line { fill: none; stroke: currentColor; stroke-width: 2; }
  circle { fill: currentColor; }
  @media (forced-colors: active) { svg { color: CanvasText; } }
</style>
