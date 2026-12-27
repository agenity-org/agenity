<!--
  WsPlan — what only the person can say yes to. An agent that has used its money stops, and a
  line lets the person give it more. A lead has proposed a plan and waits: one line under the top bar, and the whole
  plan in a dialog. The person sets how many agents and how much money, and says yes, or
  what should be different. The lead hears the answer as a message.

  Props:
    sessions    as the workspace told them last
    onchanged() the lead has its answer
-->
<script>
  let { sessions = [], onchanged } = $props();

  let waiting = $derived(sessions.filter((s) => s.plan?.state === 'waits'));
  let lead = $state('');   // whose plan is open
  let shown = $state(null); // the plan as it was opened; the list is read again every few seconds
  let together = $state(0);
  let usd = $state(0);
  let says = $state('');
  let error = $state('');
  let sending = $state(false);
  let dialog = $state(null);
  let changed = $state(''); // whose plan was replaced by another one while it was read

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

  function open(s) {
    lead = s.name;
    changed = '';
    shown = $state.snapshot(s.plan);
    together = shown.together ?? 0;
    usd = shown.usd ?? 0;
    says = error = '';
  }
  function close() { lead = ''; shown = null; }
  $effect(() => { if (dialog && !dialog.open) dialog.showModal(); });
  // Somebody else answered, or the lead proposed another one meanwhile.
  $effect(() => {
    if (lead && !sending && !waiting.some((s) => s.name === lead && s.plan.at === shown.at)) {
      if (waiting.some((s) => s.name === lead)) changed = lead;
      close();
    }
  });

  async function answer(yes) {
    sending = true;
    error = '';
    try {
      await post(lead, 'plan', { at: shown.at, yes, together: Number(together) || 0, usd: Number(usd) || 0, says });
      close();
      await onchanged?.();
    } catch (e) {
      error = e.message || String(e);
    } finally {
      sending = false;
    }
  }
</script>

{#each waiting as s (s.name)}
  <div class="plan-line" role="status" data-testid="plan-line">
    <span><strong>{s.name}</strong> {changed === s.name ? 'has changed its plan and waits for you.' : 'has a plan and waits for you.'}</span>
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
      <div class="limits">
        {#if shown.agents?.length}
          <label>Helpers at the same time <input type="number" min="1" max="50" step="1" bind:value={together} /></label>
        {/if}
        {#if shown.usd}
          <label>At most, in US dollars <input type="number" min="0" step="0.5" bind:value={usd} /></label>
        {/if}
      </div>
      {#if shown.usd}<p class="note">{money(used(sessions.find((s) => s.name === lead)))} are used so far. When the money is used up, all of them stop asking their models.</p>{/if}
      {#if shown.uncounted?.length}<p class="note" data-testid="uncounted">{shown.uncounted.join(' and ')} works on your own account there. Agenity cannot count or limit what that costs.</p>{/if}
      <label class="says">What should be different, or a word to go with your yes
        <textarea rows="2" bind:value={says}></textarea>
      </label>
      {#if error}<p class="err" role="alert">{error}</p>{/if}
      <div class="row">
        <button type="button" onclick={close}>Later</button>
        <button type="button" disabled={sending || !says.trim()} onclick={() => answer(false)}>Ask for a change</button>
        <button type="button" class="yes" disabled={sending} onclick={() => answer(true)}>Approve</button>
      </div>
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
  button:disabled { color: var(--calm-fg-muted); cursor: not-allowed; }
  .yes { border-color: var(--calm-accent); font-weight: 600; }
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
  .limits { display: flex; flex-wrap: wrap; gap: 0.5rem 1.4rem; margin: 0.8rem 0 0.4rem; }
  .limits input, .plan-line input { width: 5rem; margin-left: 0.4rem; }
  input, textarea { font: inherit; padding: 0.3rem 0.45rem; border-radius: 6px; color: var(--calm-fg); background: var(--calm-bg); border: 1px solid var(--calm-border-strong); }
  .says { display: block; }
  textarea { display: block; box-sizing: border-box; width: 100%; margin-top: 0.3rem; resize: vertical; }
  .err { color: var(--calm-danger-text); }
  p.err { margin-top: 0.5rem; }
  .row { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 0.5rem; margin-top: 0.9rem; }
  @media (max-width: 719px) { input, textarea { font-size: 16px; } button { min-height: 40px; } }
</style>
