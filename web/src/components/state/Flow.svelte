<!--
  Flow: how much of a project stood where at each moment, one band on the other: proven at the bottom, then what waits for
  its proof, what is in work, and what nobody has begun. All together are the points that there were. A band that grows
  wider is a queue.

    course   lib/course.js
    at       the moment that is shown, 0 for now
    now      the time
    unit     "point" or "ticket"
-->
<script>
  import { bandsOf, linesAt, momentAt } from '../../lib/course.js';
  import { ticksOfTime } from '../../lib/time.js';
  import { w as words } from '../../words/index.js';

  let { course, at, now, unit } = $props();
  const w = words.state;

  const id = $props.id();
  const HIGH = 220, TOP = 8, FOOT = 26, floor = HIGH - FOOT;
  let wide = $state(354), over = $state(-1);

  const begin = $derived(course.at[0]), end = $derived(Math.max(now, course.at[course.many - 1])), span = $derived(Math.max(end - begin, 60_000));
  const x = $derived((t) => (Math.min(Math.max(t - begin, 0), span) / span) * wide);
  const drawn = $derived(bandsOf(course, end, wide));
  const y = $derived((n) => (floor - (n / drawn.most) * (floor - TOP)).toFixed(1));
  // The edge over each band, from left to right; a band is what lies between its edge and the one below it.
  const edges = $derived(drawn.edges.map((edge) => edge.map(([px, n], i) => (i ? `H${px}V${y(n)}` : `M${px} ${y(n)}`)).join('') + `H${wide}`));
  const times = $derived(ticksOfTime(begin, end - (span * 58) / wide, Math.max(2, Math.floor(wide / 74))));

  // The words under it are the legend and the numbers at once, of the moment that is shown or of the one under the pointer.
  const said = $derived(linesAt(course, momentAt(course, over < 0 ? at : begin + (over / wide) * span)));
  const bands = $derived(w.bands.map(([name, from], i) => ({ name, i, n: from.reduce((n, key) => n + said[key], 0) })));
  const look = (e) => { const p = e.clientX - e.currentTarget.getBoundingClientRect().left; over = p >= 0 && p <= wide ? p : -1; };
</script>

<!-- The pointer only changes the numbers under it, and they are there without it for the moment that the page shows. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="flow" bind:clientWidth={wide} onpointermove={look} onpointerdown={look} onpointerleave={() => (over = -1)}>
  <svg width={wide} height={HIGH} role="img" aria-label={w.flow(unit)}>
    <defs>
      <clipPath id={`${id}-until`}><rect x="0" y="0" width={at ? x(at) : wide} height={HIGH} /></clipPath>
      <pattern id={`${id}-waits`} width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><rect class="hatch" width="2.6" height="7" /></pattern>
    </defs>
    <g clip-path={`url(#${id}-until)`}>
      {#each [3, 2, 1, 0] as i (i)}
        <path class={`band b${i}`} d={`${edges[i]}V${floor}H0Z`} />
        {#if i === 1}<path fill={`url(#${id}-waits)`} d={`${edges[i]}V${floor}H0Z`} />{/if}
      {/each}
    </g>
    {#if at || over >= 0}<path class="here" d={`M${over < 0 ? x(at) : over} ${TOP}V${floor}`} />{/if}
    <path class="floor" d={`M0 ${floor}H${wide}`} />
    {#each times as t (t.at)}<path class="floor" d={`M${x(t.at)} ${floor}v14`} /><text x={x(t.at) + 4} y={floor + 18}>{w[t.says](t.at)}</text>{/each}
  </svg>
  <ul role="list" aria-label={w.whereItStands}>
    {#each bands as b (b.name)}<li><i class={`b${b.i}`} aria-hidden="true"></i>{b.name} <b>{w.number(b.n)}</b></li>{/each}
  </ul>
  <p class="when">{over < 0 ? (at ? w.when(at) : w.nowWord) : w.when(begin + (over / wide) * span)}</p>
</div>

<style>
  .flow { touch-action: pan-y; }
  svg { display: block; overflow: visible; }
  .band { stroke: var(--ground); stroke-width: 1.5; }
  .b0 { fill: var(--ink); background: var(--ink); }
  .b1 { fill: var(--sun); background: repeating-linear-gradient(135deg, var(--on-sun) 0 2px, var(--sun) 2px 6px); }
  .b2 { fill: var(--sea); background: var(--sea); }
  .b3 { fill: var(--line); background: var(--line); }
  .hatch { fill: var(--on-sun); }
  .floor { stroke: var(--ink); stroke-width: 1.3; }
  .here { stroke: var(--ink); stroke-width: 2; }
  text { font-size: var(--tiny); fill: var(--ink); }
  ul { list-style: none; display: flex; flex-wrap: wrap; gap: var(--s1) var(--s4); margin: var(--s2) 0 0; padding: 0; font-size: var(--small); }
  li { display: flex; align-items: center; gap: 6px; }
  li i { width: 16px; height: 16px; outline: 1px solid var(--edge); outline-offset: -1px; }
  li b { font-variant-numeric: tabular-nums; }
  .when { margin: 2px 0 0; font-size: var(--small); color: var(--soft); }
  @media (forced-colors: active) { .band { fill: Canvas; stroke: CanvasText; } li i { forced-color-adjust: none; } }
</style>
