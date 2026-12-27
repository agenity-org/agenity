<!--
  Stage5Launch — v0.9.2 final spawn step (REDESIGNED #252).

  Consumes the 5-stage selection shape from SpawnWizardV9 (unchanged):
    {
      template, repo, members[], teamName,
      skillOverrides:           { roleID → string[] },
      agentTypeOverrides:       { agentLabel → agent type slug },
      agentModelOverrides:      { agentLabel → model name },
      accounts:                 { agentLabel → vaultEntryID },
    }

  Per-agent resolution at Launch time (unchanged from v0.9.1):
    accountID(a)  = accounts[a.label] || ''
    ownedSkills(a)= skillOverrides[a.role_id]
                    || a.owned_skills
                    || [a.primary_skill]

  Operator-locked policy 2026-05-29 (unchanged):
    Launch is BLOCKED if any agent has no resolvable account_id. The wizard
    says so with `ready`, by the rule of Stage 5: a type that signs in on the
    host needs none (#741).

  Architect-greenlit redesign 2026-05-30 (#252):
    1. Primary CTA lives in the OUTER wizard footer via `controller`
       $bindable — parent reads `controller.canLaunch` / `controller.label`
       / `controller.launching` and calls `controller.launch()`.
    2. Plain `<table>` summary (Label · Role · Type · Model · Account)
       replaces the per-row chip-wrap. Role cell carries a tooltip
       listing the agent's owned skills.
    3. Account roll-up in the team header — shown ONCE when all agents
       share an account; per-row column otherwise.
    4. Pre-flight collapsed to a one-liner with `<details>` expander.
    5. Per-agent inline progress during launch: queued → spawning →
       ready / failed. Sequential awaits (per-v0.9.2 architect call).
    6. Partial-failure: failed rows show inline error + per-row Retry
       button; heading-level "Retry N failed agents" too.
-->
<script>
  import { ask } from '../../lib/setup.js';
  import { sameAddress } from '../../lib/git.js';
  import { onDestroy } from 'svelte';
  import PreflightChecks from './PreflightChecks.svelte';

  let {
    selection,
    ready = true,
    saveAsRecipe = $bindable(false),
    graphifyEnabled = $bindable(true), // #725 — see the Plugins toggle below
    names = $bindable({}), // agentLabel → the name that the person wrote
    onlaunch,
    controller = $bindable({
      label: 'Launch',
      canLaunch: false,
      launching: false,
      launch: () => {},
    }),
  } = $props();

  let preflight = $state({ ready: false, anyFail: false });
  let launchError = $state('');
  let skillCache = $state({});
  let roleCache = $state({});

  // Per-agent result tracking. Map of agentLabel → {status, durationMs, error}.
  // status ∈ 'queued' | 'spawning' | 'ready' | 'failed'
  // null = pre-launch (not yet attempted)
  let launchResults = $state(null);
  let launchingNow = $state(false);

  async function loadSkillNames() {
    try {
      const r = await fetch('/api/v1/skills');
      if (!r.ok) return;
      const j = await r.json();
      const m = {};
      for (const s of (j.skills || [])) m[s.id] = s;
      skillCache = m;
    } catch {}
  }
  async function loadRoleNames() {
    try {
      const r = await fetch('/api/v1/roles');
      if (!r.ok) return;
      const j = await r.json();
      const m = {};
      const list = Array.isArray(j) ? j : (j.roles || []);
      for (const role of list) m[role.id] = role;
      roleCache = m;
    } catch {}
  }
  const howMany = (n) => (n === 1 ? '1 agent' : `${n} agents`);

  // The names in use, those of stopped agents too: a taken one is said here, before
  // the start fails because of it.
  let liveAgentNames = $state(new Set());
  async function loadLiveAgentNames() {
    try {
      const r = await fetch('/api/v1/sessions');
      if (!r.ok) return;
      const j = await r.json();
      const list = Array.isArray(j?.sessions) ? j.sessions
                 : Array.isArray(j) ? j : [];
      liveAgentNames = new Set(list.map(s => s.name).filter(Boolean));
      const folder = await ownFolder(selection?.repo);
      sameFolder = folder ? list.filter(s => s.live && !s.exited && (s.cwd || '').endsWith('/workspaces/' + folder)).map(s => s.name) : [];
    } catch {}
  }
  // Agents on one repository work in one folder. The daemon names it after the
  // address without a user in it, a built-in one after its name.
  let sameFolder = $state([]);
  // Another account of the same server has a folder of its own, which the daemon knows.
  async function ownFolder(repo) {
    const address = repo?.clone_url, by = repo?.provider_id || repo?.token_id || '';
    if (!address) return folderOf(repo);
    const clones = ((await ask('/repositories').catch(() => ({}))).projects || []).filter((p) => sameAddress(p.address, address));
    return clones.find((p) => p.account === by)?.folder ?? (clones.some((p) => p.account) ? '' : folderOf(repo));
  }
  function folderOf(repo) {
    const id = repo?.kind === 'builtin'
      ? 'embedded-' + (repo.full_name || '').split('/').pop()
      : (repo?.clone_url || '').replace(/^(\w+:\/\/)[^/@]*@/, '$1');
    return id.replace(/[^A-Za-z0-9_-]/gu, '-') || '-';
  }
  $effect(() => { loadSkillNames(); loadRoleNames(); loadLiveAgentNames(); });

  // What stands in the name fields until the person writes there: the name from the
  // template, with a number when it is taken.
  const suggested = $derived.by(() => {
    const out = {}, used = new Set(liveAgentNames);
    const bases = (selection?.members || []).map((m) => [m.label, m.label.trim().replace(/\s+/g, '-')]);
    for (const [label, base] of bases) if (!used.has(base)) { out[label] = base; used.add(base); }
    for (const [label, base] of bases) {
      if (out[label]) continue;
      let i = 2;
      while (used.has(`${base}-${i}`)) i++;
      out[label] = `${base}-${i}`;
      used.add(out[label]);
    }
    return out;
  });
  const nameOf = (m) => (names[m.label] ?? suggested[m.label] ?? m.label).trim();
  // An agent that has started has its name.
  const canName = (m) => !launchingNow && (!launchResults?.[m.label] || launchResults[m.label].status === 'failed');

  // Why the agent cannot have this name, '' when it can. Rare signs are left to the daemon.
  function nameFault(m) {
    const name = nameOf(m);
    if (!name) return 'Give it a name.';
    if (/\s/.test(name)) return `A name cannot have a space in it. Try "${name.replace(/\s+/g, '-')}".`;
    if (/[/\\]/.test(name)) return 'A name cannot have / or \\ in it.';
    if (liveAgentNames.has(name)) return `The name "${name}" is taken. Choose another one.`;
    if ((selection?.members || []).some((o) => o.label !== m.label && nameOf(o) === name)) return 'Two agents have this name. Choose another one.';
    return '';
  }

  function skillName(id) { return id ? (skillCache[id]?.name || id) : '—'; }
  function roleName(id)  { return id ? (roleCache[id]?.name || id) : '—'; }
  function memberRole(m) { return m.role_id || m.primary_skill || ''; }

  function ownedSkillsFor(m) {
    const rID = memberRole(m);
    const override = selection?.skillOverrides?.[rID];
    if (Array.isArray(override) && override.length >= 0) return override;
    if (m.owned_skills && m.owned_skills.length) return m.owned_skills;
    if (m.additional_skills && m.additional_skills.length) return m.additional_skills;
    if (m.primary_skill) return [m.primary_skill];
    return [];
  }

  function resolvedAgentType(m) {
    return selection?.agentTypeOverrides?.[m.label] || m.agent_type || 'claude-code';
  }

  function resolvedModel(m) {
    return selection?.agentModelOverrides?.[m.label] || '';
  }

  function accountFor(m) {
    return selection?.accounts?.[m.label] || '';
  }

  function shortAccount(id) {
    if (!id) return '—';
    if (id.length <= 18) return id;
    return id.slice(0, 14) + '…' + id.slice(-4);
  }

  // Team-header account roll-up: when ALL agents share the same
  // account, show it ONCE in the team header. Otherwise return null
  // and the per-row Account column will surface the variation.
  const sharedAccount = $derived.by(() => {
    const accounts = new Set((selection?.members || []).map(accountFor));
    return accounts.size === 1 ? [...accounts][0] : null;
  });

  // Coverage informational — same logic as before.
  const coverage = $derived.by(() => {
    const owned = new Set();
    for (const m of (selection?.members || [])) {
      for (const sk of ownedSkillsFor(m)) owned.add(sk);
    }
    const teamSize = (selection?.members || []).length;
    const builtins = Object.values(skillCache).filter(s => s.read_only);
    const applicable = builtins.filter(s => !(s.team_only && teamSize < 2));
    const total = applicable.length || 10;
    const covered = applicable.filter(s => owned.has(s.id));
    const missing = applicable.filter(s => !owned.has(s.id));
    return {
      total,
      coveredCount: covered.length,
      missing,
      ok: covered.length === total && total > 0,
    };
  });

  // Per-agent owned-skill list for tooltip on Role cell.
  function roleTooltip(m) {
    const skills = ownedSkillsFor(m).map(skillName);
    if (!skills.length) return roleName(memberRole(m));
    return `${roleName(memberRole(m))} — owns: ${skills.join(', ')}`;
  }

  // The status tally used by the heading + outer footer label.
  const tally = $derived.by(() => {
    if (!launchResults) return null;
    let ready = 0, failed = 0, spawning = 0, queued = 0;
    const labels = Object.keys(launchResults);
    for (const l of labels) {
      const s = launchResults[l].status;
      if (s === 'ready') ready++;
      else if (s === 'failed') failed++;
      else if (s === 'spawning') spawning++;
      else queued++;
    }
    return { total: labels.length, ready, failed, spawning, queued, done: spawning + queued === 0 };
  });

  const headingLabel = $derived.by(() => {
    if (!launchResults) return `Ready to start ${howMany((selection?.members || []).length)}`;
    if (!tally.done) return `⚡ Starting — ${tally.ready} of ${tally.total} ready`;
    if (tally.failed > 0) return `⚠ ${tally.failed} of ${tally.total} agents failed`;
    return tally.total === 1 ? '✓ The agent runs' : `✓ All ${tally.total} agents run`;
  });

  // Best-effort clean-up of a backend error payload. The runtime
  // returns plain strings sometimes + `{"error": "..."}` JSON other
  // times. The status cell is too narrow to render raw JSON, so we
  // unwrap `error` / `message` / `detail` keys, fall back to the
  // first stringy field, and finally use the raw text. Strips a
  // trailing line-break + collapses internal whitespace runs.
  function cleanError(raw) {
    if (!raw) return 'unknown error';
    let s = String(raw).trim();
    try {
      const j = JSON.parse(s);
      if (typeof j === 'string') return j;
      if (j && typeof j === 'object') {
        const pick = j.error || j.message || j.detail || j.msg
          || Object.values(j).find(v => typeof v === 'string');
        if (pick) s = String(pick);
      }
    } catch {}
    return s.replace(/\s+/g, ' '); // whole: what to do often stands at the end
  }

  // "Back" and "Cancel" while the agents start: the page stops waiting for the one
  // that starts now, and no other one starts.
  const left = new AbortController();
  onDestroy(() => left.abort());
  let slow = $state(false); // one agent takes long, most often a big repository

  // POST one agent → resolve to { ok, error }.
  async function spawnOne(m) {
    const wait = setTimeout(() => { slow = true; }, 30_000);
    try {
      const skResp = await fetch('/api/v1/skills', { signal: left.signal });
      const skJson = skResp.ok ? await skResp.json() : { skills: [] };
      const skByID = {};
      for (const s of (skJson.skills || [])) skByID[s.id] = s;
      const ownedSkills = ownedSkillsFor(m);
      const firstSkill = ownedSkills.length ? skByID[ownedSkills[0]] || {} : {};
      const accountID = accountFor(m);
      const resolvedAgent = resolvedAgentType(m);
      const resolvedMod = resolvedModel(m);
      const statSheet = (firstSkill.stat_sheet || resolvedMod)
        ? { ...(firstSkill.stat_sheet || {}), ...(resolvedMod ? { model_tier: resolvedMod } : {}) }
        : undefined;
      const body = {
        name: nameOf(m),
        agent: resolvedAgent,
        team: selection?.teamName,
        role: 'worker',
        // #596 — thread Stage 2 Repo selection through to backend cwd.
        // Was hardcoded '/home/chepherd/repos' (container-only path)
        // which (per #594) breaks host-direct deploy: cwd doesn't
        // exist → os/exec fork ENOENT → misleading 'fork/exec podman:
        // no such file' error.
        //
        // Now: prefer operator's Stage 2 Repo selection (full_name
        // → /home/chepherd/repos/<full_name>) so Stage 5 spawns into
        // the actual repo dir. Backend (#594 fix) translates
        // /home/chepherd/* → host $HOME equivalent + pre-validates
        // cwd exists with actionable error if missing.
        //
        // selection.repo shape: { kind, full_name?, clone_url?, ... }
        // — full_name is the canonical identifier across builtin +
        // external providers (see Stage2Repo.svelte:17 doc).
        cwd: selection?.repo?.full_name
          ? `/home/chepherd/repos/${selection.repo.full_name}`
          : '/home/chepherd/repos',
        // Pass provider_id when present so backend resolveProviderCwd
        // can do the smarter clone-path resolution for external/embedded
        // providers. Fallback (empty) keeps the existing $HOME default.
        provider_id: selection?.repo?.provider_id || selection?.repo?.token_id || '',
        // #651 — pass the specific repo clone_url selected in Stage 2 so
        // resolveProviderCwd clones the right repo, not the provider homepage.
        clone_url: selection?.repo?.clone_url || '',
        role_id: memberRole(m),
        owned_skills: ownedSkills,
        owned_skills_scope: m.owned_skills_scope || {},
        account_id: accountID,
        claude_token_id: accountID,
        system_prompt: firstSkill.org_override_body || firstSkill.prompt_override || '',
        stat_sheet: statSheet,
        // #725 — Graphify code-graph plugin. Default ON (build-on-spawn);
        // operator opts out per launch via the Plugins toggle below.
        disable_graphify: !graphifyEnabled,
      };
      const r = await fetch('/api/v1/sessions', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify(body),
        signal: left.signal,
      });
      if (!r.ok) {
        const t = await r.text();
        let trust = ''; // the folder that the daemon asks about
        try { trust = JSON.parse(t).trust || ''; } catch {}
        return { ok: false, error: cleanError(t || 'HTTP ' + r.status), trust };
      }
      return { ok: true };
    } catch (e) {
      return { ok: false, error: cleanError(e.message || e) };
    } finally {
      clearTimeout(wait);
      slow = false;
    }
  }

  async function runBatch(labelsToSpawn) {
    if (!ready) {
      launchError = 'Every agent needs an account selected. Go back to Accounts.';
      return;
    }
    launchingNow = true;
    launchError = '';
    const members = (selection?.members || []).filter(m => labelsToSpawn.includes(m.label));

    // Initialise / merge results map (preserve prior 'ready' rows on retry).
    const prior = launchResults || {};
    const next = { ...prior };
    for (const m of members) {
      next[m.label] = { status: 'queued', durationMs: 0, error: '' };
    }
    // Any agents NOT in this batch but already in prior keep their state.
    for (const m of (selection?.members || [])) {
      if (!next[m.label]) next[m.label] = prior[m.label] || { status: 'queued', durationMs: 0, error: '' };
    }
    launchResults = next;

    for (const m of members) {
      const before = Date.now();
      launchResults = { ...launchResults, [m.label]: { ...launchResults[m.label], status: 'spawning' } };
      const res = await spawnOne(m);
      if (left.signal.aborted) return;
      const elapsed = Date.now() - before;
      launchResults = {
        ...launchResults,
        [m.label]: res.ok
          ? { status: 'ready', durationMs: elapsed, error: '' }
          : { status: 'failed', durationMs: elapsed, error: res.error, trust: res.trust },
      };
    }
    launchingNow = false;

    // All done + zero failures → call onlaunch.
    const failedCount = Object.values(launchResults).filter(r => r.status === 'failed').length;
    if (failedCount === 0) onlaunch?.(nameOf(selection.members[0]));
  }

  async function launch() {
    const allLabels = (selection?.members || []).map(m => m.label);
    return runBatch(allLabels);
  }

  async function retryFailed() {
    if (!launchResults) return;
    const failedLabels = Object.entries(launchResults)
      .filter(([, r]) => r.status === 'failed')
      .map(([l]) => l);
    return runBatch(failedLabels);
  }

  async function retryOne(label) {
    return runBatch([label]);
  }

  // The person trusts the settings in this folder. All agents that were refused because
  // of it start then.
  async function trustFolder(folder) {
    launchError = '';
    try {
      const r = await fetch('/api/v1/folders/trusted', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ folder }),
      });
      if (!r.ok) throw new Error((await r.text()) || 'HTTP ' + r.status);
    } catch (e) {
      launchError = cleanError(e.message || e);
      return;
    }
    return runBatch(Object.entries(launchResults).filter(([, r]) => r.status === 'failed' && r.trust === folder).map(([l]) => l));
  }

  // Drive the outer wizard footer's primary CTA via the controller
  // $bindable. SpawnWizardV9 reads {label, canLaunch, launching} for
  // the button and invokes controller.launch() on click.
  $effect(() => {
    const failedCount = launchResults
      ? Object.values(launchResults).filter(r => r.status === 'failed').length
      : 0;
    const launchedAtLeastOne = !!launchResults;
    controller = {
      label: launchingNow
        ? `⟳ ${tally?.ready || 0} / ${tally?.total || 0}`
        : (launchedAtLeastOne
            ? (failedCount > 0 ? `Retry ${failedCount} failed` : '✓ Done')
            : `⚡ Launch ${howMany((selection?.members || []).length)}`),
      canLaunch: !preflight.anyFail && ready && !launchingNow
                  && (selection?.members || []).every((m) => !canName(m) || !nameFault(m))
                  && (launchedAtLeastOne ? failedCount > 0 : true),
      launching: launchingNow,
      launch: launchedAtLeastOne ? retryFailed : launch,
    };
  });
</script>

<div class="stage6">
  <h2>{headingLabel}</h2>

  <div class="team-header">
    <div class="th-left">
      <div class="th-team">{selection?.teamName || '—'}</div>
      <div class="th-meta">
        {selection?.template?.name || '—'} ·
        {selection?.repo?.full_name || '—'}
        <span class="th-kind">({selection?.repo?.kind === 'address' ? 'by address' : selection?.repo?.kind || '—'})</span>
      </div>
    </div>
    {#if sharedAccount}
      <div class="th-account" title={sharedAccount}>
        <span class="th-account-lbl">Account{(selection?.members || []).length > 1 ? ' · all agents' : ''}</span>
        <span class="th-account-id">⚓ {shortAccount(sharedAccount)}</span>
      </div>
    {/if}
  </div>

  {#if sameFolder.length > 0 && !launchResults}
    <p class="same-folder" role="status">
      <strong>{new Intl.ListFormat('en').format(sameFolder)}</strong>
      {sameFolder.length === 1 ? 'works' : 'work'} in this folder too: they share the files and the branch.
    </p>
  {/if}
  {#if slow && selection?.repo?.clone_url}
    <p class="same-folder" role="status">This takes longer than usual. A big repository needs some minutes. You can also go back.</p>
  {/if}

  <table class="agents-table" class:launching={launchingNow || !!launchResults}>
    <thead>
      <tr>
        <th class="col-label">Name</th>
        <th class="col-role">Role</th>
        <th class="col-type">Type</th>
        <th class="col-model">Model</th>
        {#if !sharedAccount && !launchResults}<th class="col-account">Account</th>{/if}
        {#if launchResults}<th class="col-status">Status</th>{/if}
      </tr>
    </thead>
    <tbody>
      {#each selection?.members || [] as m (m.label)}
        {@const r = launchResults?.[m.label]}
        <tr class:row-ready={r?.status === 'ready'}
            class:row-spawning={r?.status === 'spawning'}
            class:row-failed={r?.status === 'failed'}
            class:row-queued={r?.status === 'queued'}>
          <td class="col-label">
            {#if canName(m)}
              {@const fault = nameFault(m)}
              <input class="name" class:bad={fault} type="text" spellcheck="false" autocomplete="off" autocapitalize="off" autocorrect="off"
                aria-label={`Name of the ${m.label} agent`} aria-invalid={!!fault}
                value={names[m.label] ?? suggested[m.label] ?? ''}
                oninput={(e) => (names[m.label] = e.currentTarget.value)} />
              {#if fault}<small class="name-fault" role="alert">{fault}</small>
              {:else if names[m.label] == null && liveAgentNames.has(m.label)}<small class="name-hint">The name "{m.label}" is taken.</small>{/if}
            {:else}
              {nameOf(m)}
            {/if}
          </td>
          <td class="col-role" title={roleTooltip(m)}>{roleName(memberRole(m))}</td>
          <td class="col-type">{resolvedAgentType(m)}</td>
          <td class="col-model">{resolvedModel(m) || '—'}</td>
          {#if !sharedAccount && !launchResults}
            {#if accountFor(m)}
              <td class="col-account" title={accountFor(m)}>⚓ {shortAccount(accountFor(m))}</td>
            {:else}
              <td class="col-account">host login</td>
            {/if}
          {/if}
          {#if launchResults}
            <td class="col-status">
              {#if r?.status === 'ready'}
                <span class="status-ready">✓ ready <em>({(r.durationMs / 1000).toFixed(1)}s)</em></span>
              {:else if r?.status === 'spawning'}
                <span class="status-spawning">⟳ starting…</span>
              {:else if r?.status === 'failed'}
                <span class="status-failed" title={r.error}>⚠ {r.error}</span>
                {#if r.trust}
                  <button class="row-retry" type="button" onclick={() => trustFolder(r.trust)} disabled={launchingNow || !!nameFault(m)}>Trust this folder and start</button>
                {:else}
                  <button class="row-retry" type="button" onclick={() => retryOne(m.label)} disabled={launchingNow || !!nameFault(m)}>Retry</button>
                {/if}
              {:else}
                <span class="status-queued">· queued</span>
              {/if}
            </td>
          {/if}
        </tr>
      {/each}
    </tbody>
  </table>

  {#if Object.keys(skillCache).length > 0 && !coverage.ok && !launchResults}
    <div class="coverage-note">
      <span class="coverage-icon">⚠</span>
      <span class="coverage-text">
        <strong>{coverage.coveredCount}/{coverage.total}</strong> LEAN skills covered.
        Missing: {coverage.missing.map(m => m.name).join(', ')}.
        <em>Informational — Launch is still enabled.</em>
      </span>
    </div>
  {/if}

  {#if !launchResults}
    <details class="preflight-details" open={preflight.anyFail}>
      <summary>
        <span class="pf-summary-label">Pre-flight</span>
        <span class="pf-summary-state">
          {#if preflight.anyFail}⚠ checks failed{:else if preflight.ready}✓ checks passed{:else}⟳ running…{/if}
        </span>
      </summary>
      <PreflightChecks selection={selection} onstate={(s) => preflight = s} />
    </details>

    <label class="recipe">
      <input type="checkbox" bind:checked={saveAsRecipe} />
      Save this team as a recipe
    </label>

    <!-- #725 — Plugins: Graphify code-graph (default on; opt out per launch) -->
    <label class="recipe" title="Builds a per-agent code knowledge graph on spawn (tree-sitter, no LLM). Queryable via agenity.graph_explain / graph_path. Uncheck to skip.">
      <input type="checkbox" bind:checked={graphifyEnabled} />
      Graphify code-graph plugin <span class="plugin-hint">— built on spawn, queryable by the agent</span>
    </label>
  {/if}

  {#if launchError}
    <p class="err">⚠ {launchError}</p>
  {/if}

  {#if !launchResults}
    <!--
      Preflight checks run silently when collapsed; mount the component
      detached so onstate fires for the controller's canLaunch gate.
      The visible component above is inside <details> — it only renders
      when expanded — so we mount a hidden instance here for the side
      effect when collapsed.
    -->
    <div class="preflight-hidden" aria-hidden="true">
      <PreflightChecks selection={selection} onstate={(s) => preflight = s} />
    </div>
  {/if}
</div>

<style>
  .stage6 { padding: 1.1rem 1.25rem; }
  h2 { font-size: 1.1rem; margin: 0 0 0.85rem 0; font-weight: 600; }

  /* Team header — single-row identity bar with team name + repo on
     the left and an account roll-up on the right when all agents
     share. Replaces the old <dl class="summary"> + .reused split. */
  .name { width: 100%; min-width: 9rem; box-sizing: border-box; padding: 0.25rem 0.4rem; font: inherit; color: inherit; background: transparent; border: 1px solid var(--border, #2a2a2a); border-radius: 4px; }
  .name.bad { border-color: var(--danger, #ff6b6b); }
  .name-fault, .name-hint { display: block; margin-top: 0.2rem; font-size: 0.74rem; white-space: normal; }
  .name-fault { color: var(--danger, #ff6b6b); }
  .name-hint { color: var(--fg-muted, #aaa); }

  .team-header {
    display: flex; align-items: center; gap: 1rem;
    padding: 0.7rem 0.85rem;
    background: color-mix(in srgb, var(--accent-2, #87ceeb) 4%, transparent);
    border: 1px solid var(--border, #2a2a2a);
    border-radius: 6px;
    margin-bottom: 0.9rem;
  }
  .th-left { flex: 1; min-width: 0; }
  .th-team { font-weight: 600; font-size: 0.95rem; color: var(--fg, #f5f5f5); }
  .th-meta { font-size: 0.78rem; color: var(--fg-muted, #888); margin-top: 0.15rem; }
  .th-kind { color: var(--fg-faint, #777); }
  .th-account {
    text-align: right; flex-shrink: 0;
    font-size: 0.78rem;
  }
  .th-account-lbl { color: var(--fg-muted, #888); }
  .th-account-id { display: block; color: var(--accent-2, #87ceeb); font-weight: 500; margin-top: 0.15rem; font-family: ui-monospace, SFMono-Regular, monospace; }

  /* Agent summary table — uniform 32px rows, 4 (or 5/6) columns, no
     chip-wrap. The Role cell carries a title= tooltip listing the
     agent's owned skills so the operator can still inspect skills
     without the visual noise. */
  .agents-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.85rem;
    table-layout: fixed;
    margin-bottom: 0.85rem;
  }
  .agents-table thead th {
    text-align: left;
    color: var(--fg-muted, #888);
    font-weight: 500;
    font-size: 0.74rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    padding: 0.4rem 0.55rem 0.3rem 0.55rem;
    border-bottom: 1px solid var(--border, #2a2a2a);
  }
  .agents-table tbody td {
    padding: 0.42rem 0.55rem;
    border-bottom: 1px solid var(--border, #2a2a2a);
    color: var(--fg, #f5f5f5);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    vertical-align: middle;
  }
  /* Status cell needs to wrap a multi-line error + show the inline
     Retry button without clipping. Override the global cell rule. */
  .agents-table tbody td.col-status {
    white-space: normal;
    overflow: visible;
    text-overflow: clip;
    line-height: 1.35;
  }
  .agents-table tbody td.col-status .status-failed {
    display: inline-block;
    max-width: 70%;
    word-break: break-word;
  }
  .agents-table tbody tr:hover { background: color-mix(in srgb, var(--fg, #f5f5f5) 3%, transparent); }
  .col-label { width: 18%; font-weight: 600; }
  .col-role  { width: 26%; color: var(--accent-2, #87ceeb); }
  .col-type  { width: 16%; color: var(--fg-muted, #aaa); font-family: ui-monospace, SFMono-Regular, monospace; font-size: 0.78rem; }
  .col-model { width: 18%; color: var(--fg-muted, #aaa); font-family: ui-monospace, SFMono-Regular, monospace; font-size: 0.78rem; }
  .col-account { width: 22%; font-family: ui-monospace, SFMono-Regular, monospace; font-size: 0.78rem; color: var(--fg-muted, #aaa); }
  .col-status { width: 30%; }

  /* Per-row launch state colors. Spawning/ready/failed/queued. */
  tr.row-ready    .col-status .status-ready    { color: var(--success, #4ade80); }
  tr.row-ready    .col-status .status-ready em { color: var(--fg-muted, #888); font-style: italic; font-size: 0.75rem; }
  tr.row-spawning .col-status .status-spawning { color: var(--accent-2, #87ceeb); }
  tr.row-failed   { background: color-mix(in srgb, var(--danger, #e74c3c) 8%, transparent); }
  tr.row-failed   .col-status .status-failed   { color: var(--danger, #e74c3c); font-size: 0.78rem; }
  tr.row-queued   .col-status .status-queued   { color: var(--fg-faint, #666); }
  .row-retry {
    margin-left: 0.5rem;
    padding: 0.18rem 0.6rem;
    background: transparent;
    color: var(--accent-2, #87ceeb);
    border: 1px solid var(--accent-2, #87ceeb);
    border-radius: 4px;
    cursor: pointer;
    font-size: 0.74rem;
    font: inherit;
    font-weight: 500;
  }
  .row-retry:hover { background: var(--bg-elevated, #1a1a1a); }
  .row-retry:disabled { background: var(--border, #2a2a2a); color: var(--fg-muted, #888); cursor: not-allowed; }

  /* Coverage notice — kept but compact + muted relative to the agents
     table which now carries the primary information density. */
  .same-folder {
    background: color-mix(in srgb, var(--warn, #ffa500) 6%, transparent);
    border: 1px solid color-mix(in srgb, var(--warn, #ffa500) 25%, transparent);
    border-radius: 5px; padding: 0.4rem 0.65rem;
    margin: 0 0 0.85rem 0; font-size: 0.85rem;
  }
  .coverage-note {
    background: color-mix(in srgb, var(--warn, #ffa500) 6%, transparent);
    border: 1px solid color-mix(in srgb, var(--warn, #ffa500) 25%, transparent);
    border-radius: 5px; padding: 0.4rem 0.65rem;
    margin: 0 0 0.85rem 0;
    display: flex; gap: 0.5rem; align-items: flex-start;
    font-size: 0.78rem;
  }
  .coverage-icon { color: var(--warn, #ffa500); flex-shrink: 0; }
  .coverage-text { color: var(--fg, #f5f5f5); line-height: 1.4; }
  .coverage-text em { color: var(--fg-muted, #aaa); font-style: italic; font-size: 0.74rem; }

  /* Pre-flight collapsed by default — one-liner summary that operators
     can expand for details. Replaces the always-on 75px panel. */
  .preflight-details {
    border: 1px solid var(--border, #2a2a2a);
    border-radius: 5px;
    padding: 0.4rem 0.65rem;
    margin-bottom: 0.85rem;
  }
  .preflight-details summary {
    cursor: pointer; font-size: 0.82rem;
    display: flex; align-items: center; gap: 0.85rem;
    list-style: none;
  }
  .preflight-details summary::-webkit-details-marker { display: none; }
  .preflight-details summary::before {
    content: '▸'; color: var(--fg-muted, #888);
    font-size: 0.7rem; transition: transform 100ms;
  }
  .preflight-details[open] summary::before { transform: rotate(90deg); }
  .pf-summary-label { font-weight: 500; color: var(--fg-muted, #888); }
  .pf-summary-state { color: var(--fg, #f5f5f5); }

  /* A phone has no room for all columns: the name and why an agent did not start come first. */
  @media (max-width: 719px) {
    .name { min-width: 0; }
    .col-type, .launching .col-role, .launching .col-model { display: none; }
    .col-label { width: 44%; }
    .launching .col-label { width: 34%; }
    .launching .col-status { width: 66%; }
    .agents-table tbody td.col-status .status-failed { max-width: 100%; }
    .agents-table tbody td.col-status .row-retry { display: block; margin: 0.4rem 0 0; min-height: 40px; }
  }

  .recipe {
    display: inline-flex; align-items: center; gap: 0.4rem;
    color: var(--fg-muted, #aaa); font-size: 0.85rem;
    margin-top: 0.2rem;
  }

  .err { color: var(--danger, #e74c3c); font-size: 0.85rem; margin: 0.5rem 0; }

  /* Hidden mount used to drive preflight side-effects when the
     <details> panel is collapsed. aria-hidden + visually hidden. */
  .preflight-hidden {
    position: absolute;
    width: 1px; height: 1px;
    margin: -1px; padding: 0; border: 0;
    overflow: hidden; clip: rect(0 0 0 0);
    pointer-events: none;
  }
</style>
