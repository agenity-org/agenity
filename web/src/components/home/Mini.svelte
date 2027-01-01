<!--
  Mini: the burn-down of a project as a small shape, for a line of a list: what was left until now, the time that is looked at on a ground of its own,
  and dotted where it goes from here. The number beside it says what it is worth.

    line    { from, to, left[] }, from the daemon
    since   the time from which on it is looked at
    end     { is, likely, pace }, from the daemon
    label   what a reader of the screen hears
-->
<script>
  let { line, since = 0, end = null, label = '' } = $props();
  const HIGH = 44, TOP = 6, FOOT = 5;
  let wide = $state(170);
  const from = $derived(Date.parse(line.from)), to = $derived(Math.max(Date.parse(line.to), from + 60_000)), span = $derived(to - from);
  const likely = $derived(end?.is === 'date' ? Math.max(to, Date.parse(end.likely)) : 0), grows = $derived(end?.is === 'grows');
  // The past has at least half of the width, and all of it where nothing can be said of what comes.
  const past = $derived((wide - 10) * (likely ? Math.max(0.5, span / (likely - from)) : grows ? 0.6 : 1));
  const most = $derived(Math.max(1, ...line.left));
  const x = $derived((t) => 3 + ((Math.max(from, t) - from) / span) * past), y = $derived((n) => HIGH - FOOT - (n / most) * (HIGH - FOOT - TOP));
  const now = $derived(line.left.at(-1)), px = $derived(x(to)), py = $derived(y(now));
  const way = $derived(line.left.map((n, i) => `${i ? 'L' : 'M'}${(3 + (i / Math.max(1, line.left.length - 1)) * past).toFixed(1)} ${y(n).toFixed(1)}`).join(''));
  const ends = $derived(likely ? Math.min(wide - 4, x(likely)) : 0);
  const rises = $derived(grows && end.pace ? Math.max(2, y(now + ((end.pace.left / Math.max(1, end.pace.hours)) * ((wide - px) / past) * span) / 3_600_000)) : 0);
</script>

<div class="mini" bind:clientWidth={wide}>
  <svg width={wide} height={HIGH} role="img" aria-label={label}>
    {#if since}{@const a = Math.min(px - 3, x(since))}<rect class="span" x={a} y="0" width={px - a} height={HIGH - FOOT} />{/if}
    <path class="floor" d={`M0 ${HIGH - FOOT}H${wide}`} />
    <path class="line" d={way} />
    {#if likely && ends > px + 1}<path class="way" d={`M${px} ${py}L${ends} ${HIGH - FOOT}`} />{/if}
    {#if grows}<path class="way grows" d={`M${px} ${py}L${wide} ${rises.toFixed(1)}`} />{/if}
    <circle cx={px} cy={py} r="3.5" />
  </svg>
</div>

<style>
  .mini { min-width: 0; direction: ltr; }
  svg { display: block; overflow: visible; }
  path { fill: none; }
  .floor { stroke: var(--line); }
  .line { stroke: var(--burn, var(--ink)); stroke-width: 2; stroke-linejoin: round; }
  .span { fill: var(--burn, var(--ink)); opacity: 0.2; }
  .way { stroke: var(--burn, var(--ink)); stroke-width: 2; stroke-dasharray: 1.5 4; stroke-linecap: round; }
  .grows { stroke: var(--red); }
  circle { fill: var(--burn, var(--ink)); }
  @media (forced-colors: active) { .line, .way { stroke: CanvasText; } circle { fill: CanvasText; } }
</style>
