<!--
  Spider: the scores of a project as one shape. Each axis goes from 0 in the middle to 100 at the edge. An axis without a score has
  no point, and no line leads over it: the shape is open there. It shows the shape and nothing more, for the list beside it has the
  same numbers, their way and the links; so it is no stop for the keyboard and nothing for a reader of the screen.
  For a pointer each part of it leads to the page of its axis. A number that is made of too little for a colour has a hollow point.

    axes     [{ axis, score, few }] in their order, score null for a gap; `few`: of so many tickets, null where they are enough
    names    { axis: what it is called }
    lit      the axis on which a pointer rests, '' for none
    onlit    (axis)
    onopen   (axis): it was pressed
-->
<script>
  import { w as words } from '../../words/index.js';
  let { axes, names, lit = '', onlit = () => {}, onopen = () => {} } = $props();
  const w = words.scores;

  let wide = $state(354);
  const SIDE = 84, TOP = 46, RINGS = [25, 50, 75, 100]; // so much room its words need
  const turn = (i) => (i / axes.length) * 2 * Math.PI;
  const out = $derived(Math.max(...axes.map((_, i) => Math.abs(Math.sin(turn(i)))))); // so much of its radius it goes to the side
  const r = $derived(Math.max(60, Math.min(148, (wide - 2 * SIDE) / 2 / out))), high = $derived(2 * (r + TOP));
  const cx = $derived(wide / 2), cy = $derived(high / 2);
  const at = (i, part) => [cx + Math.sin(turn(i)) * r * part, cy - Math.cos(turn(i)) * r * part];
  const xy = ([x, y]) => `${x.toFixed(1)} ${y.toFixed(1)}`;
  const ring = (part) => `M${axes.map((_, i) => xy(at(i, part))).join('L')}Z`;
  const next = (i) => (i + 1) % axes.length;
  const has = (i) => axes[i].score !== null, few = (a) => a.score !== null && typeof a.few === 'number';
  const point = (i) => at(i, axes[i].score / 100);
  const whole = $derived(axes.every((a) => a.score !== null));
  // From one point to the next where both are there; a point beside a gap has a line to the middle, so that it does not stand there alone.
  const line = $derived(whole ? `M${axes.map((_, i) => xy(point(i))).join('L')}Z` : axes.map((_, i) => (has(i) && has(next(i)) ? `M${xy(point(i))}L${xy(point(next(i)))}` : '')).join(''));
  const area = $derived(whole ? line : axes.map((_, i) => (has(i) && has(next(i)) ? `M${cx} ${cy}L${xy(point(i))}L${xy(point(next(i)))}Z` : '')).join(''));
  const alone = $derived(axes.map((_, i) => (has(i) && !(has(next(i)) && has((i + axes.length - 1) % axes.length)) ? `M${cx} ${cy}L${xy(point(i))}` : '')).join(''));
  const wedge = (i) => { const far = (r + TOP) / r, a = turn(i - 0.5), b = turn(i + 0.5), to = (t) => `${(cx + Math.sin(t) * r * far).toFixed(1)} ${(cy - Math.cos(t) * r * far).toFixed(1)}`; return `M${cx} ${cy}L${to(a)}L${to(b)}Z`; };
  // The words stand outside of the edge, on the side of their axis.
  const word = (i) => { const [x, y] = at(i, 1), s = Math.sin(turn(i)), c = Math.cos(turn(i)); return { x: x + (Math.abs(s) < 0.01 ? 0 : Math.sign(s) * 10), y: Math.abs(s) < 0.01 ? (c > 0 ? y - 28 : y + 20) : y + 0, anchor: Math.abs(s) < 0.01 ? 'middle' : s > 0 ? 'start' : 'end' }; };
</script>

<div class="spider" bind:clientWidth={wide} data-testid="spider">
  <svg width={wide} height={high} viewBox={`0 0 ${wide} ${high}`} aria-hidden="true">
    {#each RINGS as n (n)}<path class="ring" class:edge={n === 100} d={ring(n / 100)} />{/each}
    {#each axes as a, i (a.axis)}<path class="ring" d={`M${cx} ${cy}L${xy(at(i, 1))}`} />{/each}
    <path class="area" d={area} />
    <path class="line" d={line + alone} />
    {#each axes as a, i (a.axis)}{#if has(i)}{@const [x, y] = point(i)}<circle data-axis={a.axis} class:few={few(a)} class:lit={lit === a.axis} cx={x} cy={y} r={lit === a.axis ? 7 : 5} />{/if}{/each}
    {#each [50, 100] as n (n)}{@const [x, y] = [cx + 5, cy - (r * n) / 100]}<text class="scale" {x} y={y + (n === 100 ? 13 : 4)}>{n}</text>{/each}
    {#each axes as a, i (a.axis)}
      {@const t = word(i)}
      <!-- svelte-ignore a11y_mouse_events_have_key_events, a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <g class="axis" class:lit={lit === a.axis} data-wedge={a.axis} onclick={() => onopen(a.axis)} onmouseenter={() => onlit(a.axis)} onmouseleave={() => onlit('')}>
        <path class="wedge" d={wedge(i)} />
        <text x={t.x} y={t.y} text-anchor={t.anchor}><tspan class="name">{names[a.axis]}</tspan><tspan class={has(i) ? 'score' : 'none'} x={t.x} dy={has(i) ? 20 : 17}>{has(i) ? a.score : w.noScore}</tspan>{#if few(a)}<tspan class="none" x={t.x} dy="15">{w.few(a.few)}</tspan>{/if}</text>
      </g>
    {/each}
  </svg>
</div>

<style>
  .spider { min-width: 0; direction: ltr; }
  svg { display: block; overflow: visible; }
  .ring { fill: none; stroke: var(--line); stroke-width: 1; }
  .edge { stroke: var(--edge); }
  .area { fill: var(--ink); opacity: 0.14; }
  .line { fill: none; stroke: var(--ink); stroke-width: 2.5; stroke-linejoin: round; stroke-linecap: round; }
  circle { fill: var(--ink); stroke: var(--ground); stroke-width: 2; }
  .few { fill: var(--ground); stroke: var(--ink); }
  text { font-size: var(--small); fill: var(--ink); }
  .scale { font-size: var(--tiny); fill: var(--soft); paint-order: stroke; stroke: var(--ground); stroke-width: 3px; }
  .name { font-weight: var(--w-strong); }
  .score { font-size: var(--name); font-weight: var(--w-head); font-variant-numeric: tabular-nums; }
  .none { font-size: var(--tiny); fill: var(--soft); }
  .axis { cursor: pointer; }
  .wedge { fill: transparent; }
  .lit .name { text-decoration: underline; text-underline-offset: 3px; }
  @media (forced-colors: active) { .ring { stroke: GrayText; } .line { stroke: CanvasText; } .area { fill: CanvasText; } circle { fill: CanvasText; stroke: Canvas; } .few { fill: Canvas; stroke: CanvasText; } text, .none, .scale { fill: CanvasText; } .scale { stroke: Canvas; } }
</style>
