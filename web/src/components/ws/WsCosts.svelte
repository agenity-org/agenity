<!--
  WsCosts: what the work costs and what is left for it, the same that the agent sees that
  carries the role of the Finance Manager (GET /api/v1/economy).
-->
<script>
  import AsOf from '../../parts/AsOf.svelte';
  import Bar from '../../parts/Bar.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { onMount } from 'svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { cameAt, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { roleName } from '../../lib/register.js';
  import { w } from '../../words/index.js';

  // `only` are the names of the agents that are shown; without it all of them.
  let { only = null } = $props();

  let e = $state(known('/economy')?.value ?? null);
  let error = $state('');
  async function read() {
    try { e = await ask('/economy'); error = ''; } catch (why) { error = why?.message || String(why); }
  }
  onMount(() => {
    read();
    const again = setInterval(read, 30_000), quiet = onBack(read);
    return () => { clearInterval(again); quiet(); };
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
{#if error}<Trouble title={w.state.costsFailed} why={error} onagain={read} />{/if}
{#if e}
  <AsOf of="/economy" at={cameAt('/economy')} />
  <h3>Your subscriptions</h3>
  {#each e.subscriptions as s (s.id)}
    <section class="sub" aria-label={s.name}>
      <p class="name"><b>{s.name}</b> <span>{s.signed_out ? 'signed out' : [s.agents?.length ? s.agents.map((name) => calledOf(name, true)).join(', ') : 'nobody works on it', s.takes_over_next ? 'takes over next' : ''].filter(Boolean).join(' · ')}</span></p>
      {#each LIMITS as [id, name] (id)}
        {#if s[id]}
          <Bar label={name} part={s[id].used_per_cent / 100} says={`${Math.round(s[id].used_per_cent)} % used`} more={[s[id].fresh_again && `Fresh ${day.format(new Date(s[id].fresh_again))}`, s[id].lasts_minutes && `lasts about ${lasts(s[id].lasts_minutes)} at this speed`].filter(Boolean).join(', ').replace(/^l/, 'L')} />
        {/if}
      {/each}
      {#if !s.five_hours && !s.week}<p class="hint">You see how full it is once an agent works on it.</p>{/if}
    </section>
  {:else}
    <p class="hint">There is no subscription here.</p>
  {/each}
  {#if e.subscriptions.length > 1}<p class="hint">{e.hands_over_by_itself ? 'Agents on one that is nearly full hand over to the next one by themselves.' : 'Agents stay on their subscription. You can change that under “Accounts”.'}</p>{/if}

  <h3>{only ? 'The agents of this project' : 'Your agents'}</h3>
  {#if agents.length}
    <div class="wide">
      <table>
        <thead><tr><th>Agent</th><th>Answers for</th><th>Runs on</th>{#if paid}<th class="n">Paid</th>{/if}{#if worth}<th class="n">Worth</th>{/if}</tr></thead>
        <tbody>
          {#each agents as a (a.name)}
            <tr>
              <td><b>{calledOf(a.name, !only)}</b></td>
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
  <Waiting what="the costs" rows={4} />
{/if}

<style>
  h3 { margin: var(--s5) 0 var(--s2); font-size: 1.0625rem; }
  h3:first-of-type { margin-top: var(--s4); }
  .hint { margin: var(--s2) 0; color: var(--soft); font-size: var(--small); }
  .sub { max-width: 40rem; padding: var(--s3) 0; border-top: 1px solid var(--line); }
  .name { overflow-wrap: anywhere; }
  .name span { color: var(--soft); font-size: var(--small); }
  .wide { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; }
  th, td { padding: var(--s2) var(--s4) var(--s2) 0; text-align: start; vertical-align: top; border-bottom: 1px solid var(--line); }
  th { color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .n { text-align: end; white-space: nowrap; font-variant-numeric: tabular-nums; }
</style>
