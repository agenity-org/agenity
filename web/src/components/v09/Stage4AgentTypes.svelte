<!--
  Step 4: which program each agent is, and with which model it works. Both come from the
  register (lib/register.js). The template says the program to begin with; the first model
  of a source with an account is chosen at the start.

  agentTypeOverrides[agentLabel]  → program
  agentModelOverrides[agentLabel] → model, "source/model" unless the program has its own
-->
<script>
  import { models, offered } from '../../lib/register.js';

  let {
    agents = [],
    register,
    error = '',
    again = () => {},
    agentTypeOverrides = $bindable({}),
    agentModelOverrides = $bindable({}),
  } = $props();

  const programs = $derived(offered(register));

  function typeOf(a) {
    return agentTypeOverrides[a.label] || a.agent_type || 'claude-code';
  }
  function modelsFor(a) {
    return models(register, typeOf(a));
  }
  function modelOf(a) {
    return agentModelOverrides[a.label] || modelsFor(a)[0]?.value || '';
  }

  function pickType(a, slug) {
    agentTypeOverrides = { ...agentTypeOverrides, [a.label]: slug };
    // Clear the model override when type changes so the next render
    // picks the new type's first model as the default. Operator can
    // re-select if they want a non-default.
    const { [a.label]: _, ...rest } = agentModelOverrides;
    agentModelOverrides = rest;
  }
  function pickModel(a, model) {
    agentModelOverrides = { ...agentModelOverrides, [a.label]: model };
  }

  // Every agent begins with the first model for it, so that the last step always says one.
  $effect(() => {
    const first = {};
    for (const a of agents) {
      const m = !agentModelOverrides[a.label] && modelsFor(a)[0];
      if (m) first[a.label] = m.value;
    }
    if (Object.keys(first).length) agentModelOverrides = { ...agentModelOverrides, ...first };
  });
</script>

<div class="stage4at">
  <header class="head">
    <div class="title">
      <h2>Which agents + which models?</h2>
      <p class="lead">Choose the program for each agent and the model it works with. The ones that you have an account for come first.</p>
    </div>
  </header>

  {#if agents.length === 0}
    <p class="hint">No agents in this team — add some on Stage 3.</p>
  {:else if error}
    <p class="hint" role="alert">⚠ Agenity did not say which programs there are: {error} <button type="button" onclick={again}>Try again</button></p>
  {:else}
    <div class="rows" role="list">
      {#each agents as a (a.label)}
        <div class="row" role="listitem">
          <div class="agent-label">{a.label}</div>
          <label class="picker">
            <span class="picker-label">Type</span>
            <select
              value={typeOf(a)}
              onchange={(e) => pickType(a, e.currentTarget.value)}
              aria-label={`Agent type for ${a.label}`}
            >
              {#each programs as p (p.id)}
                <option value={p.id} title={p.about}>{p.name}</option>
              {/each}
            </select>
          </label>
          <label class="picker">
            <span class="picker-label">
              Model
            </span>
            <select
              value={modelOf(a)}
              onchange={(e) => pickModel(a, e.currentTarget.value)}
              aria-label={`Model for ${a.label}`}
              disabled={modelsFor(a).length <= 1}
            >
              {#each modelsFor(a) as m (m.value)}
                <option value={m.value}>{m.label}</option>
              {:else}
                <option value="">its own choice</option>
              {/each}
            </select>
          </label>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .stage4at { padding: 1.1rem 1.25rem; }
  .head { margin-bottom: 0.85rem; }
  h2 { font-size: 1.15rem; margin: 0 0 0.35rem 0; }
  .lead { color: var(--fg-muted, #888); margin: 0; font-size: 0.84rem; line-height: 1.5; }

  .rows { display: flex; flex-direction: column; gap: 0.55rem; }
  .row {
    display: grid;
    grid-template-columns: minmax(8rem, 1fr) minmax(9rem, 1fr) minmax(11rem, 1.5fr);
    gap: 0.7rem;
    align-items: end;
    padding: 0.45rem 0.55rem;
    background: var(--bg-elevated, #1a1a1a);
    border: 1px solid var(--border, #2a2a2a);
    border-radius: 6px;
  }
  .agent-label {
    font-size: 0.9rem; color: var(--fg, #f5f5f5); font-weight: 500;
    align-self: center;
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .picker {
    display: flex; flex-direction: column; gap: 0.18rem;
    font-size: 0.74rem; color: var(--fg-muted, #888);
    min-width: 0;
  }
  .picker-label { letter-spacing: 0.02em; display: flex; gap: 0.4rem; align-items: baseline; }
  .picker-note {
    color: var(--warn, #ffa500);
    font-size: 0.66rem;
    font-style: italic;
    text-transform: none;
    letter-spacing: 0;
  }
  .picker select {
    padding: 0.4rem 0.55rem;
    border: 1px solid var(--border, #2a2a2a);
    background: var(--bg, #0a0a0a);
    color: var(--fg, #f5f5f5);
    font: inherit;
    border-radius: 4px;
    cursor: pointer;
    appearance: none;
    -webkit-appearance: none;
    background-image:
      linear-gradient(45deg, transparent 50%, var(--fg-muted, #888) 50%),
      linear-gradient(135deg, var(--fg-muted, #888) 50%, transparent 50%);
    background-position: calc(100% - 14px) 50%, calc(100% - 9px) 50%;
    background-size: 5px 5px;
    background-repeat: no-repeat;
    padding-right: 1.6rem;
  }
  .picker select:disabled {
    color: var(--fg-muted, #888);
    cursor: not-allowed;
  }
  .picker select:hover:not(:disabled) { border-color: var(--accent-2, #87ceeb); }
  .picker select:focus { outline: 2px solid var(--accent-2, #87ceeb); outline-offset: 1px; }

  .hint { color: var(--fg-muted, #888); font-size: 0.9rem; }

  @media (max-width: 640px) {
    .row {
      grid-template-columns: 1fr;
      gap: 0.35rem;
    }
    .agent-label {
      font-size: 0.95rem; padding-bottom: 0.15rem;
      border-bottom: 1px solid var(--border, #2a2a2a);
    }
  }
</style>
