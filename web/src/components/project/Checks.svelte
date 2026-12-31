<!--
  Checks: how the checks of the last pushes went: what waits and runs, then the newest of each branch, with its log.

    checks   of GET /api/v1/teams/{name}/progress
-->
<script>
  import { ask } from '../../lib/setup.js';

  let { checks: of } = $props();
  const CHECK = { waits: 'waits', runs: 'runs', green: 'green', red: 'red', broke: 'not checked' };
  const checks = $derived.by(() => {
    const seen = new Set(), all = (of?.rounds || []).filter((r) => r.state !== 'ended');
    return all.filter((r) => ['waits', 'runs'].includes(r.state) || (!seen.has(r.branch) && seen.add(r.branch))).slice(0, 8);
  });
  const mute = $derived(Object.values(of?.mute || {})[0] || '');
  let logs = $state({});
  async function log(id) {
    try { logs[id] = (await ask(`/rounds/${id}/log`)).log; } catch (e) { logs[id] = e.message; }
  }
</script>

{#if checks.length || of?.off}
  <h4>Checks after each push</h4>
  {#if of.off}<p class="hint">{of.off}</p>{/if}
  {#if mute}<p class="hint">No result stands at your Git server: {mute}</p>{/if}
  {#if checks.length && of.open?.length}<p class="hint">The code of a check runs on this computer, and here it is not kept from: {of.open.join(', ')}.</p>{/if}
  <ul class="checks" data-testid="checks">
    {#each checks as r (r.id)}
      <li>
        <b class={r.state}>{CHECK[r.state]}</b> {r.branch} <span class="hint">{r.commit.slice(0, 8)}, {r.agent}{#each r.tickets || [] as t (t)}, #{t}{/each}</span>
        {#if r.state === 'runs'}<div class="hint">{r.step}</div>
        {:else if r.state === 'red'}
          <div>{r.step}: <code>{r.first_error || r.words}</code></div>
          <details ontoggle={(e) => e.currentTarget.open && !logs[r.id] && log(r.id)}><summary>The log</summary><pre>{logs[r.id] ?? 'Loading…'}</pre></details>
        {:else if r.state !== 'waits'}<div class="hint">{r.words || (r.no_walk ? 'setup and check passed, and there is no walk yet' : 'setup, check and walk passed')}</div>{/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  h4 { margin: var(--s4) 0 var(--s1); font-size: var(--name); font-weight: var(--w-strong); }
  .hint { color: var(--soft); font-size: var(--small); }
  p { margin: 0 0 var(--s2); max-width: 64ch; }
  ul { margin: 0; padding: 0; list-style: none; }
  li { padding: 0.35rem 0; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
  b { display: inline-block; min-width: 3.2rem; }
  code { overflow-wrap: anywhere; }
  summary { min-height: var(--size-tap); align-content: center; cursor: pointer; }
  pre { max-height: 24rem; overflow: auto; margin: 0.3rem 0; padding: 0.6rem; background: var(--tint); font: var(--small) var(--code); }
</style>
