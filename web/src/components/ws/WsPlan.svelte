<!--
  WsPlan: the plans of the leads, and what waits for the person. A lead works by its plan from the
  moment it has one: a line under the top bar says so and shows the whole plan, until the person has
  read it or written to the lead. Where a lead wants more than they have set, or they want to be asked
  first, a question to them waits, on Home and in the conversation (Question.svelte). Another line says it to
  whoever is not asked, until somebody has written to the lead. Nothing is approved here. An agent that has used its money stops, and a line lets the person give it more.

  Props:
    sessions    as the workspace told them last
    onchanged() an agent has more money
-->
<script>
  import { ask } from '../../lib/setup.js';
  import { to } from '../../lib/here.svelte.js';
  import { chatOf } from '../../lib/chats.svelte.js';
  import { loadPeople, people } from '../../lib/people.svelte.js';
  import { planOf, readPlan } from '../../lib/plan.svelte.js';
  import PlanSheet from '../home/PlanSheet.svelte';

  let { sessions = [], onchanged } = $props();

  const READ = 'ws-plans-read'; // lead → the time of its plan that was read here
  let read = $state((() => { try { return JSON.parse(localStorage.getItem(READ)) || {}; } catch { return {}; } })());
  const holds = (s) => s.plan?.state === 'approved' && !!s.plan.how;
  const partly = (p) => p.state === 'waits' && !!p.before && p.before.at === p.at; // see Plan in plan.go
  const asksMe = (s) => !!chatOf(s.name)?.open?.some((q) => q.plan);
  let waiting = $derived(sessions.filter((s) => s.plan?.state === 'waits' && !s.plan.heard && !asksMe(s)));
  let begun = $derived(sessions.filter((s) => holds(s) && !s.plan.heard && read[s.name] !== s.plan.at));
  const lead = $derived(planOf()); // whose plan is open
  let shown = $state(null); // the plan as it was opened; the list is read again every few seconds

  const money = (n) => '$' + (n || 0).toFixed(2);
  const used = (s) => (s?.spent?.usd ?? 0) + (s?.spent_below?.usd ?? 0);
  const most = (s) => s.stat_sheet?.token_budget_usd ?? 0;
  const limits = (p) => (p.agents?.length ? `at most ${p.together} ${p.together === 1 ? 'helper' : 'helpers'} at the same time` : 'alone') + (p.usd ? `, and at most ${money(p.usd)} in all` : '');

  let empty = $derived(sessions.filter((s) => most(s) > 0 && used(s) >= most(s)));
  let more = $state({});     // agent → the new sum that the person wrote
  let refused = $state({});  // agent → why not
  const sum = (s) => more[s.name] ?? Math.ceil(most(s) * 2);
  async function give(s) {
    refused = { ...refused, [s.name]: '' };
    try {
      await post(s.name, 'money', { usd: Number(sum(s)) || 0 });
      more = { ...more, [s.name]: undefined };
      await onchanged?.();
    } catch (e) {
      refused = { ...refused, [s.name]: e.message || String(e) };
    }
  }
  async function post(name, what, body) {
    const r = await fetch(`/api/v1/sessions/${encodeURIComponent(name)}/${what}`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
    if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
  }

  // The daemon says it until they have read it, on whatever device.
  async function hasReadIt() { try { await ask('/people/me', 'PATCH', { read: true }); } finally { await loadPeople().catch(() => {}); } }

  // Another browser has come in as them. Each of their own says so, until it is read there.
  const came = $derived((people().browsers ?? []).filter((b) => b.new));
  const cameIn = (b) => `${b.what || 'A browser'} on ${new Date(b.since).toLocaleString([], { weekday: 'long', hour: '2-digit', minute: '2-digit' })}${b.by ? `, with a link that ${b.by} has made` : ''}`;
  async function itWasMe() { try { await ask('/people/me', 'PATCH', { browsers: true }); } finally { await loadPeople().catch(() => {}); } }

  const open = (s) => readPlan(s.name);
  function close() {
    if (lead && shown?.state === 'approved') {
      read = { ...read, [lead]: shown.at };
      try { localStorage.setItem(READ, JSON.stringify(read)); } catch {}
    }
    readPlan(''); shown = null;
  }
  // It is answered, or the lead proposed another one meanwhile: that one is shown.
  $effect(() => {
    if (!lead) return;
    const now = sessions.find((s) => s.name === lead);
    if (!now?.plan || now.plan.state !== 'waits' && !holds(now) || shown?.state === 'waits' && holds(now)) close();
    else if (now.plan.at !== shown?.at) shown = $state.snapshot(now.plan);
  });
</script>

{#if people().found}
  <div class="plan-line" role="status" data-testid="found-line">
    <span>You are the first who signed in here, so all from before is yours: the conversation with Agenity, the phones and the subscriptions. If that is wrong, tell whoever runs this Agenity before you go on.</span>
    <button type="button" onclick={hasReadIt}>I have read it</button>
  </div>
{/if}

{#if came.length}
  <div class="plan-line" role="status" data-testid="browser-line">
    <span>Somebody has signed in here as you: {came.map(cameIn).join('; ')}. If that was not you, sign it out <a href={to('settings', 'people')}>under People</a>.</span>
    <button type="button" onclick={itWasMe}>It was me</button>
  </div>
{/if}

{#each waiting as s (s.name)}
  <div class="plan-line" role="status" data-testid="plan-line">
    {#if partly(s.plan)}
      <span><strong>{s.name}</strong> works, and wants more than you have set: {limits(s.plan)}. Say yes in the conversation, or what should be different.</span>
    {:else}
      <span><strong>{s.name}</strong> has a plan. Say yes in the conversation, or what should be different.</span>
    {/if}
    <button type="button" onclick={() => open(s)}>Read the plan</button>
  </div>
{/each}

{#each begun as s (s.name)}
  <div class="plan-line" role="status" data-testid="plan-begun">
    <span><strong>{s.name}</strong> works by a plan, {limits(s.plan)}. If something should be different, say so in the conversation.</span>
    <button type="button" onclick={() => open(s)}>Read the plan</button>
  </div>
{/each}

{#each empty as s (s.name)}
  <div class="plan-line" role="status" data-testid="money-line">
    <span><strong>{s.name}</strong> has used its {money(most(s))} and waits.</span>
    <label>Up to, in US dollars <input type="number" min="0" step="0.5" value={sum(s)} oninput={(e) => (more = { ...more, [s.name]: e.currentTarget.value })} /></label>
    <button type="button" onclick={() => give(s)}>Let it go on</button>
    {#if refused[s.name]}<span class="err" role="alert">{refused[s.name]}</span>{/if}
  </div>
{/each}

{#if shown}<PlanSheet {lead} plan={shown} used={used(sessions.find((s) => s.name === lead))} onclose={close} />{/if}

<style>
  .plan-line {
    flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 0.3rem 0.8rem;
    padding: 0.4rem 0.8rem; font-size: 0.84rem; color: var(--calm-fg);
    background: color-mix(in srgb, var(--calm-accent) 14%, var(--calm-surface)); border-bottom: 1px solid var(--calm-border);
  }
  button {
    font: inherit; font-size: 0.82rem; cursor: pointer; padding: 0.4rem 0.9rem; border-radius: 6px;
    color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong);
  }
  .plan-line a { color: inherit; }
  .plan-line input { width: 5rem; margin-left: 0.4rem; }
  input { font: inherit; padding: 0.3rem 0.45rem; border-radius: 6px; color: var(--calm-fg); background: var(--calm-bg); border: 1px solid var(--calm-border-strong); }
  .err { color: var(--calm-danger-text); }
  @media (max-width: 719px) { input { font-size: 16px; } button { min-height: 40px; } }
</style>
