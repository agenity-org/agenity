<!--
  WsCosts: what the work costs and what is left for it, the same that the agent sees that
  carries the role of the Finance Manager (GET /api/v1/economy).
-->
<script>
  import { onMount } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import { roleName } from '../../lib/register.js';

  // `only` are the names of the agents that are shown; without it all of them.
  let { only = null } = $props();

  let e = $state(null);
  let error = $state('');
  async function read() {
    try { e = await ask('/economy'); error = ''; } catch (why) { error = why?.message || String(why); }
  }
  onMount(() => {
    read();
    const again = setInterval(read, 30_000);
    return () => clearInterval(again);
  });

  const day = new Intl.DateTimeFormat('en', { weekday: 'short', hour: '2-digit', minute: '2-digit', hour12: false });
  const usd = (n) => `$${(n ?? 0).toFixed(2)}`;
  const lasts = (m) => (m >= 90 ? `${Math.round(m / 60)} hours` : `${m} minutes`);
  const agents = $derived(e ? e.agents.filter((a) => !only || only.includes(a.name)) : []);
  const LIMITS = [['five_hours', '5 hours'], ['week', 'Week']];
  const paid = $derived(agents.some((a) => a.usd_used || a.usd_most));
  const worth = $derived(agents.some((a) => a.worth_usd));
</script>

<h2>Costs and limits</h2>
{#if error}<p class="bad" role="alert">{error}</p>{/if}
{#if e}
  <h3>Your subscriptions</h3>
  {#each e.subscriptions as s (s.id)}
    <section class="sub" aria-label={s.name}>
      <p class="name"><b>{s.name}</b> <span>{s.signed_out ? 'signed out' : [s.agents?.length ? s.agents.join(', ') : 'nobody works on it', s.takes_over_next ? 'takes over next' : ''].filter(Boolean).join(' · ')}</span></p>
      {#each LIMITS as [id, name] (id)}
        {#if s[id]}
          <div class="limit">
            <span class="which">{name}</span>
            <meter min="0" max="100" high="75" value={s[id].used_per_cent} aria-label={`${name}: ${s[id].used_per_cent} per cent used`}></meter>
            <span class="says">{Math.round(s[id].used_per_cent)} % used{s[id].fresh_again ? `, fresh ${day.format(new Date(s[id].fresh_again))}` : ''}{s[id].lasts_minutes ? `, lasts about ${lasts(s[id].lasts_minutes)} at this speed` : ''}</span>
          </div>
        {/if}
      {/each}
      {#if !s.five_hours && !s.week}<p class="hint">Claude Code says how full it is once an agent works on it.</p>{/if}
    </section>
  {:else}
    <p class="hint">There is no Claude subscription here.</p>
  {/each}
  {#if e.subscriptions.length > 1}<p class="hint">{e.hands_over_by_itself ? 'Agents on one that is nearly full hand over to the next one by themselves.' : 'Agents stay on their subscription. You can change that under “Accounts & Providers”.'}</p>{/if}

  <h3>{only ? 'The agents of this project' : 'Your agents'}</h3>
  {#if agents.length}
    <div class="wide">
      <table>
        <thead><tr><th>Agent</th><th>Answers for</th><th>Runs on</th>{#if paid}<th class="n">Paid</th>{/if}{#if worth}<th class="n">Worth</th>{/if}</tr></thead>
        <tbody>
          {#each agents as a (a.name)}
            <tr>
              <td><b>{a.name}</b></td>
              <td>{a.roles?.map(roleName).join(', ') || '–'}</td>
              <td>{a.program}{a.model ? `, ${a.model}` : ''}</td>
              {#if paid}<td class="n">{a.usd_used || a.usd_most ? usd(a.usd_used) : '–'}{a.usd_most ? ` of ${usd(a.usd_most)}` : ''}</td>{/if}
              {#if worth}<td class="n">{a.worth_usd ? usd(a.worth_usd) : '–'}</td>{/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if worth}<p class="hint">“Worth” is the price of the same work where each word is paid. On a subscription you do not pay it: it shows who uses how much.</p>{/if}
  {:else}
    <p class="hint">Nobody works yet.</p>
  {/if}
{:else if !error}
  <p role="status">Loading…</p>
{/if}

<style>
  h3 { margin: 1.2rem 0 0.5rem; font-size: 0.95rem; color: var(--calm-fg); }
  .bad { color: var(--calm-danger-text); }
  .hint { margin: 0.3rem 0; color: var(--calm-fg-muted); font-size: 0.85rem; }
  .sub { margin: 0 0 0.6rem; padding: 0.7rem 0.9rem; background: var(--calm-bg); border: 1px solid var(--calm-border); border-radius: 10px; }
  .name { margin: 0 0 0.3rem; color: var(--calm-fg); overflow-wrap: anywhere; }
  .name span { color: var(--calm-fg-muted); font-size: 0.85rem; }
  .limit { display: flex; flex-wrap: wrap; align-items: center; gap: 0 0.8rem; font-size: 0.85rem; color: var(--calm-fg-muted); }
  .which { width: 3.6rem; }
  meter { flex: 0 1 9rem; height: 0.8rem; }
  .says { flex: 1 1 14rem; }
  .wide { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; font-size: 0.87rem; }
  th, td { padding: 0.45rem 0.6rem 0.45rem 0; text-align: left; vertical-align: top; border-bottom: 1px solid var(--calm-border); color: var(--calm-fg); }
  th { font-weight: 600; color: var(--calm-fg-muted); }
  .n { text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
</style>
