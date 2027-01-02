<!--
  Pipeline: what somebody has begun and no release has yet: each ticket with the eight steps of its way, and how each of them is (docs/adr/0082). A step leads to
  what happened there, in the sheet of the ticket. Above it where each part runs, below it the checks after each push, with all that a person can do there, and the
  steps that need a key (docs/adr/0059). A step that the project does not have says so, and stands at no ticket.

    repo, of, table, onopen   see Backlog
-->
<script>
  import Empty from '../../parts/Empty.svelte';
  import KindSign from '../../parts/KindSign.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { WAY, chosen, standsAt } from '../../lib/backlog.js';
  import { shown, waitsForMe } from '../../lib/board.svelte.js';
  import { plain } from '../../lib/here.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { to as addressOf } from '../../lib/ticket.svelte.js';
  import w from '../../words/board.js';
  import { w as words } from '../../words/index.js';
  import Checks from '../project/Checks.svelte';
  import Steps from '../project/Steps.svelte';
  import StepSign from './StepSign.svelte';
  import WhereRuns from './WhereRuns.svelte';

  let { repo, of, table, onopen = () => {} } = $props();

  // What the checks say now: with each news of the board, every minute, and when the line is back.
  const path = $derived(of.project === 'default' ? '' : `/teams/${encodeURIComponent(of.project)}/progress`);
  let checks = $state.raw(null), failed = $state('');
  async function reads(from) {
    if (!from) return;
    try { const said = await ask(from); if (from === path) { checks = said.checks ?? null; failed = ''; } } catch (e) { if (from === path) failed = e.message; }
  }
  $effect(() => { table.cards; reads(path); });
  $effect(() => { const at = path, timer = setInterval(() => reads(at), 60_000), end = onBack(() => reads(at)); return () => { clearInterval(timer); end(); }; });
  let keyed = $state.raw(null); // the steps with a key, which the part below reads

  const cards = $derived.by(() => {
    const all = chosen(shown(repo, table).cards, { show: 'all' });
    return [...all.filter((c) => ['work', 'built'].includes(c.column)).sort((a, b) => waitsForMe(b) - waitsForMe(a)), ...all.filter((c) => c.column === 'proven' && c.passed)]; // the log says of a proven one what is behind it as long as it waits for its release
  });
  const lacks = $derived(WAY.filter((s) => !table.steps.includes(s)));
  const has = $derived(new Set(cards.flatMap((c) => standsAt(c, table.steps).map((s) => s.is))));

  function opens(e, c, step) {
    if (!plain(e)) return;
    e.preventDefault();
    onopen(c.number, c.title, step);
  }
  /** The arrow keys go along the steps of a ticket; the tab key goes from ticket to ticket, and everything stands in its sheet too. */
  function along(e) {
    const by = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!by) return;
    const its = [...e.currentTarget.closest('[data-ticket]').querySelectorAll('a')], next = its[its.indexOf(e.currentTarget) + by];
    if (next) { e.preventDefault(); next.focus(); }
  }
</script>

<div class="all" data-testid="pipeline">
  <WhereRuns {table} {checks} {keyed} />
  {#if cards.length}
    <div class="line head"><h3>{w.onWay}</h3>{#each WAY as step (step)}<span aria-hidden="true" class:soft={lacks.includes(step)}>{lacks.includes(step) ? w.noStep[step] : w.stepShort[step]}</span>{/each}</div>
    <ul role="list" aria-label={w.onWay}>
      {#each cards as c (c.number)}
        {@const at = addressOf({ ...of, number: c.number })}
        <li class="line" data-ticket={c.number}>
          <a class="name" href={at} onkeydown={along} onclick={(e) => opens(e, c)}><KindSign kind={c.kind} type={w.type(c.type)} /><span><b>{c.title || w.ticket(c.number)}</b> <span class="no">#{c.number}</span></span></a>
          <ol role="list">
            {#each standsAt(c, table.steps) as { step, is } (step)}
              <li class={is || 'none'} data-step={step}>
                {#if is === 'lacks'}<span class="step">{w.noStep[step]}</span>
                {:else}<a href="{at}/{step}" tabindex="-1" title="{w.stepShort[step]}: {w.stepIs[is]}" onkeydown={along} onclick={(e) => opens(e, c, step)}><StepSign {is} /><span class="step">{w.stepShort[step]}</span><span class="heard">: {w.stepIs[is]}</span></a>{/if}
              </li>
            {/each}
          </ol>
        </li>
      {/each}
    </ul>
    <p class="legend" aria-hidden="true">{#each Object.keys(w.stepIs).filter((is) => has.has(is)) as is (is)}<span><StepSign {is} />{w.stepIs[is]}</span>{/each}</p>
  {:else}<Empty title={w.noneOnWay}>{w.noneOnWayWhy}</Empty>{/if}
  {#if failed && !checks}<Trouble title={w.checksFailed} why={failed} onagain={() => reads(path)} />{/if}
  <Checks {checks} onchange={() => reads(path)} />
  <section aria-label={words.steps.title}><Steps {repo} project={of.project === 'default' ? '' : of.project} bind:all={keyed} /></section>
</div>

<style>
  .all { container: way / inline-size; }
  ul, ol { margin: 0; padding: 0; list-style: none; }
  section { margin-top: var(--s5); }
  .line { --step: 5.5rem; display: grid; grid-template-columns: minmax(0, 1fr) calc(8 * var(--step)); align-items: center; gap: 0 var(--s4); min-height: 52px; padding: var(--s1) var(--s3); border-bottom: 1px solid var(--line); }
  .head { grid-template-columns: minmax(0, 1fr) repeat(8, var(--step)); align-items: end; gap: 0; min-height: 36px; font-size: var(--small); font-weight: var(--w-strong); line-height: 1.2; text-align: center; }
  h3 { margin: 0; font-size: var(--text); font-weight: var(--w-head); text-align: start; }
  .soft { color: var(--soft); font-weight: var(--w-text); }
  a { color: inherit; text-decoration: none; }
  .name { display: flex; align-items: center; gap: var(--s3); min-width: 0; min-height: var(--size-tap); overflow-wrap: anywhere; }
  @media (hover: hover) { .name:hover b { text-decoration: underline; text-underline-offset: 3px; } ol a:hover { background: var(--tint); } }
  .no { color: var(--soft); font-size: var(--small); white-space: nowrap; }
  ol { display: grid; grid-template-columns: repeat(8, minmax(0, 1fr)); }
  ol li { position: relative; display: grid; }
  ol a { display: grid; align-content: center; justify-items: center; min-height: var(--size-tap); border-radius: var(--round); }
  /* The line between two steps is full where the ticket has gone. */
  ol li + li::before { content: ''; position: absolute; top: 21px; inset-inline: calc(-50% + 17px) calc(50% + 17px); height: 2px; background: var(--line); pointer-events: none; }
  ol li:is(.passed, .now, .asks, .runs, .waits, .failed) + li:is(.passed, .now, .asks, .runs, .waits, .failed)::before { background: var(--sun); }
  ol li:is(.lacks, .lacks + li)::before { content: none; }
  .step { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .legend { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s4); margin-top: var(--s2); color: var(--soft); font-size: var(--small); }
  .legend span { display: flex; align-items: center; gap: var(--s1); }
  @container way (max-width: 979px) {
    .line { grid-template-columns: minmax(0, 1fr); padding: var(--s2) 0 var(--s3); }
    .head { padding-block: 0 var(--s1); }
    .head span { display: none; }
    ol a { align-content: start; gap: 2px; padding: 4px 0; }
    ol li + li::before { top: 17px; }
    .step { position: static; width: auto; height: auto; clip-path: none; color: var(--soft); font-size: 0.75rem; line-height: 1.2; text-align: center; overflow-wrap: anywhere; hyphens: auto; }
    .lacks .step { align-self: center; padding: 0 2px; }
    :is(.now, .asks, .failed) .step { color: var(--ink); font-weight: var(--w-strong); }
  }
  @container way (max-width: 599px) {
    ol { grid-template-columns: repeat(4, minmax(0, 1fr)); row-gap: var(--s1); }
    ol li:nth-child(5)::before { content: none; }
  }
</style>
