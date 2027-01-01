<!--
  Scores: how good a project is, on some axes: their shape, and beside it each of them with its last weeks, what takes the most away from it,
  and the way to its page (ScoreSheet). There is no number over all of them (docs/adr/0047).

    scores    lib/scores.js
    at        the moment that is shown, 0 for now
    now       the time
-->
<script>
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Course from './Course.svelte';
  import Spider from './Spider.svelte';
  import { open, plain, to } from '../../lib/here.svelte.js';
  import { fewOf, scoresAt, wayOf } from '../../lib/scores.js';
  import { w as words } from '../../words/index.js';

  let { scores, at, now } = $props();
  const w = words.scores, WEEKS = 8;

  const is = $derived(scoresAt(scores, at));
  let lit = $state('');
  const href = (axis) => to('score', axis);
  const opens = (e, axis) => { if (!plain(e)) return; e.preventDefault(); open(href(axis)); };
  /** What stands below its name: why there is no score, or what takes the most from it. For a day that is over nobody noted the second. */
  function says(a, i) {
    if (a.score === null) return w.why(a.parts.find((p) => p.part === a.gap) ?? a.parts.find((p) => p.why) ?? {}, !!is.day);
    if (a.held) return w.held(a.held, is.rule.axes[i].hold);
    if (a.low) return w.low(a.low);
    return is.day ? '' : w.full;
  }
  const was = (d, axis) => d.axes.find((a) => a.axis === axis)?.score ?? w.noScore; // an axis can be younger than a day
  const days = $derived(scores.days.filter((d) => !at || d.ends <= at));
  const from = $derived(days[0]?.begins ?? now), until = $derived(at ? days.at(-1)?.ends ?? at : now);
</script>

{#if is}
  <p>{w.lede}{#if is.day}{' '}{w.then(is.day.begins)}{/if}</p>
  <div class="both">
    <Spider axes={is.axes.map((a) => ({ ...a, few: fewOf(a) }))} names={w.axis} {lit} onlit={(axis) => (lit = axis)} onopen={(axis) => open(href(axis))} />
    <Rows label={w.list}>
      {#each is.axes as a, i (a.axis)}
        <Row title={w.axis[a.axis]} more={says(a, i)} href={href(a.axis)} onclick={(e) => opens(e, a.axis)} onmouseenter={() => (lit = a.axis)} onmouseleave={() => (lit = '')} aria-label={w.row(w.axis[a.axis], a.score, says(a, i), a.score === null ? null : fewOf(a))} data-testid={`score-${a.axis}`}>
          {#snippet tail()}
            {@const way = wayOf(scores, a.axis, at, now)}
            {#if way.length > 1 && way.some((d) => d.score !== null)}<span class="way" aria-hidden="true"><Course small {way} {from} {until} /></span>{/if}
            {#if a.score === null}<span class="none" aria-hidden="true">{w.noScore}</span>{:else}{#if fewOf(a) !== null}<span class="none" aria-hidden="true">{w.few(fewOf(a))}</span>{/if}<b class="score" aria-hidden="true">{a.score}</b>{/if}
          {/snippet}
        </Row>
      {/each}
    </Rows>
  </div>
  <details>
    <summary data-leads>{w.table}</summary>
    <div class="wide">
      <table>
        <thead><tr><th scope="col">{w.day}</th>{#each is.axes as a (a.axis)}<th scope="col" class="n">{w.axis[a.axis]}</th>{/each}</tr></thead>
        <tbody>
          {#if !at}<tr><th scope="row">{w.now}</th>{#each is.axes as a (a.axis)}<td class="n">{a.score ?? w.noScore}</td>{/each}</tr>{/if}
          {#each days.toReversed() as d (d.day)}<tr><th scope="row">{w.dayIs(d.begins)}</th>{#each is.axes as a (a.axis)}<td class="n">{was(d, a.axis)}</td>{/each}</tr>{/each}
        </tbody>
      </table>
    </div>
  </details>
{:else}<p>{!at ? w.none : scores.days.length >= WEEKS * 7 ? w.tooOld(WEEKS) : w.early}</p>{/if}

<style>
  p { margin: 0 0 var(--s3); max-width: 64ch; }
  .both { display: grid; gap: var(--s4); margin-bottom: var(--s2); }
  @media (min-width: 900px) { .both { grid-template-columns: minmax(0, 24rem) minmax(0, 1fr); gap: var(--s5); align-items: start; } }
  .score { min-width: 2.4em; text-align: end; font-size: var(--title); font-weight: var(--w-head); font-variant-numeric: tabular-nums; }
  .none { font-size: var(--small); color: var(--soft); }
  .way { display: block; width: 84px; }
  summary { min-height: var(--size-tap); align-content: center; font-size: var(--small); cursor: pointer; }
  .wide { overflow-x: auto; }
  table { border-collapse: collapse; font-size: var(--small); }
  th, td { padding: var(--s1) var(--s4) var(--s1) 0; border-bottom: 1px solid var(--line); text-align: start; font-weight: var(--w-text); white-space: nowrap; }
  thead th { font-weight: var(--w-strong); }
  .n { text-align: end; font-variant-numeric: tabular-nums; }
</style>
