<!--
  Stage 4 — Accounts.

  One account for each agent, in rows by agent type. Inline Connect-Claude
  flow lives here (was Stage 3 banner).

  UX (operator-locked 2026-05-29):
    Row 1: claude-code  → [▼ pick account]  [+ Connect Claude account]
    Row 2: codex-cli    → [▼ pick account]
    ...
    a type with several agents   → one picker for each of them, below the row

  Props:
    agents    — read-only roster
    accounts  — $bindable map (agent label → vault entry id). What a picker
                shows is what the launch uses; there is no other source.
    loading   — $bindable, true until the choices of an earlier visit were
                checked against the vault. The wizard's "Next" waits for it.
-->
<script>
  import ClaudeAccountConnect from './ClaudeAccountConnect.svelte';

  let {
    agents = [],
    // #237 — per-agent agent_type override coming from Stage 4
    // Agent Types & Models. When an agent's type changes in Stage 4,
    // the per-agent dropdown here filters against the NEW type's
    // compatibility, not the template default. Optional; defaults to
    // empty so callers that haven't been wired don't break.
    agentTypeOverrides = {},
    // #237 — per-agent MODEL from the Agents step. For opencode/lean-coder the
    // model carries a provider prefix (cerebras/…, groq/…, gemini/…). The
    // account picker filters to THAT provider so the credential matches the
    // already-chosen model instead of offering an unrelated free choice
    // (operator-reported 2026-06-19).
    agentModelOverrides = {},
    accounts = $bindable({}),
    loading = $bindable(false),
  } = $props();

  // Resolves the effective agent type for the per-agent row, honoring
  // Stage 4 overrides first (#237) then falling back to the template
  // default. Used by `entriesForType` lookups in the per-agent UI.
  function effectiveTypeFor(a) {
    return agentTypeOverrides[a.label] || a.agent_type || 'claude-code';
  }

  const API = '/api/v1';

  // agentType → human-readable class label for the dropdown placeholder
  // ("— pick anthropic account —"). The actual eligibility filter uses
  // PROVIDER_COMPATIBILITY below, NOT this map. Centralised here so
  // adding a new agent type only needs one touch site.
  const TYPE_TO_CLASS = {
    'claude-code': 'anthropic',
    'codex-cli':   'openai',
    'gemini-cli':  'google',
    'qwen-code':   'qwen',
    'copilot':     'github',
  };

  // Source of truth for which vault providers can drive which agent
  // types (#232). Replaces the prior brittle exact-match filter
  // (`v.account_class === cls || v.provider === cls`) that excluded
  // `claude-oauth` vault entries from `claude-code` dropdowns because
  // their provider string isn't `anthropic`. Locks the compatibility
  // map at the source so the v0.9.3 Accounts-redesign (#225 section E)
  // inherits a single canonical table rather than re-inventing one.
  //
  // Reading direction: keys = vault provider IDs; values = the agent
  // types compatible with that provider. To add a new provider, add a
  // row here; to add a new agent type, add it to every compatible
  // provider's list. Providers absent from this map are treated as
  // compatible with NOTHING (safer default than the prior unknown-
  // type wildcard).
  const PROVIDER_COMPATIBILITY = {
    'claude-oauth':   ['claude-code', 'aider'],
    'anthropic-api':  ['claude-code', 'aider', 'opencode'],
    'openai-api':     ['codex-cli', 'aider', 'opencode'],
    'openrouter':     ['claude-code', 'codex-cli', 'aider', 'opencode'],
    'newapi':         ['claude-code', 'codex-cli', 'aider', 'opencode'],
    'dashscope-api':  ['qwen-code', 'aider'],
    'qwen-oauth':     ['qwen-code'],
    'google-api':     ['gemini-cli', 'aider'],
    'gemini-oauth':   ['gemini-cli'],
    'groq-api':       ['opencode'],
    'cerebras-api':   ['opencode'],
    'copilot-oauth':  ['copilot'],
    // copilot authenticates with a fine-grained GitHub PAT that has the
    // 'Copilot Requests' Account permission (env GITHUB_TOKEN) — live-verified
    // 2026-06-19. Without this row the working github-pat vault entry was
    // "compatible with nothing" and never showed in copilot's dropdown.
    'github-pat':     ['copilot'],
    'ollama':         ['aider', 'opencode'],
  };

  // #741 — guided no-credit-card signup. Per agent-type guidance shown
  // alongside the account dropdown so a brand-new user with an empty
  // vault is steered to a free credential instead of hitting a dead end.
  //
  //   getFree[]  — one-or-more "Get it free →" links (free, no card)
  //   oauth      — host-mount OAuth flavor: backend auto-mounts the host
  //                login dir; show the sign-in-once instruction + cmd, and
  //                make the dropdown OPTIONAL (Launch isn't blocked when
  //                host creds exist). { cmd } is the host command to run.
  //   keyAdd     — inline "+ Add key" path: provider+env_var POSTed to the
  //                vault VERBATIM (must match the Go's canonical ids), plus
  //                the free-key link. Lets a fresh user add a key right here.
  //                (Reused from the now-deleted v06 FlavorSetup link map.)
  const TYPE_GUIDANCE = {
    'gemini-cli': {
      getFree: [{ label: 'Get it free →', url: 'https://aistudio.google.com/app/apikey' }],
      oauth: { cmd: 'gemini' },
      keyAdd: { provider: 'google-api', env_var: 'GEMINI_API_KEY', keyLabel: 'AI Studio API key', getKeyUrl: 'https://aistudio.google.com/app/apikey' },
    },
    'qwen-code': {
      getFree: [
        { label: 'Free OAuth (qwen.ai account) →', url: 'https://chat.qwen.ai' },
        { label: 'API key (DashScope) →', url: 'https://dashscope.console.aliyun.com' },
      ],
      oauth: { cmd: 'qwen' },
      keyAdd: { provider: 'dashscope-api', env_var: 'DASHSCOPE_API_KEY', keyLabel: 'DashScope API key', getKeyUrl: 'https://dashscope.console.aliyun.com' },
    },
    'copilot': {
      getFree: [{ label: 'Get it free →', url: 'https://github.com/settings/copilot' }],
      oauth: { cmd: 'gh auth login' },
      // Primary path (live-verified 2026-06-19): a fine-grained GitHub PAT with
      // the 'Copilot Requests' Account permission, injected as GITHUB_TOKEN.
      keyAdd: { provider: 'github-pat', env_var: 'GITHUB_TOKEN', keyLabel: 'GitHub fine-grained PAT — needs the "Copilot Requests" Account permission', getKeyUrl: 'https://github.com/settings/personal-access-tokens' },
    },
    'opencode': {
      getFree: [
        { label: 'Groq (free) →', url: 'https://console.groq.com/keys' },
        { label: 'Cerebras (free) →', url: 'https://cloud.cerebras.ai' },
      ],
      keyAdd: { provider: 'groq-api', env_var: 'GROQ_API_KEY', keyLabel: 'Groq API key', getKeyUrl: 'https://console.groq.com/keys' },
    },
  };

  // Agent types whose credential the backend can satisfy via host-mount
  // (~/.gemini / ~/.qwen / ~/.config/gh). For these the per-type account
  // dropdown is OPTIONAL — Launch must not block when host creds exist.
  function isOauthHostMount(t) { return !!TYPE_GUIDANCE[t]?.oauth; }

  let vaultEntries = $state([]);    // [{ id, label, provider, account_class, ... }]
  let showConnect = $state(false);  // inline Connect Claude flow
  let ended = $state([]);           // Claude accounts whose sign-in has ended

  // #741 — inline "+ Add key" state, keyed by agent type. Mirrors the
  // Connect-Claude affordance for key providers so an empty-vault user
  // can add a key without leaving the wizard.
  let keyAddOpen = $state({});      // type → bool (toggle visible)
  let keyValue = $state({});        // type → password string
  let keySaving = $state({});       // type → bool
  let keyError = $state({});        // type → error string (flashes inline)

  function toggleKeyAdd(t) {
    keyAddOpen = { ...keyAddOpen, [t]: !keyAddOpen[t] };
    keyError = { ...keyError, [t]: '' };
  }

  async function saveKey(t) {
    const cfg = TYPE_GUIDANCE[t]?.keyAdd;
    if (!cfg) return;
    const val = (keyValue[t] || '').trim();
    if (!val) { keyError = { ...keyError, [t]: 'Paste your key first.' }; return; }
    keySaving = { ...keySaving, [t]: true };
    keyError = { ...keyError, [t]: '' };
    try {
      const r = await fetch(`${API}/vault`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          provider: cfg.provider,        // VERBATIM — must match backend canonical id
          env_var: cfg.env_var,          // explicit so injection works pre-registration
          label: cfg.keyLabel,
          value: val,
        }),
      });
      if (!r.ok) {
        const txt = (await r.text()).trim();
        throw new Error(txt || `HTTP ${r.status}`);
      }
      // Success: clear the field, collapse the toggle, reload the vault so
      // the new entry shows in the dropdown and can auto-select.
      keyValue = { ...keyValue, [t]: '' };
      keyAddOpen = { ...keyAddOpen, [t]: false };
      await loadVault();
    } catch (e) {
      keyError = { ...keyError, [t]: e?.message || String(e) };
    } finally {
      keySaving = { ...keySaving, [t]: false };
    }
  }

  async function loadVault() {
    let entries = [];
    try {
      const r = await fetch(`${API}/vault`);
      if (r.ok) {
        const j = await r.json();
        entries = Array.isArray(j) ? j : (j.entries || []);
        // A sign-in to Claude in the daemon's own home is not in the vault.
        try {
          const t = await fetch(`${API}/claude-tokens`);
          const tokens = (t.ok && (await t.json()).tokens) || [];
          const host = tokens.find((x) => x.id === 'host');
          if (host) entries.push({ id: 'host', label: host.address || host.label, provider: 'claude-oauth' });
          ended = tokens.filter((x) => x.ended).map((x) => x.id);
        } catch {}
      }
    } catch {}
    vaultEntries = entries;
    settle();
  }

  // Only the first load hides the rows: a later one, after a key was saved, must
  // not take a sign-in away that is under way.
  $effect(() => { loading = true; loadVault().finally(() => { loading = false; }); });

  // Distinct agent types in this team (preserve first-seen order).
  const teamTypes = $derived.by(() => {
    const seen = new Set();
    const out = [];
    for (const a of agents) {
      const t = effectiveTypeFor(a);
      if (!seen.has(t)) { seen.add(t); out.push(t); }
    }
    return out;
  });

  // Whether any agents of a given type exist (for the "advanced"
  // multi-row UI).
  function agentsOfType(t) {
    return agents.filter(a => effectiveTypeFor(a) === t);
  }

  function classOf(t) { return TYPE_TO_CLASS[t] || ''; }

  // entriesForType returns vault entries whose provider is declared
  // compatible with agent type `t` per PROVIDER_COMPATIBILITY (#232).
  // Backward-compatible: if a vault entry carries an `account_class`
  // field that matches the type's class string, it's also included —
  // covers older vault entries from the v0.8/v0.9.0 schema before
  // provider was the canonical key.
  function entriesForType(t) {
    const legacyCls = classOf(t);
    return vaultEntries.filter(v => {
      if (v.id === 'host') return t === 'claude-code'; // a file only claude-code reads
      const compat = PROVIDER_COMPATIBILITY[v.provider] || [];
      if (compat.includes(t)) return true;
      // Legacy fallback for pre-v0.9.2 entries that may set account_class
      // explicitly (e.g. 'anthropic', 'openai', 'google').
      if (legacyCls && v.account_class === legacyCls) return true;
      return false;
    });
  }

  // Map a "provider/model" prefix (opencode/lean-coder models) to the vault
  // provider id, so each agent's account picker can be narrowed to the model
  // it was already assigned in the Agents step.
  const MODEL_PREFIX_TO_PROVIDER = {
    cerebras:  'cerebras-api',
    groq:      'groq-api',
    gemini:    'google-api',
    google:    'google-api',
    openai:    'openai-api',
    anthropic: 'anthropic-api',
  };
  function providerForModel(model) {
    if (!model || model.indexOf('/') < 0) return null;
    return MODEL_PREFIX_TO_PROVIDER[model.slice(0, model.indexOf('/')).toLowerCase()] || null;
  }

  // entriesForAgent — account options for ONE agent. If its chosen model
  // dictates a provider (e.g. opencode "cerebras/…"), show ONLY that provider's
  // vault entries so the credential matches the model (operator-reported
  // 2026-06-19). Otherwise fall back to the agent-type compatibility list.
  function entriesForAgent(a) {
    const prov = providerForModel(agentModelOverrides[a.label]);
    if (prov) return vaultEntries.filter(v => v.provider === prov);
    return entriesForType(effectiveTypeFor(a));
  }

  // After every load: a choice that no longer fits its agent goes (another type,
  // another model, an account that was removed). An agent without one gets the only
  // account there is for it, or the first one of the provider that its model names.
  // "" is a choice too: the person left the account out for a type that has the
  // sign-in of the machine.
  function settle() {
    const next = {};
    for (const a of agents) {
      if (accounts[a.label] === '' && isOauthHostMount(effectiveTypeFor(a))) { next[a.label] = ''; continue; }
      const fit = entriesForAgent(a);
      const added = fit.filter((v) => v.id !== 'host'); // goes before the sign-in found on the machine
      const best = added.length ? added : fit;
      const entry = fit.find((v) => v.id === accounts[a.label])
        || ((best.length === 1 || providerForModel(agentModelOverrides[a.label])) && best[0]);
      if (entry) next[a.label] = entry.id;
    }
    accounts = next;
  }

  function pick(label, id) { accounts = { ...accounts, [label]: id }; }

  // #741 — an agent is "resolved" if it has a picked account OR its type is
  // an OAuth host-mount flavor (gemini-cli / qwen-code / copilot), whose
  // credential the backend supplies from the host login dir. Those don't
  // need a vault entry, so they must NOT block Launch. claude-code et al.
  // keep requiring a concrete account. Mirrors SpawnWizardV9.
  function isResolved(a) {
    return !!accounts[a.label] || isOauthHostMount(effectiveTypeFor(a));
  }
  const allResolved = $derived.by(() =>
    agents.length > 0 && agents.every(a => isResolved(a))
  );
  const needsConnect = $derived(agents.some((a) => ended.includes(accounts[a.label])));
  const missingCount = $derived.by(() =>
    agents.filter(a => !isResolved(a)).length
  );

  // The new account is for every agent of claude-code that has none in the vault
  // yet, and for the only one in any case. With one account there was nothing to
  // choose from: settle() had set it, and the new one takes its place too.
  async function onClaudeConnected(newID) {
    showConnect = false;
    const chose = entriesForType('claude-code').filter((v) => v.id !== 'host').length > 1;
    await loadVault();
    const all = agentsOfType('claude-code');
    const next = { ...accounts };
    for (const { label } of all) {
      if (!chose || all.length === 1 || !next[label] || next[label] === 'host') next[label] = newID;
    }
    accounts = next;
  }
</script>

{#snippet picker(a)}
  <select
    class="picker"
    aria-label={`Account for ${a.label}`}
    value={accounts[a.label] || ''}
    onchange={(e) => pick(a.label, e.currentTarget.value)}
  >
    <option value="">
      {isOauthHostMount(effectiveTypeFor(a)) ? '— optional (host login) —' : `— pick ${classOf(effectiveTypeFor(a)) || 'account'} —`}
    </option>
    {#each entriesForAgent(a) as v}
      <option value={v.id}>{v.label || v.id} {ended.includes(v.id) ? '(sign-in ended)' : v.provider ? `(${v.provider})` : ''}</option>
    {/each}
  </select>
{/snippet}

<div class="stage4">
  <h2>Which accounts do they use?</h2>
  <p class="lead">
    Agenity injects credentials per agent. Pick an account for each one.
    No account yet? Use a <strong>Get it free →</strong> link (no credit card).
    <strong>Launch unlocks once every agent has an account</strong> — except
    host-login flavors (gemini-cli / qwen-code / copilot), which are optional.
  </p>

  {#if loading}
    <p class="hint">Loading vault…</p>
  {:else}
    <div class="rows">
      {#each teamTypes as t}
        {@const g = TYPE_GUIDANCE[t]}
        <div class="row">
          <div class="type">
            <span class="type-name">{t}</span>
            <span class="type-count">×{agentsOfType(t).length}</span>
          </div>
          {#if agentsOfType(t).length === 1}
            {@render picker(agentsOfType(t)[0])}
          {:else}
            <span class="multi-hint">↓ pick an account per agent</span>
          {/if}
          {#if t === 'claude-code'}
            {#if !showConnect}
              <button type="button" class="link" onclick={() => showConnect = true}>{ended.length ? 'The Claude sign-in has ended. Connect again' : '+ Connect Claude account'}</button>
            {/if}
          {:else if g}
            <!-- #741 — guided free-signup affordances per agent type -->
            <div class="guide">
              {#each g.getFree as gl}
                <a class="getfree" href={gl.url} target="_blank" rel="noreferrer">{gl.label}</a>
              {/each}
              {#if g.keyAdd}
                <button type="button" class="link" onclick={() => toggleKeyAdd(t)}>
                  {keyAddOpen[t] ? '× Cancel' : '+ Add key'}
                </button>
              {/if}
            </div>
          {/if}
        </div>

        {#if agentsOfType(t).length > 1}
          <!-- duplicated type → one independent account picker PER agent
               instance (operator-reported 2026-06-19: 2× opencode must be
               able to use e.g. one Cerebras + one Groq). Labels are unique
               (Stage3Skills). -->
          <div class="per-agent">
            {#each agentsOfType(t) as a}
              <div class="pa-row">
                <span class="pa-label">{a.label}</span>
                {@render picker(a)}
                {#if agentModelOverrides[a.label]}
                  <span class="pa-model" title="model chosen in the Agents step">{agentModelOverrides[a.label]}</span>
                {/if}
              </div>
            {/each}
          </div>
        {/if}

        {#if g}
          <div class="guide-detail">
            {#if g.oauth}
              <p class="ghint">
                <strong>Free:</strong> sign in once on the host
                (run <code>{g.oauth.cmd}</code>) — Agenity captures your login.
                No account pick needed; this credential is optional.
              </p>
            {/if}
            {#if g.keyAdd}
              {#if !g.oauth}
                <p class="ghint">Free key — <strong>no credit card</strong>.</p>
              {/if}
              {#if keyAddOpen[t]}
                <div class="keyadd">
                  <input
                    type="password"
                    class="keyfield"
                    placeholder={`paste ${g.keyAdd.keyLabel}…`}
                    autocomplete="off"
                    value={keyValue[t] || ''}
                    oninput={(e) => keyValue = { ...keyValue, [t]: e.currentTarget.value }}
                  />
                  <a class="link" href={g.keyAdd.getKeyUrl} target="_blank" rel="noreferrer">Get a free key →</a>
                  <button
                    type="button"
                    class="save"
                    onclick={() => saveKey(t)}
                    disabled={keySaving[t] || !(keyValue[t] || '').trim()}
                  >
                    {keySaving[t] ? 'Saving…' : 'Save key'}
                  </button>
                </div>
                {#if keyError[t]}<div class="err" role="alert">⚠ {keyError[t]}</div>{/if}
              {/if}
            {/if}
          </div>
        {/if}
      {/each}
    </div>

    {#if showConnect}
      <ClaudeAccountConnect
        autostart={true}
        replaces={ended[0]}
        oncomplete={onClaudeConnected}
        oncancel={() => showConnect = false}
      />
    {/if}

    <!-- Per-agent account selection is now INLINE above (one picker per agent
         for any duplicated type). The old collapsed "Advanced — per-agent
         override" panel was removed 2026-06-19 — it was the reason duplicates
         appeared to share one selector. -->

    <div class="state" class:ok={allResolved && !needsConnect} class:miss={!allResolved || needsConnect}>
      {#if allResolved && needsConnect}
        ⚠ The Claude sign-in has ended. Connect again before you start the team.
      {:else if allResolved}
        ✓ All {agents.length} agents have an account selected. Next →
      {:else}
        ⚠ {missingCount} of {agents.length} agents still need an account before Launch unlocks.
      {/if}
    </div>
  {/if}
</div>

<style>
  .stage4 { padding: 1.1rem 1.25rem; }
  h2 { font-size: 1.15rem; margin: 0 0 0.35rem 0; }
  .lead { color: var(--fg-muted, #888); margin: 0 0 1rem 0; font-size: 0.85rem; line-height: 1.5; }
  .lead strong { color: var(--accent-2, #87ceeb); }
  .hint { color: var(--fg-muted, #888); font-size: 0.85rem; }

  .rows { display: flex; flex-direction: column; gap: 0.5rem; margin-bottom: 0.75rem; }
  .row { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  .type { display: flex; align-items: baseline; gap: 0.3rem; min-width: 7.5rem; }
  .type-name { color: var(--fg, #f5f5f5); font-weight: 600; font-size: 0.9rem; }
  .type-count { color: var(--fg-muted, #888); font-size: 0.78rem; }
  .picker {
    flex: 1; min-width: 14rem;
    padding: 0.4rem 0.55rem; border-radius: 4px;
    border: 1px solid var(--border, #2a2a2a);
    background: var(--bg, #0a0a0a); color: var(--fg, #f5f5f5);
    font: inherit; font-size: 0.86rem;
  }
  .link {
    background: transparent; border: 0; color: var(--accent-2, #87ceeb);
    cursor: pointer; font: inherit; font-size: 0.82rem; padding: 0.2rem 0.3rem;
    text-decoration: underline;
  }
  .link:hover { color: var(--fg, #fff); }

  /* inline per-agent account pickers for duplicated types */
  .multi-hint { color: var(--fg-muted, #888); font-size: 0.8rem; font-style: italic; }
  .per-agent {
    display: flex; flex-direction: column; gap: 0.35rem;
    margin: 0.15rem 0 0.5rem 8.1rem;
    border-left: 2px solid color-mix(in srgb, var(--accent-2, #87ceeb) 25%, transparent); padding-left: 0.7rem;
  }
  .pa-row { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  .pa-label {
    min-width: 7rem; font-weight: 600; font-size: 0.84rem; color: var(--fg, #f5f5f5);
  }
  .pa-model {
    font-size: 0.7rem; color: var(--fg-muted, #888); font-family: ui-monospace, monospace;
    background: color-mix(in srgb, var(--accent-2, #87ceeb) 10%, transparent); padding: 0.05rem 0.4rem; border-radius: 4px;
  }

  .state {
    margin-top: 0.65rem; padding: 0.5rem 0.75rem;
    border-radius: 5px; font-size: 0.85rem; line-height: 1.4;
  }
  .state.ok { background: color-mix(in srgb, var(--success, #5fd75f) 8%, transparent); border: 1px solid color-mix(in srgb, var(--success, #5fd75f) 30%, transparent); color: var(--success, #5fd75f); }
  .state.miss { background: color-mix(in srgb, var(--warn, #ffa500) 8%, transparent); border: 1px solid color-mix(in srgb, var(--warn, #ffa500) 30%, transparent); color: var(--warn, #ffa500); }

  /* #741 — guided free-signup affordances */
  .guide { display: flex; align-items: center; gap: 0.55rem; flex-wrap: wrap; }
  .getfree {
    color: var(--accent-2, #87ceeb); font-size: 0.8rem; text-decoration: none;
    border: 1px solid color-mix(in srgb, var(--accent-2, #87ceeb) 40%, transparent); border-radius: 999px;
    padding: 0.18rem 0.6rem; white-space: nowrap;
  }
  .getfree:hover { background: color-mix(in srgb, var(--accent-2, #87ceeb) 12%, transparent); color: var(--fg, #fff); }
  .guide-detail { margin: -0.15rem 0 0.25rem 8.1rem; }
  .ghint {
    color: var(--fg-muted, #888); font-size: 0.76rem; line-height: 1.5; margin: 0.1rem 0;
  }
  .ghint strong { color: var(--fg, #f5f5f5); }
  .ghint code {
    color: var(--accent-2, #87ceeb); background: color-mix(in srgb, var(--accent-2, #87ceeb) 10%, transparent);
    padding: 0.03rem 0.3rem; border-radius: 3px; font-size: 0.74rem;
  }
  .keyadd {
    display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap;
    margin-top: 0.3rem;
  }
  .keyfield {
    flex: 1; min-width: 12rem;
    padding: 0.35rem 0.5rem; border-radius: 4px;
    border: 1px solid var(--border, #2a2a2a);
    background: var(--bg, #0a0a0a); color: var(--fg, #f5f5f5);
    font: inherit; font-size: 0.82rem;
  }
  .keyfield:focus { outline: 2px solid var(--accent-2, #87ceeb); outline-offset: 1px; }
  .save {
    background: var(--accent-2, #87ceeb); color: var(--bg-elevated, #0a0a0a); border: 0;
    border-radius: 4px; padding: 0.35rem 0.8rem; font-weight: 600;
    cursor: pointer; font: inherit; font-size: 0.82rem;
  }
  .save:disabled { background: var(--border, #2a2a2a); color: var(--fg-muted, #888); cursor: not-allowed; }
  .err {
    margin-top: 0.4rem; padding: 0.35rem 0.6rem;
    background: color-mix(in srgb, var(--danger, #e74c3c) 10%, transparent); border: 1px solid color-mix(in srgb, var(--danger, #e74c3c) 50%, transparent);
    color: var(--danger, #e74c3c); border-radius: 5px; font-size: 0.8rem;
  }
</style>
