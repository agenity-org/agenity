<!--
  WhereRuns: where a push goes: the Git server, the checks, the test place and the release, each with the place where it is now. Each leads to its job in Connectors.

    table    see Backlog
    checks   what the daemon says of them (delivery.Shown), null while nobody knows
    keyed    the steps with a key (GET /api/v1/steps), null while nobody knows
-->
<script>
  import Icon from '../Icon.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { w as words } from '../../words/index.js';
  let { table, checks = null, keyed = null } = $props();
  const w = words.board, t = words.places;
  const parts = $derived([
    { id: 'git', sign: 'project', is: table.server },
    { id: 'checks', sign: 'check', is: checks && (checks.off ? w.noStep.checked : t.runsAt(checks)) },
    { id: 'tests', sign: 'test', is: checks && (t.testsAt(checks) || w.noStep.tried) },
    { id: 'release', sign: 'news', is: keyed && (t.releasesTo(keyed, table.steps) || w.noStep.rolled_out) },
  ]);
</script>

<ul role="list" aria-label={w.whereRuns} data-testid="where-runs">
  {#each parts as p (p.id)}
    <li><a href={to('connectors', 'job', p.id === 'git' ? 'code' : p.id)} data-part={p.id}><Icon name={p.sign} size={20} /><span><small>{t.parts[p.id]}</small><b>{p.is || '…'}</b></span></a></li>
  {/each}
</ul>

<style>
  ul { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); margin: 0 0 var(--s4); padding: 0; border: 1px solid var(--line); border-radius: var(--round); list-style: none; }
  li { position: relative; display: grid; min-width: 0; }
  a { display: flex; align-items: center; gap: var(--s3); min-width: 0; min-height: 56px; padding: var(--s2) var(--s4); color: inherit; text-decoration: none; }
  a > :global(svg) { flex: 0 0 auto; color: var(--soft); }
  /* From one to the next: the point of an arrow on the line between them. */
  li + li { border-inline-start: 1px solid var(--line); }
  li + li::before { content: ''; position: absolute; top: calc(50% - 5px); inset-inline-start: -5px; width: 8px; height: 8px; border: solid var(--edge); border-width: 2px 2px 0 0; background: var(--ground); transform: rotate(45deg); }
  span { display: grid; min-width: 0; overflow-wrap: anywhere; line-height: 1.3; }
  small { color: var(--soft); font-size: var(--small); }
  @media (hover: hover) { a:hover b { text-decoration: underline; text-underline-offset: 3px; } }
  @container way (max-width: 719px) {
    ul { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    a { padding: var(--s2) var(--s3); }
    li:nth-child(3) { border-inline-start: 0; }
    li:nth-child(3)::before { content: none; }
    li:nth-child(n + 3) { border-top: 1px solid var(--line); }
  }
</style>
