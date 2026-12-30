<!--
  WsPlan: what waits for the person. An agent that has used its money stops, and a line lets the
  person give it more. A lead has told them its plan in the conversation and waits for their
  word there: one line under the top bar says so and shows the whole plan. Nothing is approved here.

  Props:
    sessions    as the workspace told them last
    onchanged() an agent has more money
-->
<script>
  import { ask } from '../../lib/setup.js';
  import { loadPeople, people } from '../../lib/people.svelte.js';

  let { sessions = [], onchanged } = $props();

  let waiting = $derived(sessions.filter((s) => s.plan?.state === 'waits'));
  let lead = $state('');   // whose plan is open
  let shown = $state(null); // the plan as it was opened; the list is read again every few seconds
  let dialog = $state(null);

  const money = (n) => '$' + (n || 0).toFixed(2);
  const used = (s) => (s?.spent?.usd ?? 0) + (s?.spent_below?.usd ?? 0);
  const most = (s) => s.stat_sheet?.token_budget_usd ?? 0;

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

  function open(s) {
    lead = s.name;
    shown = $state.snapshot(s.plan);
  }
  function close() { lead = ''; shown = null; }
  $effect(() => { if (dialog && !dialog.open) dialog.showModal(); });
  // It is answered, or the lead proposed another one meanwhile: that one is shown.
  $effect(() => {
    if (!lead) return;
    const now = waiting.find((s) => s.name === lead);
    if (!now) close();
    else if (now.plan.at !== shown.at) shown = $state.snapshot(now.plan);
  });
</script>

{#if people().found}
  <div class="plan-line" role="status" data-testid="found-line">
    <span>You are the first who signed in here, so all from before is yours: the conversation with Agenity, the phones and the subscriptions. If that is wrong, tell whoever runs this Agenity before you go on.</span>
    <button type="button" onclick={hasReadIt}>I have read it</button>
  </div>
{/if}

{#each waiting as s (s.name)}
  <div class="plan-line" role="status" data-testid="plan-line">
    <span><strong>{s.name}</strong> has a plan. Say yes in the conversation, or what should be different.</span>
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

{#if shown}
  <dialog bind:this={dialog} aria-labelledby="plan-title" oncancel={(e) => { e.preventDefault(); close(); }} onkeydown={(e) => e.stopPropagation()}>
    <div class="plan">
      <h2 id="plan-title">The plan of {lead}</h2>
      <p class="goal">{shown.goal}</p>
      <p class="how">{shown.how}</p>
      {#if shown.agents?.length}
        <h3>Who helps</h3>
        <ul>
          {#each shown.agents as a}
            <li><strong>{a.does}</strong><span>{a.program}{a.model ? `, ${a.model}` : ''}{a.skills?.length ? `, with the skills ${a.skills.join(', ')}` : ''}</span></li>
          {/each}
        </ul>
      {:else}
        <p class="how">{lead} does it alone.</p>
      {/if}
      {#if shown.agents?.length}<p class="how">At most {shown.together} {shown.together === 1 ? 'helper' : 'helpers'} at the same time{shown.usd ? `, and ${money(shown.usd)} in all` : ''}.</p>
      {:else if shown.usd}<p class="how">At most {money(shown.usd)}.</p>{/if}
      {#if shown.usd}<p class="note">{money(used(sessions.find((s) => s.name === lead)))} are used so far. When the money is used up, all of them stop asking their models.</p>{/if}
      {#if shown.uncounted?.length}<p class="note" data-testid="uncounted">{shown.uncounted.join(' and ')} works on your own account there. Agenity cannot count or limit what that costs.</p>{/if}
      <div class="row"><button type="button" onclick={close}>Close</button></div>
    </div>
  </dialog>
{/if}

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
  dialog {
    margin: auto; padding: 0; width: min(36rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 2rem); overflow-y: auto;
    background: var(--calm-surface); color: var(--calm-fg); border: 1px solid var(--calm-border-strong); border-radius: 10px; box-shadow: var(--calm-shadow-lg);
  }
  dialog::backdrop { background: rgb(0 0 0 / 0.45); }
  .plan { padding: 1.1rem 1.2rem 1rem; font-size: 0.86rem; line-height: 1.5; }
  h2 { font-size: 1.02rem; margin: 0 0 0.6rem; overflow-wrap: anywhere; }
  h3 { font-size: 0.86rem; margin: 0.8rem 0 0.3rem; }
  p { margin: 0 0 0.6rem; white-space: pre-wrap; overflow-wrap: anywhere; }
  .goal { padding-left: 0.7rem; border-left: 3px solid var(--calm-border-strong); color: var(--calm-fg-muted); max-height: 8rem; overflow-y: auto; }
  ul { list-style: none; margin: 0 0 0.6rem; padding: 0; }
  li { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 0 1rem; padding: 0.3rem 0; border-top: 1px solid var(--calm-border); overflow-wrap: anywhere; }
  li strong { font-weight: 600; }
  li span, .note { color: var(--calm-fg-muted); }
  .plan-line input { width: 5rem; margin-left: 0.4rem; }
  input { font: inherit; padding: 0.3rem 0.45rem; border-radius: 6px; color: var(--calm-fg); background: var(--calm-bg); border: 1px solid var(--calm-border-strong); }
  .err { color: var(--calm-danger-text); }
  .row { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 0.5rem; margin-top: 0.9rem; }
  @media (max-width: 719px) { input { font-size: 16px; } button { min-height: 40px; } }
</style>
