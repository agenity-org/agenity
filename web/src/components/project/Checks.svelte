<!--
  Checks: the checks after each push of one project (docs/adr/0030 and 0039). What waits and runs, then the newest of each
  branch: how it ended, where it ran and why there. One that waits says what for and for how long.

    checks     what the daemon says of them (delivery.Shown)
    alone      only the rounds, for a place that says of what they are
    onchange   something was asked for: look again
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { checks, alone = false, onchange = () => {} } = $props();
  const t = w.checks;

  const rows = $derived.by(() => {
    const seen = new Set(), all = (checks?.rounds || []).filter((r) => r.state !== 'ended');
    return all.filter((r) => ['waits', 'runs'].includes(r.state) || (!seen.has(r.branch) && seen.add(r.branch))).slice(0, 8);
  });
  const mute = $derived(Object.values(checks?.mute || {})[0] || '');
  const box = $derived(checks?.where?.place === 'box');

  let logs = $state({});
  async function log(id) {
    try { logs[id] = (await ask(`/rounds/${id}/log`)).log; } catch (e) { logs[id] = e.message; }
  }
  /** It had its turn and still waits: a cluster has no computer for its box. */
  const held = (r) => r.state === 'runs' && r.waiting?.why;
  /** All that is red about it is what it changes about the checks (docs/adr/0049). */
  const weaker = (r) => r.step === 'tests' && !!r.changes?.length;
  const waited = (r) => (Date.now() - new Date(r.asked).getTime()) / 1000;

  let at = $state(''); // the round that is asked for again now
  let trouble = $state({});
  /** Checks the same commit again, and lets the boxes of its project reach some hosts before that. */
  async function again(r, hosts = []) {
    at = r.id; trouble = {};
    try {
      if (hosts.length) {
        const settings = checks.settings ?? (await ask('/rounds')).settings, of = settings.hosts_of || {};
        await ask('/rounds/settings', 'PUT', { ...settings, hosts_of: { ...of, [r.repo]: [...(of[r.repo] || []), ...hosts] } });
      }
      await ask(`/rounds/${r.id}/again`, 'POST');
      await onchange();
    } catch (e) { trouble = { [r.id]: e?.message || String(e) }; }
    at = '';
  }
  async function stay(r) {
    at = r.id; trouble = {};
    try { await ask(`/rounds/${r.id}/allow`, 'POST'); await onchange(); } catch (e) { trouble = { [r.id]: e?.message || String(e) }; }
    at = '';
  }
</script>

{#if rows.length || checks?.off}
  {#if !alone}<h3>{t.title}</h3>{/if}
  {#if checks.off}<p class="hint">{checks.off}</p>{:else if checks.where?.words}<p class="hint">{checks.where.words}</p>{/if}
  {#if mute}<p class="hint">{t.mute(mute)}</p>{/if}
  {#if rows.length && checks.open?.length}<p class="hint">{box ? t.notLimited(checks.open, t.clusters.includes(checks.where.kind)) : t.open(checks.open)}</p>{/if}
  <ul data-testid={alone ? 'round' : 'checks'}>
    {#each rows as r (r.id)}
      <li>
        <b class={held(r) ? 'waits' : r.state}>{t.state[held(r) ? 'waits' : r.state]}</b> {r.branch} <span class="hint">{r.commit.slice(0, 8)}, {r.agent}{#each r.tickets || [] as n (n)}, #{n}{/each}</span>
        {#if r.state === 'waits' || held(r)}
          <div class="hint">{[r.waiting?.why, r.waiting?.help, r.waiting && !held(r) && t.before(r.waiting.before), r.waiting?.soon ? t.soon(r.waiting.soon) : waited(r) > 60 ? t.waited(waited(r)) : ''].filter(Boolean).join(' ')}</div>
        {:else if r.state === 'runs'}
          <div class="hint">{r.step}</div>
        {:else if r.state === 'green'}
          <div class="hint">{r.words || t.passed(r.no_walk)}</div>
        {:else}
          {#if weaker(r)}<div>{t.changes}</div>{:else if r.state === 'red' && !(r.limit || r.refused?.length)}<div>{r.step}: <code>{r.first_error || r.words}</code></div>{:else}<div>{r.words}</div>{/if}
          {#if r.help || r.next}<div class="hint">{[r.help, r.next && t.next((new Date(r.next).getTime() - Date.now()) / 1000)].filter(Boolean).join(' ')}</div>{/if}
          {#if r.changes?.length}
            {#if !weaker(r)}<div>{t.changesToo}</div>{/if}
            <ul class="changes">{#each r.changes as c (c.print)}<li>{c.says}</li>{/each}</ul>
            {#if r.ask?.why}<div class="hint">{t.why(r.ask.by, r.ask.why)}</div>{/if}
          {/if}
          <div class="acts">
            {#if weaker(r)}<Button busy={at === r.id} onclick={() => stay(r)}>{t.stay}</Button>
            {:else if r.refused?.length}<Button busy={at === r.id} onclick={() => again(r, r.refused)}>{t.allow(r.refused)}</Button>
            {:else if r.state === 'broke'}<Button busy={at === r.id} onclick={() => again(r)}>{t.again}</Button>{/if}
          </div>
          {#if trouble[r.id]}<p role="alert">{trouble[r.id]}</p>{/if}
        {/if}
        {#if !['waits', 'runs'].includes(r.state)}
          {#if r.where && r.where !== checks.where?.ran}<div class="hint">{r.where}</div>{/if}
          {#if r.onto}<div class="hint">{t.onto(r.onto.slice(0, 8))}</div>{/if}
          <details ontoggle={(e) => e.currentTarget.open && !logs[r.id] && log(r.id)}><summary>{t.log}</summary><pre>{logs[r.id] ?? t.loading}</pre></details>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  h3 { margin: 1.4rem 0 0.4rem; font-size: 1rem; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { padding: var(--s2) 0; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
  li:first-child { border-top: 0; }
  .changes { margin: var(--s1) 0; padding-left: var(--s4); list-style: disc; }
  .changes li { padding: 0; border: 0; }
  b { display: inline-block; min-width: 3.2rem; }
  .red { color: var(--red); }
  .hint { margin: 0; color: var(--soft); font-size: var(--small); }
  .acts:not(:empty) { margin: var(--s2) 0; }
  p[role='alert'] { color: var(--red); }
  summary { display: flex; align-items: center; width: fit-content; min-height: var(--size-tap); cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
  pre { max-height: 24rem; overflow: auto; margin: 0 0 var(--s2); padding: var(--s3); background: var(--tint); font-size: 0.8rem; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
