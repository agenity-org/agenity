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
  import more from '../../words/more.js';

  const w = more.costs;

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

  const usd = (n) => `$${(n ?? 0).toFixed(2)}`;
  const agents = $derived(e ? e.agents.filter((a) => !only || only.includes(a.name)) : []);
  const LIMITS = [['five_hours', w.fiveHours], ['week', w.week]];
  const paid = $derived(agents.some((a) => a.usd_used || a.usd_most));
  const worth = $derived(agents.some((a) => a.worth_usd));
</script>

<h2>{more.places.costs}</h2>
{#if error}<Trouble title={w.failed} why={error} onagain={read} />{/if}
{#if e}
  <AsOf of="/economy" at={cameAt('/economy')} />
  <h3>{w.subscriptions}</h3>
  {#each e.subscriptions as s (s.id)}
    <section class="sub" aria-label={s.name}>
      <p class="name"><b>{s.name}</b> <span>{s.signed_out ? w.signedOut : [s.agents?.length ? s.agents.map((name) => calledOf(name, true)).join(', ') : w.nobody, s.takes_over_next ? w.next : ''].filter(Boolean).join(' · ')}</span></p>
      {#each LIMITS as [id, name] (id)}
        {#if s[id]}
          <Bar label={name} part={s[id].used_per_cent / 100} says={w.used(Math.round(s[id].used_per_cent))} more={w.when(s[id].fresh_again, s[id].lasts_minutes)} />
        {/if}
      {/each}
      {#if !s.five_hours && !s.week}<p class="hint">{w.unknown}</p>{/if}
    </section>
  {:else}
    <p class="hint">{w.none}</p>
  {/each}
  {#if e.subscriptions.length > 1}<p class="hint">{e.hands_over_by_itself ? w.handsOver : w.stays}</p>{/if}

  <h3>{only ? w.agentsHere : w.agents}</h3>
  {#if agents.length}
    <div class="wide">
      <table>
        <thead><tr><th>{w.agent}</th><th>{w.answers}</th><th>{w.runs}</th>{#if paid}<th class="n">{w.paid}</th>{/if}{#if worth}<th class="n">{w.worth}</th>{/if}</tr></thead>
        <tbody>
          {#each agents as a (a.name)}
            <tr>
              <td><b>{calledOf(a.name, !only)}</b></td>
              <td>{a.roles?.map(roleName).join(', ') || '–'}</td>
              <td>{[a.program_name, a.model_name].filter(Boolean).join(', ')}</td>
              {#if paid}<td class="n">{a.usd_most ? w.of(usd(a.usd_used), usd(a.usd_most)) : a.usd_used ? usd(a.usd_used) : '–'}</td>{/if}
              {#if worth}<td class="n">{a.worth_usd ? usd(a.worth_usd) : '–'}</td>{/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if worth}<p class="hint">{w.worthWhy}</p>{/if}
  {:else}
    <p class="hint">{w.nobodyWorks}</p>
  {/if}
{:else if !error}
  <Waiting what={w.waits} rows={4} />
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
