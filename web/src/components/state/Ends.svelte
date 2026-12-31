<!--
  Ends: when the possible courses of a project end, how many in each part of the time, with the likely and the safe end.

    when   of lib/course.js, with a date
-->
<script>
  import { w as words } from '../../words/index.js';

  let { when } = $props();
  const w = words.state;

  const HIGH = 168, TOP = 30, FOOT = 26, HOUR = 3_600_000;
  const floor = HIGH - FOOT;
  let wide = $state(354), here = $state(-1);

  const likely = $derived((when.likely - when.at) / HOUR), safe = $derived((when.safe - when.at) / HOUR);
  // Some courses can take very long. The picture ends where nearly all have, and never before the safe end.
  const until = $derived(Math.max(1, safe, when.ends[Math.floor(when.ends.length * 0.97)]));
  const size = $derived(Math.max(1, Math.ceil(until / Math.max(6, Math.floor(wide / 18))))); // hours of a bar
  const bars = $derived.by(() => {
    const all = Array.from({ length: Math.ceil((until + 0.01) / size) }, (_, i) => ({ from: i * size, to: (i + 1) * size, many: 0 }));
    for (const end of when.ends) { const i = Math.ceil(end / size) - 1; if (all[Math.max(0, i)]) all[Math.max(0, i)].many++; }
    return all;
  });
  const span = $derived(bars.length * size), most = $derived(Math.max(...bars.map((b) => b.many)));
  const x = $derived((hours) => (hours / span) * wide);
  const at = (hours) => when.at + hours * HOUR;
  const look = (e) => { const i = Math.floor(((e.clientX - e.currentTarget.getBoundingClientRect().left) / wide) * bars.length); here = bars[i] ? i : -1; };
  const roomy = $derived(wide - x(safe) > 44); // for its word behind the line
</script>

<!-- The two dates stand as words above it; the pointer only says how many end in one part. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="ends" bind:clientWidth={wide} onpointermove={look} onpointerdown={look} onpointerleave={() => (here = -1)}>
  <svg width={wide} height={HIGH} role="img" aria-label={w.ends(when)}>
    {#each bars as b, i (b.from)}
      {#if b.many}<rect data-many={b.many} class={b.to <= likely ? 'first' : b.to <= safe ? 'then' : 'late'} class:dim={here >= 0 && here !== i} x={x(b.from) + 1} width={Math.max(1, x(size) - 2)} y={floor - (b.many / most) * (floor - TOP)} height={(b.many / most) * (floor - TOP)} />{/if}
    {/each}
    <path d={`M0 ${floor}H${wide}`} />
    <path class="mark" d={`M${x(likely)} ${floor}V8M${x(safe)} ${floor}V8`} />
    <text class="on" x={x(likely) - 6} y="18" text-anchor="end">{w.likely}</text>
    <text class="on" x={x(safe) + (roomy ? 6 : -6)} y={roomy || x(safe) - x(likely) > 48 ? 18 : 34} text-anchor={roomy ? 'start' : 'end'}>{w.safe}</text>
    <text x="0" y={HIGH - 8}>{w.nowWord}</text>
    <text x={wide} y={HIGH - 8} text-anchor="end">{w.when(at(span))}</text>
  </svg>
  {#if here >= 0}<p role="status" style={x(bars[here].from) > wide / 2 ? `right:${wide - x(bars[here].from) + 8}px` : `left:${x(bars[here].to) + 8}px`}><b>{w.endHere(bars[here].many, when.ends.length)}</b>{w.between(at(bars[here].from), at(bars[here].to))}</p>{/if}
</div>

<style>
  .ends { position: relative; touch-action: pan-y; }
  svg { display: block; overflow: visible; }
  .first { fill: var(--ink); }
  .then { fill: var(--sea); }
  .late { fill: var(--edge); }
  .dim { opacity: 0.45; }
  path { stroke: var(--ink); stroke-width: 1.3; }
  .mark { stroke-width: 2.5; }
  text { font-size: var(--tiny); fill: var(--ink); }
  .on { font-weight: var(--w-strong); paint-order: stroke; stroke: var(--ground); stroke-width: 4px; stroke-linejoin: round; }
  p { position: absolute; top: 0; padding: var(--s1) var(--s2); pointer-events: none; background: var(--ink); color: var(--ground); font-size: var(--small); line-height: 1.3; white-space: nowrap; }
  b { display: block; }
  @media (forced-colors: active) { rect { fill: CanvasText; } path { stroke: CanvasText; } text { fill: CanvasText; } }
</style>
