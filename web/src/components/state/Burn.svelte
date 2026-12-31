<!--
  Burn: what was left of a project at each moment, with all that there was to do above it and what waits for its
  proof as a band, and from now on the way to its likely and its safe end. One point stands on it; whoever drags
  it, or the slider under it, goes to that moment.

    course    lib/course.js
    at        the moment that is shown, 0 for now
    now       the time
    unit      "point" or "ticket"
    ongo      (time): go there. 0 is now
    onrest    the hand is off the point again
    side      what stands beside the slider
-->
<script>
  import { drawing, linesAt, momentAt } from '../../lib/course.js';
  import { ticksOfTime } from '../../lib/time.js';
  import { w as words } from '../../words/index.js';

  let { course, at, now, unit, ongo, onrest, side } = $props();
  const w = words.state;

  const id = $props.id();
  const RIGHT = 116, TAG = 132, TOP = 40, FOOT = 30, EDGE = 32, WORD = 58, REACH = 7; // so near to the end is now
  let wide = $state(354);
  const high = $derived(wide < 560 ? 226 : 260);
  const floor = $derived(high - FOOT);
  const begin = $derived(course.at[0]), end = $derived(Math.max(now, course.at[course.many - 1]));
  const span = $derived(Math.max(end - begin, 60_000));
  // One scale for what was and for what comes. The past makes room for the end of the project, but never more than half.
  const ahead = $derived(course.when?.safe > end ? course.when : null);
  const width = $derived(Math.floor(Math.max(60, wide / 2, Math.min(wide - RIGHT, ahead ? (wide - EDGE) / (1 + (ahead.safe - end) / span) : wide))));
  const comes = $derived((t) => (Math.max(0, t - begin) / span) * width);
  const x = $derived((t) => (Math.min(Math.max(t - begin, 0), span) / span) * width);
  const drawn = $derived(drawing(course, end, width));
  const likely = $derived(ahead && comes(ahead.likely)), safe = $derived(ahead && comes(ahead.safe));
  const flag = $derived(ahead && (safe - likely < 46 || likely > wide - 40) ? 26 : 12); // its word has no room beside the other, so it stands over it
  const y = $derived((n) => floor - (n / drawn.most) * (floor - TOP));

  // The words for the dotted line stand over the highest place that it has along them.
  const inAll = $derived(w.inAll(course.lines.scope[course.many - 1], unit));
  let inAllWide = $state(110);
  const above = $derived.by(() => {
    const from = width - 14 - inAllWide - 3;
    let high = 0, before = 0;
    for (const [px, n] of drawn.scope) { if (px < from) before = n; else high = Math.max(high, n); }
    return y(Math.max(high, before));
  });

  // While the point moves, only what is cut off and the point change.
  const way = (points) => points.map(([px, n], i) => (i ? `H${px}V${y(n).toFixed(1)}` : `M${px} ${y(n).toFixed(1)}`)).join('') + `H${width}`;
  const left = $derived(way(drawn.left)), scope = $derived(way(drawn.scope)), unproven = $derived(way(drawn.unproven));
  const until = $derived(Math.min(ahead ? ahead.safe : end, begin + (span * (wide - WORD)) / width)); // the word of a time stands to the right of it
  const times = $derived(ticksOfTime(begin, until, Math.max(2, Math.floor(comes(until) / 74))));

  const place = $derived(momentAt(course, at));
  const lines = $derived(linesAt(course, place));
  const px = $derived(at ? x(at) : width), py = $derived(y(lines.left));
  // The words beside the point stand over the way that comes, and over the words of its end. In the past they stand under the
  // point where the dotted line is in their way, or the words that stand over it.
  let leftWide = $state(70), waitsWide = $state(90);
  const besideWide = $derived(Math.max(leftWide, lines.built ? waitsWide : 0));
  const measured = (says, set) => (el) => { void says; set(el.getComputedTextLength() * 1.04); };
  const low = $derived(at && ((py - y(lines.scope) < 40 && px > width - 130 && lines.scope > lines.left)
    || (px + 13 + besideWide > width - 14 - inAllWide && py - 6 > above - 24 && py - (lines.built ? 40 : 23) < above - 5)));
  const beside = $derived(low ? py + (lines.built ? 41 : 24) : Math.min(py - 6, floor - (ahead && !at ? flag + 22 : 6)));

  // The time of the point stands on the axis under it, so that nothing else has to make room while it moves.
  const tag = $derived(Math.min(Math.max(0, px - TAG / 2), wide - TAG));
  const covered = $derived((t) => at && comes(t) + 56 > tag && comes(t) < tag + TAG);

  let over = $state(-1); // the pointer rests here
  const overAt = $derived(over < 0 ? 0 : begin + (over / width) * span);
  const overLines = $derived(over < 0 ? null : linesAt(course, momentAt(course, overAt)));

  const goes = (p) => ongo(p >= width - REACH ? 0 : begin + (Math.max(0, p) / width) * span);
  let hand = null; // { id, x, moves }
  let box;
  const inside = (e) => e.clientX - box.getBoundingClientRect().left;
  function down(e) {
    if (e.button) return;
    hand = { id: e.pointerId, x: inside(e), moves: e.pointerType === 'mouse' };
    if (hand.moves) { box.setPointerCapture(e.pointerId); over = -1; goes(hand.x); }
  }
  // A finger can also want to move the page up, so it has to go sideways first. The browser says pointercancel when it takes it.
  function move(e) {
    const p = inside(e);
    if (!hand) { over = e.pointerType === 'mouse' && p >= 0 && p <= width ? p : -1; return; }
    if (!hand.moves && Math.abs(p - hand.x) > 5) { hand.moves = true; box.setPointerCapture(e.pointerId); }
    if (hand.moves) goes(p);
  }
  function up(e) {
    if (!hand) return;
    if (!hand.moves) goes(inside(e)); // a tap
    hand = null;
    onrest();
  }
  const cancel = () => { if (hand?.moves) onrest(); hand = null; };

  const DAY = 86_400_000;
  function key(e) {
    const t = at || end;
    const to = {
      ArrowLeft: () => { const i = momentAt(course, t); return course.at[at && course.at[i] < t ? i : Math.max(0, i - 1)]; },
      ArrowRight: () => course.at[momentAt(course, t) + 1] ?? 0,
      PageUp: () => Math.max(begin, t - DAY), PageDown: () => (t + DAY < end ? t + DAY : 0),
      Home: () => begin, End: () => 0,
    }[{ ArrowDown: 'ArrowLeft', ArrowUp: 'ArrowRight' }[e.key] ?? e.key];
    if (!to || e.altKey || e.ctrlKey || e.metaKey) return;
    e.preventDefault();
    const is = to();
    ongo(is >= end ? 0 : is);
    onrest();
  }
</script>

<!-- What it shows can be read and reached with the slider; the hand on the picture is the short way. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="burn" bind:this={box} bind:clientWidth={wide} onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={cancel} onpointerleave={() => { if (!hand) over = -1; }}>
  <svg width={wide} height={high} role="img" aria-label={w.burn(lines, unit, begin, !at && ahead)}>
    <defs>
      <clipPath id={`${id}-until`}><rect x="0" y="0" width={px} height={high} /></clipPath>
      <clipPath id={`${id}-all`}><rect x="0" y="0" width={wide} height={high} /></clipPath>
      <pattern id={`${id}-waits`} width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><rect width="2.6" height="7" /></pattern>
    </defs>
    <path class="area rest" d={`${left}V${floor}H0Z`} />
    <path class="line rest" d={left} />
    <g clip-path={`url(#${id}-until)`}>
      <path class="area" d={`${left}V${floor}H0Z`} />
      <path class="band" fill={`url(#${id}-waits)`} d={`${left}V${floor}H0Z`} />
      <path class="area bare" d={`${unproven}V${floor}H0Z`} />
      <path class="area" d={`${unproven}V${floor}H0Z`} />
      <path class="line" d={left} />
    </g>
    {#if ahead && !at}
      <g clip-path={`url(#${id}-all)`} data-testid="end">
        <path class="area comes" d={`M${width} ${py}L${likely} ${floor}H${safe}Z`} />
        <path class="way" d={`M${width} ${py}L${likely} ${floor}`} />
        <path class="end" d={`M${likely} ${floor}v${-flag}M${safe} ${floor}v-12`} />
      </g>
      {#if likely < wide - 4}<text class="on" x={likely > wide - 40 ? wide : likely + 5} y={floor - flag - 5} text-anchor={likely > wide - 40 ? 'end' : 'start'}>{w.likely}</text>{/if}
      {#if safe < wide - 4}<text class="on" x={safe + 32 > wide ? wide : safe + 5} y={floor - 17} text-anchor={safe + 32 > wide ? 'end' : 'start'}>{w.safe}</text>{/if}
    {/if}
    <path class="all" d={scope} />
    <path class="floor" d={`M0 ${floor}H${wide}`} />
    {#each drawn.marks as m (m)}<circle cx={m} cy={floor} r="3" />{/each}
    {#each times as t (t.at)}
      <path class="tick" d={`M${comes(t.at)} ${floor}v14`} />
      {#if !covered(t.at)}<text x={comes(t.at) + 4} y={floor + 18}>{w[t.says](t.at)}</text>{/if}
    {/each}
    <text class="scope" x={width - 14} y={above - 9} text-anchor="end" {@attach measured(inAll, (n) => (inAllWide = n))}>{inAll}</text>
    {#if overLines}
      <path class="tick" d={`M${over} ${TOP}V${floor}`} />
      <circle class="spot" cx={over} cy={y(overLines.left)} r="4" />
    {/if}
    <path class="until" d={`M${px} ${py}V${floor}`} />
    {#if at}
      <rect class="tag" x={tag} y={floor + 4} width={TAG} height="22" />
      <text class="time" x={tag + TAG / 2} y={floor + 19} text-anchor="middle">{w.when(at)}</text>
    {/if}
    <circle class="point" cx={px} cy={py} r="7" />
    <text class="now" x={px + 13} y={lines.built ? beside - 17 : beside} {@attach measured(lines.left, (n) => (leftWide = n))}>{w.isLeft(lines.left)}</text>
    {#if lines.built}<text class="waits" x={px + 13} y={beside} {@attach measured(lines.built, (n) => (waitsWide = n))}>{w.waits(lines.built)}</text>{/if}
  </svg>
  {#if overLines}<p class="tip" style={over > wide / 2 ? `right:${wide - over + 10}px` : `left:${over + 10}px`}><b>{w.isLeft(overLines.left)}</b>{w.when(overAt)}</p>{/if}
</div>
<div class="scrub">
  <input type="range" data-leads min={begin} max={end} step="any" value={at || end} style={`width:${width + 30}px`} aria-label={w.slider} aria-valuetext={w.atMoment(at, lines, unit)}
    oninput={(e) => goes(x(e.currentTarget.valueAsNumber))} onchange={onrest} onkeydown={key} />
  {@render side?.()}
</div>

<style>
  .burn { position: relative; touch-action: pan-y; cursor: grab; user-select: none; -webkit-user-select: none; }
  .burn:active { cursor: grabbing; }
  svg { display: block; overflow: visible; }
  text { font-size: var(--tiny); fill: var(--ink); }
  .now, .waits, .on { paint-order: stroke; stroke: var(--ground); stroke-width: 4px; stroke-linejoin: round; } /* it can stand on the line */
  .now { font-size: var(--name); font-weight: var(--w-head); }
  .line { fill: none; stroke: var(--ink); stroke-width: 4; }
  .rest { opacity: 0.4; }
  .area { fill: var(--ink); opacity: 0.22; }
  .area.rest { opacity: 0.09; }
  .area.bare { fill: var(--ground); opacity: 1; }
  .area.comes { opacity: 0.16; }
  .way { fill: none; stroke: var(--ink); stroke-width: 2.5; stroke-dasharray: 7 5; }
  .end { stroke: var(--ink); stroke-width: 2.5; }
  .on { font-weight: var(--w-strong); }
  .band { opacity: 0.55; }
  pattern rect { fill: var(--ink); }
  .all { fill: none; stroke: var(--ink); stroke-width: 2; stroke-dasharray: 2 5; }
  .floor, .tick { fill: none; stroke: var(--ink); stroke-width: 1.3; }
  .until { stroke: var(--ink); stroke-width: 2; }
  circle, .tag { fill: var(--ink); }
  .point { fill: var(--sun); stroke: var(--ink); stroke-width: 4; }
  .time { fill: var(--ground); font-weight: var(--w-strong); font-variant-numeric: tabular-nums; }
  .tip { position: absolute; top: 0; margin: 0; padding: 0.35rem 0.6rem; pointer-events: none; background: var(--ink); color: var(--ground); font-size: var(--small); line-height: 1.3; white-space: nowrap; }
  .tip b { display: block; }
  .scrub { display: flex; align-items: center; height: 48px; }
  input { appearance: none; -webkit-appearance: none; flex: none; height: 44px; margin: 0 0 0 -15px; background: transparent; cursor: grab; touch-action: pan-y; }
  input:focus { outline: none; }
  input::-webkit-slider-runnable-track { height: 6px; border-radius: 3px; background: linear-gradient(var(--ink) 0 0) center / calc(100% - 30px) 100% no-repeat; }
  input::-moz-range-track { height: 6px; border-radius: 3px; background: var(--ink); }
  input::-webkit-slider-thumb { -webkit-appearance: none; width: 30px; height: 30px; margin-top: -12px; border: 6px solid var(--ink); border-radius: 50%; background: var(--sun); }
  input::-moz-range-thumb { width: 18px; height: 18px; border: 6px solid var(--ink); border-radius: 50%; background: var(--sun); }
  input:focus-visible::-webkit-slider-thumb { box-shadow: 0 0 0 3px var(--ground), 0 0 0 6px var(--ink); }
  input:focus-visible::-moz-range-thumb { box-shadow: 0 0 0 3px var(--ground), 0 0 0 6px var(--ink); }
  @media (forced-colors: active) { .line, .all, .floor, .tick, .until, .point { stroke: CanvasText; } text { fill: CanvasText; } input { appearance: auto; -webkit-appearance: auto; } }
</style>
