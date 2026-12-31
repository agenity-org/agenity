<!--
  Pipeline: what somebody has begun and nobody has proven yet: each ticket with the steps that are behind it and the one at which it is. Below it the checks after
  each push, with all that a person can do there, and the steps that need a key (docs/adr/0059). A project has only the steps that somebody does there (internal/ledger).

    repo, of, table, onopen   see Backlog
-->
<script>
  import Empty from '../../parts/Empty.svelte';
  import Icon from '../Icon.svelte';
  import KindSign from '../../parts/KindSign.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { chosen, standsAt } from '../../lib/backlog.js';
  import { shown, waitsForMe } from '../../lib/board.svelte.js';
  import { plain } from '../../lib/here.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { to as addressOf } from '../../lib/ticket.svelte.js';
  import w from '../../words/board.js';
  import { w as words } from '../../words/index.js';
  import Checks from '../project/Checks.svelte';
  import Steps from '../project/Steps.svelte';

  let { repo, of, table, onopen = () => {} } = $props();
  const SIGN = { passed: 'check', failed: 'close', runs: 'reload', asks: 'question' };

  // What the checks say now: with each news of the board, every minute, and when the line is back.
  const path = $derived(of.project === 'default' ? '' : `/teams/${encodeURIComponent(of.project)}/progress`);
  let checks = $state.raw(null), failed = $state('');
  async function reads(from) {
    if (!from) return;
    try { const said = await ask(from); if (from === path) { checks = said.checks ?? null; failed = ''; } } catch (e) { if (from === path) failed = e.message; }
  }
  $effect(() => { table.cards; reads(path); });
  $effect(() => { const at = path, timer = setInterval(() => reads(at), 60_000), end = onBack(() => reads(at)); return () => { clearInterval(timer); end(); }; });
  const checked = $derived(new Set((checks?.rounds ?? []).filter((r) => ['waits', 'runs'].includes(r.state)).flatMap((r) => r.tickets ?? [])));

  const cards = $derived(chosen(shown(repo, table).cards, {}).filter((c) => ['work', 'built'].includes(c.column)).sort((a, b) => waitsForMe(b) - waitsForMe(a)));
  const steps = $derived(table.steps.filter((s) => !['wishes', 'ready'].includes(s)));
</script>

<div class="all" data-testid="pipeline" style:--n={steps.length}>
  {#if cards.length}
    <div class="line head" aria-hidden="true"><span></span>{#each steps as step (step)}<span>{w.stepShort[step]}</span>{/each}</div>
    <ul role="list" aria-label={w.onWay}>
      {#each cards as c (c.number)}
        <li class="line" data-ticket={c.number}>
          <a href={addressOf({ ...of, number: c.number })} onclick={(e) => { if (!plain(e)) return; e.preventDefault(); onopen(c.number, c.title); }}><KindSign kind={c.kind} type={w.type(c.type)} /><span><b>{c.title || w.ticket(c.number)}</b> <span class="no">#{c.number}</span></span></a>
          <ol role="list">
            {#each standsAt(c, table.steps, checked.has(c.number)) as { step, is } (step)}
              <li class={is || 'none'} data-step={step} title="{w.stepShort[step]}: {w.stepIs[is]}"><span class="cell">{#if SIGN[is]}<Icon name={SIGN[is]} size={16} />{/if}</span><span class="step">{w.stepShort[step]}</span><span class="heard">: {w.stepIs[is]}</span></li>
            {/each}
          </ol>
        </li>
      {/each}
    </ul>
  {:else}<Empty title={w.noneOnWay}>{w.noneOnWayWhy}</Empty>{/if}
  {#if failed && !checks}<Trouble title={w.checksFailed} why={failed} onagain={() => reads(path)} />{/if}
  <Checks {checks} onchange={() => reads(path)} />
  <section aria-label={words.steps.title}><Steps {repo} /></section>
</div>

<style>
  .all { container: way / inline-size; }
  ul, ol { margin: 0; padding: 0; list-style: none; }
  section { margin-top: var(--s5); }
  .line { display: grid; grid-template-columns: minmax(0, 1fr) calc(var(--n) * 6.5rem); align-items: center; gap: 0 var(--s4); min-height: 52px; padding: var(--s1) var(--s3); border-bottom: 1px solid var(--line); }
  .head { grid-template-columns: minmax(0, 1fr) repeat(var(--n), 6.5rem); gap: 0; min-height: 36px; color: var(--soft); font-size: var(--small); font-weight: var(--w-strong); text-align: center; }
  a { display: flex; align-items: center; gap: var(--s3); min-width: 0; min-height: var(--size-tap); color: inherit; text-decoration: none; overflow-wrap: anywhere; }
  @media (hover: hover) { a:hover b { text-decoration: underline; text-underline-offset: 3px; } }
  .no { color: var(--soft); font-size: var(--small); white-space: nowrap; }
  ol { display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); }
  /* The line between two steps is full where the ticket has gone. */
  ol li { position: relative; display: grid; justify-items: center; }
  ol li + li::before { content: ''; position: absolute; top: 13px; inset-inline: calc(-50% + 17px) calc(50% + 17px); height: 2px; background: var(--line); }
  ol li:is(.passed, .now, .asks, .runs, .failed) + li:is(.passed, .now, .asks, .runs, .failed)::before { background: var(--sun); }
  .cell { display: grid; place-items: center; width: 28px; height: 28px; border-radius: var(--round-full); }
  .passed .cell { background: var(--sun); color: var(--on-sun); }
  .now .cell { box-shadow: inset 0 0 0 3px var(--sun); }
  .now .cell::after { content: ''; width: 10px; height: 10px; border-radius: inherit; background: var(--sun); }
  .runs .cell { box-shadow: inset 0 0 0 2px var(--sun); color: var(--sun); }
  .failed .cell { box-shadow: inset 0 0 0 2px var(--warn); color: var(--warn); }
  .asks .cell { background: var(--red); color: var(--ground); }
  .none .cell::after { content: ''; width: 8px; height: 8px; border-radius: inherit; background: var(--edge); }
  .step { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  @media (prefers-reduced-motion: no-preference) { .runs .cell :global(svg) { animation: turns 1.6s linear infinite; } @keyframes turns { to { transform: rotate(360deg); } } }
  @container way (max-width: 859px) {
    .head { display: none; }
    .line { grid-template-columns: minmax(0, 1fr); padding: var(--s2) 0 var(--s3); }
    .step { position: static; width: auto; height: auto; clip-path: none; color: var(--soft); font-size: 0.75rem; line-height: 1.2; text-align: center; hyphens: auto; }
    .now .step, .asks .step { color: var(--ink); font-weight: var(--w-strong); }
  }
  @media (forced-colors: active) { .cell { forced-color-adjust: none; } }
</style>
