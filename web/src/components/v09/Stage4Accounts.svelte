<!--
  Stage 4 — Accounts.

  One account for each agent, in rows by agent type. The window of a sign-in to a
  subscription opens here too.

  UX (operator-locked 2026-05-29):
    Row 1: claude-code  → [▼ pick account]  [+ Connect Claude account]
    Row 2: codex        → [▼ pick account]  [+ Connect ChatGPT account]
    ...
    a type with several agents   → one picker for each of them, below the row

  Props:
    agents    — read-only roster
    accounts  — $bindable map (agent label → id of an account). What a picker
                shows is what the launch uses; there is no other source.
    loading   — $bindable, true until the choices of an earlier visit were
                checked against the vault. The wizard's "Next" waits for it.
-->
<script>
  import ClaudeAccountConnect from './ClaudeAccountConnect.svelte';
  import { accountKinds, keySource, loginOf, ofInstallation } from '../../lib/register.js';
  import { SIGN_INS, signInOf } from '../../lib/signIn.js';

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
    register,
    changed = async () => {}, // a key was added, so the register has one more account
    bare = false, // only what has to be chosen, where another part says the rest
    chooses = false, // of several subscriptions it takes the roomiest one, and does not ask first
    accounts = $bindable({}),
    loading = $bindable(false),
    ended = $bindable(false), // an account that is chosen needs a new sign-in
  } = $props();

  // Resolves the effective agent type for the per-agent row, honoring
  // Stage 4 overrides first (#237) then falling back to the template
  // default.
  function effectiveTypeFor(a) {
    return agentTypeOverrides[a.label] || a.agent_type || 'claude-code';
  }

  const API = '/api/v1';

  let vaultEntries = $state([]);    // [{ id, label, provider, account_class, ... }]
  let connecting = $state(null);    // the account that is signed in to: '' a new one, null none
  let kind = $state('');            // and whose subscription that is, a key of SIGN_INS
  let endedOnes = $state([]);       // accounts whose sign-in has ended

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

  // The source of models that a new key of a type is for: that of the first agent's model.
  const keyFor = (t) => keySource(register, t, agentModelOverrides[agentsOfType(t)[0]?.label]);

  async function saveKey(t) {
    const source = keyFor(t);
    if (!source) return;
    const val = (keyValue[t] || '').trim();
    if (!val) { keyError = { ...keyError, [t]: 'Paste your key first.' }; return; }
    keySaving = { ...keySaving, [t]: true };
    keyError = { ...keyError, [t]: '' };
    try {
      const r = await fetch(`${API}/vault`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          provider: source.account,
          label: source.name,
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
      await Promise.all([changed(), loadVault()]);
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
        // Those that a person signs in to are not in the vault: only their own programs keep them.
        try {
          const c = await fetch(`${API}/claude-accounts`);
          const said = c.ok ? await c.json() : {};
          const signed = (said.accounts || []).filter((x) => !x.maker || x.sign_in); // the others are in the vault
          entries.push(...signed.map((x) => (x.sign_in
            ? { id: x.id, owner: said.owners?.[x.id], label: x.label, provider: register.providers.find((p) => p.id === x.maker)?.account, provider_label: x.plan }
            : { id: x.id, owner: said.owners?.[x.id], label: x.label, provider: 'claude-oauth', provider_label: x.plan ? `${x.plan} plan` : 'Claude', used: Math.max(x.five_hours?.used ?? 0, x.week?.used ?? 0) + (x.use === 'itself' ? 1000 : 0) })));
          endedOnes = signed.filter((x) => x.ended).map((x) => x.id);
        } catch {}
      }
    } catch {}
    // What somebody else has connected is there only when they have lent it to this project.
    const lent = new Set(register.providers.flatMap((p) => p.accounts.map((a) => a.id)));
    vaultEntries = [...entries.filter((v) => !v.owner || lent.has(v.id)), ...ofInstallation(register)]; // one that a person added goes before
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

  // The accounts for one agent: those of the source that its model names, else all that work
  // for its program.
  function entriesForAgent(a) {
    const kinds = accountKinds(register, effectiveTypeFor(a), agentModelOverrides[a.label]);
    return vaultEntries.filter((v) => kinds.includes(v.provider));
  }
  const signsInto = (t) => accountKinds(register, t).find((kind) => SIGN_INS[kind]); // what its agents need a sign-in for

  // After every load: a choice that no longer fits its agent goes (another type,
  // another model, an account that was removed). An agent without one gets the only
  // account there is for it, or the first one of the provider that its model names.
  // "" is a choice too: the person left the account out for a type that has the
  // sign-in of the machine.
  // Of several subscriptions the one with the most room, as the daemon chooses for the others.
  const roomiest = (some) => some.reduce((a, b) => ((b.used ?? 0) < (a.used ?? 0) ? b : a));
  function settle() {
    const next = {};
    for (const a of agents) {
      if (accounts[a.label] === '' && loginOf(register, effectiveTypeFor(a))) { next[a.label] = ''; continue; }
      const fit = entriesForAgent(a);
      const works = fit.filter((v) => !endedOnes.includes(v.id));
      const added = works.filter((v) => v.id !== 'host'); // goes before the sign-in found on the machine
      const best = [added, works, fit].find((some) => some.length) ?? [];
      const entry = fit.find((v) => v.id === accounts[a.label])
        || (best.length && (best.length === 1 || chooses || agentModelOverrides[a.label]?.includes('/')) && roomiest(best));
      if (entry) next[a.label] = entry.id;
    }
    accounts = next;
  }

  function pick(label, id) { accounts = { ...accounts, [label]: id }; }

  // An agent is ready with an account, and a program that can use the sign-in of the machine
  // without one. The wizard looks at the same.
  function isResolved(a) {
    return !!accounts[a.label] || loginOf(register, effectiveTypeFor(a));
  }
  const allResolved = $derived.by(() =>
    agents.length > 0 && agents.every(a => isResolved(a))
  );
  // The account of a type that needs a new sign-in.
  const endedOf = (t) => agentsOfType(t).map((a) => accounts[a.label]).find((id) => endedOnes.includes(id));
  const endedType = $derived(teamTypes.find((t) => endedOf(t)));
  const needsConnect = $derived(!!endedType);
  $effect(() => { ended = needsConnect; });
  const missingCount = $derived.by(() =>
    agents.filter(a => !isResolved(a)).length
  );

  function connect(t, id) { kind = signsInto(t); connecting = id; }

  // A new account is for every agent of its program that has none that was connected
  // here yet, and for the only one in any case. With one account there was nothing to
  // choose from: settle() had set it, and the new one takes its place too. Whoever signs
  // in to an earlier one again changes no choice.
  async function onConnected(newID) {
    const again = !!connecting;
    connecting = null;
    const chose = vaultEntries.filter((v) => v.provider === kind && v.id !== 'host').length > 1;
    await loadVault();
    await changed();
    if (again) return;
    const all = agents.filter((a) => signsInto(effectiveTypeFor(a)) === kind);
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
      {loginOf(register, effectiveTypeFor(a)) ? '— optional (host login) —' : '— pick an account —'}
    </option>
    {#each entriesForAgent(a) as v}
      <option value={v.id}>{v.label || v.id} {endedOnes.includes(v.id) ? '(sign-in ended)' : v.provider ? `(${v.provider_label || v.provider})` : ''}</option>
    {/each}
  </select>
{/snippet}

<div class="stage4">
  <h2>Which accounts do they use?</h2>
  <p class="lead">
    Your agents work with your account. Connect it once, then it is there for all of them.
    <strong>You can launch when every agent has one.</strong> A program that is signed in on this machine can do without.
  </p>

  {#if loading}
    <p class="hint">Loading vault…</p>
  {:else}
    <div class="rows">
      {#each teamTypes as t}
        {@const source = keyFor(t)}
        {@const login = loginOf(register, t)}
        <div class="row">
          <div class="type">
            <span class="type-name">{t}</span>
            <span class="type-count">×{agentsOfType(t).length}</span>
          </div>
          {#if agentsOfType(t).length === 1}
            {#if !bare || entriesForAgent(agentsOfType(t)[0]).length}{@render picker(agentsOfType(t)[0])}{/if}
          {:else}
            <span class="multi-hint">↓ pick an account per agent</span>
          {/if}
          {#if signsInto(t)}
            {@const maker = signInOf(signsInto(t)).maker}
            {#if endedOf(t)}
              <button type="button" class="link" onclick={() => connect(t, endedOf(t))}>The {maker} sign-in has ended. Sign in again</button>
            {/if}
            <button type="button" class="link" onclick={() => connect(t, '')}>+ Connect {maker} account</button>
          {:else if source}
            <button type="button" class="link" onclick={() => toggleKeyAdd(t)}>{keyAddOpen[t] ? '× Cancel' : '+ Add key'}</button>
          {/if}
        </div>

        {#if agentsOfType(t).length > 1}
          <!-- duplicated type → one independent account picker PER agent
               instance (operator-reported 2026-06-19: 2× opencode must be
               able to use e.g. one Cerebras + one Groq). Labels are unique. -->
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

        {#if login || keyAddOpen[t]}
          <div class="guide-detail">
            {#if login}
              <p class="ghint">
                It can also use the sign-in of this machine: run <code>{login}</code> there once. Then no account is needed here.
              </p>
            {/if}
            {#if keyAddOpen[t] && source}
              <div class="keyadd">
                <input
                  type="password"
                  class="keyfield"
                  placeholder={`paste the key: ${source.name}…`}
                  autocomplete="off"
                  value={keyValue[t] || ''}
                  oninput={(e) => keyValue = { ...keyValue, [t]: e.currentTarget.value }}
                />
                {#if source.get_key}<a class="link" href={source.get_key} target="_blank" rel="noreferrer">Get a key →</a>{/if}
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
          </div>
        {/if}
      {/each}
    </div>

    {#if connecting !== null}
      <ClaudeAccountConnect {kind} account={connecting} oncomplete={onConnected} oncancel={() => connecting = null} />
    {/if}

    <!-- Per-agent account selection is now INLINE above (one picker per agent
         for any duplicated type). The old collapsed "Advanced — per-agent
         override" panel was removed 2026-06-19 — it was the reason duplicates
         appeared to share one selector. -->

    {#if !bare || needsConnect}
    <div class="state" class:ok={allResolved && !needsConnect} class:miss={!allResolved || needsConnect}>
      {#if allResolved && needsConnect}
        ⚠ The {signInOf(signsInto(endedType)).maker} sign-in has ended. Sign in again, then it can start.
      {:else if allResolved}
        ✓ All {agents.length} agents have an account selected. Next →
      {:else}
        ⚠ {missingCount} of {agents.length} agents still need an account before Launch unlocks.
      {/if}
    </div>
    {/if}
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
