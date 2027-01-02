<!--
  UseOf: how full a subscription is, what it is used for, and who works on it. The same for one of a person and for one that the installation brings.

    sub      the subscription, as the daemon says it
    name     what it is called
    many     the person has more than one: then it can be used for a part of the work, and its agents can go over to another one
    onset    (call) does it, reads how it is now, and throws what went wrong
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { SUBS } from '../../lib/accounts.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import Full from '../connectors/Full.svelte';
  let { sub, name, many = false, onset } = $props();
  const t = w.accounts, m = w.setup.models, id = $props.id(), at = $derived(`${SUBS}/${encodeURIComponent(sub.id)}`);
  const full = $derived([['week', sub.week], ['hours', sub.five_hours]].filter(([, is]) => is)), own = $derived(many && sub.use === 'itself');
  let busy = $state(''), wrong = $state(''), news = $state('');
  async function sets(what, call) {
    busy = what; wrong = news = '';
    try { await onset(call); if (what === 'hands') news = m.handsOver(name); } catch (why) { wrong = why.message; }
    busy = '';
  }
</script>

<div class="use">
  {#each full as [of, is] (of)}<p class="line"><span>{t.period[of]}</span><span class="end"><Full name={`${name}, ${t.period[of]}`} used={is.used} />{#if is.reset}<small>{t.fresh(t.when(is.reset))}</small>{/if}</span></p>{/each}
  {#if many}
    <p class="line"><label for="{id}-use">{t.usedFor}</label>
      <select id="{id}-use" aria-label={m.useOf(name)} value={sub.use || ''} disabled={busy === 'use'} onchange={(e) => { const use = e.currentTarget.value; sets('use', () => ask(at, 'PATCH', { use })); }}>{#each Object.entries(m.uses) as [value, says] (value)}<option {value}>{says}</option>{/each}</select></p>
  {/if}
  {#if own}<p class="soft">{m.itself}</p>{:else if sub.alone && many}<p class="soft">{m.alone}</p>{/if}
  {#if sub.next && many}<p class="soft">{m.next}</p>{/if}
  <div class="line"><h3 id="{id}-works">{t.works}</h3>{#if many && sub.agents?.length && !sub.moves && !own}<Button quiet busy={busy === 'hands'} aria-label={m.handOverOf(name)} onclick={() => sets('hands', () => ask(`${at}/hand-over`, 'POST', {}))}>{m.handOver}</Button>{/if}</div>
  {#if sub.agents?.length}
    {#if !full.length}<p class="soft">{m.unknown}</p>{/if}
    {#if sub.moves}<p class="soft">{m.handsOver(name)}</p>{/if}
    <ul role="list" aria-labelledby="{id}-works">{#each sub.agents as agent (agent)}<li><Button quiet href={to('agents', 'terminal', agent)}>{calledOf(agent, true)}</Button></li>{/each}</ul>
  {:else}<p class="soft">{t.nobody}</p>{/if}
  {#if wrong}<p class="bad" role="alert">{wrong}</p>{/if}
  <p class="heard" role="status">{news}</p>
</div>

<style>
  ul { display: flex; flex-wrap: wrap; gap: 0 var(--s4); margin: 0; padding: 0; list-style: none; }
  li > :global(.button) { justify-content: start; }
  .line { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); min-height: 38px; box-shadow: inset 0 -1px 0 var(--line); }
  div.line { margin-top: var(--s3); box-shadow: none; }
  .end { display: flex; align-items: center; gap: var(--s3); }
  small, .soft { color: var(--soft); font-size: var(--small); }
  .soft { margin-block: var(--s1); }
  h3 { margin: 0; font-size: 1rem; }
  label { flex: 0 0 auto; }
  select { min-width: 0; min-height: var(--size-hand); padding: 0 var(--s2); border: 1px solid var(--edge); border-radius: var(--round-s); background: var(--ground); color: var(--ink); font: inherit; }
  .bad { color: var(--red); font-weight: var(--w-strong); }
</style>
