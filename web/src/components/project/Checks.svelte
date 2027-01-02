<!--
  Checks: the checks after each push of one project (docs/adr/0030 and 0039). What waits and runs, then the newest of each
  branch. Each is one row: the branch, how it ended and why. It opens all that is known of it, with its log.

    checks     what the daemon says of them (delivery.Shown)
    alone      only the rounds, for a place that says of what they are: there each is open
    onchange   something was asked for: look again
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { held, muteOf, roundsOf, waited, weaker } from '../../lib/checks.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { checks, alone = false, onchange = () => {} } = $props();
  const t = w.checks;

  const rows = $derived(roundsOf(checks)), mute = $derived(muteOf(checks));
  const box = $derived(checks?.where?.place === 'box');
  const waits = (r) => r.state === 'waits' || held(r), over = (r) => !['waits', 'runs'].includes(r.state), fails = (r) => over(r) && r.state !== 'green';
  const named = (r) => r.state === 'red' && !weaker(r) && !(r.limit || r.refused?.length); // the step and its first error say what is wrong
  const whose = (r) => `${r.commit.slice(0, 8)}, ${r.agent}${(r.tickets || []).map((n) => `, #${n}`).join('')}`;
  const why = (r) => {
    if (waits(r)) return [r.waiting?.why, r.waiting?.help, r.waiting && !held(r) && t.before(r.waiting.before), r.waiting?.soon ? t.soon(r.waiting.soon) : waited(r) > 60 ? t.waited(waited(r)) : ''].filter(Boolean).join(' ');
    if (r.state === 'runs') return r.step;
    if (r.state === 'green') return r.words || t.passed(r.no_walk);
    if (weaker(r)) return t.changes;
    return named(r) ? `${r.step}: ${r.first_error || r.words}` : r.words;
  };

  let logs = $state({}), opened = $state('');
  async function log(id) {
    try { logs[id] = (await ask(`/rounds/${id}/log`)).log; } catch (e) { logs[id] = e.message; }
  }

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
  <Rows data-testid={alone ? 'round' : 'checks'}>
    {#each rows as r (r.id)}
      {@const shows = alone || opened === r.id}{@const again_ = fails(r) && !weaker(r) && !r.refused?.length && r.state === 'broke'}
      {#snippet act()}<Button busy={at === r.id} onclick={() => again(r)}>{t.again}</Button>{/snippet}
      <Row title={r.branch} more={[t.state[waits(r) ? 'waits' : r.state], !shows && why(r), whose(r)].filter(Boolean).join(' · ')} wrong={r.state === 'red'} clip={!shows} onclick={alone ? undefined : () => (opened = shows ? '' : r.id)} aria-expanded={alone ? undefined : shows} tail={again_ ? act : undefined}>
        {#if trouble[r.id]}<p role="alert">{trouble[r.id]}</p>{/if}
        {#if shows}
          {#if named(r)}<p>{r.step}: <code>{r.first_error || r.words}</code></p>{:else if why(r)}<p>{why(r)}</p>{/if}
          {#if fails(r)}
            {#if r.help || r.next}<p class="hint">{[r.help, r.next && t.next((new Date(r.next).getTime() - Date.now()) / 1000)].filter(Boolean).join(' ')}</p>{/if}
            {#if r.changes?.length}
              {#if !weaker(r)}<p>{t.changesToo}</p>{/if}
              <ul>{#each r.changes as c (c.print)}<li>{c.says}</li>{/each}</ul>
              {#if r.ask?.why}<p class="hint">{t.why(r.ask.by, r.ask.why)}</p>{/if}
            {/if}
            {#if weaker(r)}<Button busy={at === r.id} onclick={() => stay(r)}>{t.stay}</Button>
            {:else if r.refused?.length}<Button busy={at === r.id} onclick={() => again(r, r.refused)}>{t.allow(r.refused)}</Button>{/if}
          {/if}
          {#if over(r)}
            {#if r.where && r.where !== checks.where?.ran}<p class="hint">{r.where}</p>{/if}
            {#if r.onto}<p class="hint">{t.onto(r.onto.slice(0, 8))}</p>{/if}
            <details open={!alone} ontoggle={(e) => e.currentTarget.open && !logs[r.id] && log(r.id)}><summary>{t.log}</summary><pre>{logs[r.id] ?? t.loading}</pre></details>
          {/if}
        {/if}
      </Row>
    {/each}
  </Rows>
{/if}

<style>
  h3 { margin: var(--s5) 0 var(--s1); font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  p { margin: 0 0 var(--s1); overflow-wrap: anywhere; }
  ul { margin: var(--s1) 0; padding-left: var(--s4); overflow-wrap: anywhere; }
  .hint { color: var(--soft); font-size: var(--small); }
  p[role='alert'] { color: var(--red); }
  summary { display: flex; align-items: center; width: fit-content; min-height: var(--size-tap); cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
  pre { max-height: 24rem; overflow: auto; margin: 0; padding: var(--s3); background: var(--tint); font-size: 0.8rem; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
