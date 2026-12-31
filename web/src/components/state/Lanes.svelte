<!--
  Lanes: who worked on what and when, a lane for each agent. A bar is the time in which an agent had a ticket in work, and
  opens it. One that had two at the same time has them one under the other, so that none covers another.

    lanes      of lib/course.js, lanesOf
    from, to   the time that it shows
    onticket   (number)
-->
<script>
  import { calledOf } from '../../lib/chats.svelte.js';
  import { ticksOfTime } from '../../lib/time.js';
  import { w as words } from '../../words/index.js';

  let { lanes, from, to, onticket } = $props();
  const w = words.state;
  let wide = $state(300);
  const part = (t) => `${(((t - from) / (to - from)) * 100).toFixed(2)}%`;
  const times = $derived(ticksOfTime(from, to - ((to - from) * 58) / wide, Math.max(2, Math.floor(wide / 74))));
</script>

<ul class="lanes" role="list" aria-label={w.lanes}>
  {#each lanes as lane (lane.name)}
    <li>
      <span class="name">{calledOf(lane.name)}<small>{w.points(lane.tickets, 'ticket')}</small></span>
      <div class="lane" style:--rows={lane.rows}>
        {#each lane.bars as b (`${b.number}-${b.from}`)}
          <button data-leads class:open={b.open} style:inset-inline-start={part(b.from)} style:width={`max(3px, calc(${part(from + b.to - b.from)} - 2px))`} style:--row={b.row} aria-label={w.hadIt(b, w.long(b.to - b.from))} title={w.hadIt(b, w.long(b.to - b.from))} onclick={() => onticket(b.number)}></button>
        {/each}
      </div>
    </li>
  {/each}
  <li class="axis" aria-hidden="true"><span></span><div bind:clientWidth={wide}>{#each times as t (t.at)}<span style:inset-inline-start={part(t.at)}>{w[t.says](t.at)}</span>{/each}</div></li>
</ul>

<style>
  .lanes { list-style: none; margin: 0; padding: 0; }
  li { display: grid; grid-template-columns: minmax(0, 24%) minmax(0, 1fr); gap: var(--s2); align-items: center; border-bottom: 1px solid var(--line); }
  .name { padding: var(--s1) 0; font-weight: var(--w-strong); overflow-wrap: anywhere; }
  small { display: block; font-size: var(--small); font-weight: var(--w-text); color: var(--soft); }
  .lane { position: relative; isolation: isolate; height: calc(var(--rows) * 30px + 14px); overflow: clip; }
  button { position: absolute; top: calc(var(--row) * 30px + 8px); height: 28px; padding: 0; border: 0; background: var(--ink); cursor: pointer; }
  /* A short time is a small bar, and a finger is not: what lies around it belongs to it too, but never what another bar covers. */
  button::after { content: ''; position: absolute; z-index: -1; inset: -8px min(0px, calc((100% - var(--size-tap)) / 2)); }
  .open { background: var(--sea); }
  @media (hover: hover) { button:hover { outline: 2px solid var(--ink); outline-offset: 1px; } }
  .axis { border-bottom: 0; }
  .axis div { position: relative; height: 26px; }
  .axis div span { position: absolute; top: 0; padding: 6px 0 0 4px; border-inline-start: 1.3px solid var(--ink); font-size: var(--tiny); white-space: nowrap; }
  @media (forced-colors: active) { button { background: CanvasText; } .open { background: Highlight; } }
</style>
