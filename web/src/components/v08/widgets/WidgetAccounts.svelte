<!--
  WidgetAccounts — one place to see + manage every connected credential.
  Lists vault entries grouped by provider category:
    Claude  (claude-oauth, anthropic-api)
    GitHub  (github-pat, plus the legacy git-providers list for github kind)
    GitLab  (gitlab-pat + git-providers)
    Bitbucket (git-providers)
    Gitea (git-providers)
    Other (anything else)

  Per-entry actions: delete; a Claude account says whether its sign-in
  still holds, and is connected again right here.

  Read-only on the actual token VALUE — chepherd's vault never returns
  the secret over the API once stored (has_token: bool only).
-->
<script>
  import ClaudeAccountConnect from '../../v09/ClaudeAccountConnect.svelte';
  import { EMPTY, loadRegister, ofInstallation, takesKey } from '../../../lib/register.js';

  let claude = $state(null);     // {tokens, shared} of /claude-tokens; null: not known
  let connecting = $state(null); // the id of the Claude account that is connected again, '' for a first one
  let vault = $state([]);
  let providers = $state([]);
  let loading = $state(true);
  let register = $state(EMPTY);
  let error = $state('');

  const API = '/api-v08/v1';

  async function load() {
    loading = true; error = '';
    loadRegister(API).then((r) => { register = r; }, () => {}); // without it only the keys of the installation are missing
    try {
      const cRes = await fetch(`${API}/claude-tokens`).catch(() => null);
      claude = cRes?.ok ? await cRes.json() : null;
      const [vRes, pRes] = await Promise.all([
        fetch(`${API}/vault`),
        fetch(`${API}/git-providers`),
      ]);
      const vJ = vRes.ok ? await vRes.json() : [];
      vault = Array.isArray(vJ) ? vJ : (Array.isArray(vJ.creds) ? vJ.creds : []);
      const pJ = pRes.ok ? await pRes.json() : { providers: [] };
      providers = Array.isArray(pJ.providers) ? pJ.providers : (Array.isArray(pJ) ? pJ : []);
    } catch (e) {
      error = String(e?.message || e);
    } finally {
      loading = false;
    }
  }

  // A key for a source of models, or the account for a place where agents run. Which ones
  // there are says the register; a copilot token is a token for GitHub, which has its own way.
  let adding = $state(false);
  let kind = $state('');
  let key = $state('');
  let saving = $state(false);
  let refused = $state('');
  const kinds = $derived([
    ...register.providers.filter((p) => takesKey(p) && p.account !== 'github-pat'),
    ...register.places.filter((p) => p.account),
  ].sort((a, b) => a.name.localeCompare(b.name)));
  const chosen = $derived(kinds.find((k) => k.account === kind));

  async function openAdd() {
    adding = true; refused = '';
    try { register = await loadRegister(API); } catch (e) { refused = e?.message || String(e); }
  }
  async function saveKey() {
    saving = true; refused = '';
    try {
      const r = await fetch(`${API}/vault`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ provider: kind, label: chosen.name, value: key.trim() }),
      });
      if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
      key = ''; kind = ''; adding = false;
      await load();
    } catch (e) {
      refused = e?.message || String(e);
    } finally {
      saving = false;
    }
  }

  async function deleteVaultEntry(id) {
    if (!confirmDelete(id)) return;
    try {
      const r = await fetch(`${API}/vault/${encodeURIComponent(id)}`, { method: 'DELETE' });
      if (!r.ok) throw new Error(await r.text());
      await load();
    } catch (e) {
      error = 'delete failed: ' + (e?.message || e);
    }
  }

  async function deleteGitProvider(id) {
    if (!confirmDelete(id)) return;
    try {
      // Git-provider IDs are composite ("github:https://...") — must
      // use the ?id= query-param form, not path segment (Go ServeMux
      // 301-redirects on "//" and breaks the lookup).
      const r = await fetch(`${API}/git-providers/?id=${encodeURIComponent(id)}`, { method: 'DELETE' });
      if (!r.ok) throw new Error(await r.text());
      await load();
    } catch (e) {
      error = 'delete failed: ' + (e?.message || e);
    }
  }

  // Inline confirmation state instead of window.confirm (no browser dialogs).
  let pendingDelete = $state('');
  function confirmDelete(id) {
    if (pendingDelete === id) {
      pendingDelete = '';
      return true;
    }
    pendingDelete = id;
    setTimeout(() => { if (pendingDelete === id) pendingDelete = ''; }, 5000);
    return false;
  }

  // Group every credential into one list with normalised display.
  const sections = $derived.by(() => {
    const groups = {
      claude:    { label: 'Claude',    icon: '✻', entries: [] },
      github:    { label: 'GitHub',    icon: '⓪', entries: [] },
      gitlab:    { label: 'GitLab',    icon: '⓪', entries: [] },
      bitbucket: { label: 'Bitbucket', icon: '⓪', entries: [] },
      gitea:     { label: 'Gitea',     icon: '⓪', entries: [] },
      other:     { label: 'Other',     icon: '⚓', entries: [] },
    };
    // Where all agents share the sign-in of this machine, the vault's are not used.
    const tokens = (claude?.tokens || []).filter((t) => !claude.shared || t.id === 'host');
    const signIn = (t) => ({ state: t.ended ? 'Sign-in ended' : 'Connected', bad: t.ended, again: t.id });
    for (const t of tokens.filter((t) => t.id === 'host')) {
      groups.claude.entries.push({
        kind: 'claude', id: t.id, label: t.address || 'Claude account',
        sub: claude.shared ? 'used by all agents' : 'the sign-in of this machine', ...signIn(t),
      });
    }
    for (const v of vault) {
      const p = (v.provider || '').toLowerCase();
      let bucket = 'other';
      if (p === 'claude-oauth' || p === 'anthropic-api')           bucket = 'claude';
      else if (p === 'github-pat')                                  bucket = 'github';
      else if (p === 'gitlab-pat')                                  bucket = 'gitlab';
      else if (p.startsWith('github'))                              bucket = 'github';
      else if (p.startsWith('gitlab'))                              bucket = 'gitlab';
      else if (p.startsWith('bitbucket'))                           bucket = 'bitbucket';
      else if (p.startsWith('gitea'))                               bucket = 'gitea';
      groups[bucket].entries.push({
        kind: 'vault', id: v.id, provider: v.provider,
        label: v.label || v.id,
        sub: v.provider_label || v.provider,
        when: v.created_at || v.updated_at,
        del: () => deleteVaultEntry(v.id),
        ...tokens.filter((t) => t.id === v.id).map(signIn)[0],
      });
    }
    for (const a of ofInstallation(register)) {
      groups.other.entries.push({ kind: 'installation', id: a.id, label: a.provider_label, sub: a.label, state: 'Connected' });
    }
    // git-providers list — separate API but operator-equivalent.
    for (const p of providers) {
      const kind = (p.kind || '').toLowerCase();
      let bucket = 'other';
      if (kind === 'github')         bucket = 'github';
      else if (kind === 'gitlab')    bucket = 'gitlab';
      else if (kind === 'bitbucket') bucket = 'bitbucket';
      else if (kind === 'gitea')     bucket = 'gitea';
      else if (kind === 'embedded')  continue; // not an operator account
      groups[bucket].entries.push({
        kind: 'provider', id: p.id, provider: kind,
        label: p.display_name || p.repo_url || p.id,
        sub: p.has_token ? p.repo_url : 'NO TOKEN — re-paste on the wizard',
        when: p.registered_at,
        del: () => deleteGitProvider(p.id),
        bad: !p.has_token,
      });
    }
    return Object.entries(groups)
      .filter(([_, g]) => g.entries.length > 0)
      .map(([k, g]) => ({ k, ...g }));
  });

  const noClaude = $derived(!!claude && !claude.tokens.some((t) => t.id === 'host' || !claude.shared));

  function ageString(iso) {
    if (!iso) return '—';
    const s = Math.floor((Date.now() - new Date(iso).getTime()) / 1000);
    if (s < 60) return `${s}s ago`;
    if (s < 3600) return `${Math.floor(s/60)}m ago`;
    if (s < 86400) return `${Math.floor(s/3600)}h ago`;
    return `${Math.floor(s/86400)}d ago`;
  }

  $effect(() => { load(); });
</script>

<div class="accounts">
  <header class="row top">
    <h4>Accounts</h4>
    <button type="button" class="link" onclick={() => (adding ? (adding = false) : openAdd())}>{adding ? '× Cancel' : '+ Add a key'}</button>
    <button type="button" class="link" onclick={load} title="reload">↻</button>
  </header>

  {#if adding}
    <form class="add" onsubmit={(e) => { e.preventDefault(); saveKey(); }}>
      <select aria-label="What the key is for" bind:value={kind}>
        <option value="">— what is it for? —</option>
        {#each kinds as k (k.id)}<option value={k.account}>{k.name}</option>{/each}
      </select>
      {#if chosen}
        {#if chosen.about}<p class="hint">{chosen.about}</p>{/if}
        {#if chosen.ready === false}<p class="hint">Agenity keeps the account. No agent runs there yet.</p>{/if}
        <input type="password" autocomplete="off" aria-label={`The key for ${chosen.name}`} placeholder="paste the key" bind:value={key} />
        <div class="sub-line">
          {#if chosen.get_key}<a class="link" href={chosen.get_key} target="_blank" rel="noreferrer">Get a key →</a>{/if}
          <button type="submit" class="save" disabled={saving || !key.trim()}>{saving ? 'Saving…' : 'Save key'}</button>
        </div>
      {/if}
      {#if refused}<p class="err" role="alert">⚠ {refused}</p>{/if}
    </form>
  {/if}

  {#if connecting !== null}
    <ClaudeAccountConnect autostart replaces={connecting}
      oncomplete={() => { connecting = null; load(); }} oncancel={() => (connecting = null)} />
  {:else if noClaude}
    <p class="hint">
      No Claude account is connected.
      <button type="button" class="link" onclick={() => (connecting = '')}>Connect a Claude account</button>
    </p>
  {/if}

  {#if loading}
    <p class="hint">Loading…</p>
  {:else if error}
    <p class="err">⚠ {error}</p>
    <button class="link" onclick={load}>Try again</button>
  {:else if sections.length === 0}
    <p class="hint">
      No accounts yet. Connect Claude or a git provider with <strong>+ new</strong>, or add a key for another
      source of models here.
    </p>
  {:else}
    {#each sections as section (section.k)}
      <section class="group">
        <h5><span class="g-icon">{section.icon}</span> {section.label} <span class="g-count">({section.entries.length})</span></h5>
        <ul>
          {#each section.entries as entry (entry.kind + ':' + entry.id)}
            <li class="entry" class:bad={entry.bad}>
              <div class="line">
                <span class="label">{entry.label}</span>
                <span class="when">{entry.state || ageString(entry.when)}</span>
              </div>
              <div class="sub-line">
                <span class="sub">{entry.sub}</span>
                {#if entry.again}
                  <button type="button" class="link" onclick={() => (connecting = entry.again)}>Connect again</button>
                {/if}
                {#if !entry.del}
                {:else if pendingDelete === entry.id}
                  <button type="button" class="danger" onclick={() => entry.del()}>Confirm delete</button>
                {:else}
                  <button type="button" class="del" onclick={() => entry.del()} title="remove this credential">✕</button>
                {/if}
              </div>
            </li>
          {/each}
        </ul>
      </section>
    {/each}
  {/if}
</div>

<style>
  .accounts { padding: 0.7rem 0.85rem; height: 100%; overflow-y: auto; background: var(--bg); }
  .row.top { display: flex; align-items: center; gap: 0.5rem; margin: 0 0 0.45rem 0; }
  h4 { margin: 0; flex: 1; font-size: 0.74rem; color: var(--fg-muted); text-transform: uppercase; letter-spacing: 0.06em; font-weight: 600; }
  .group { margin-bottom: 0.95rem; }
  h5 {
    margin: 0 0 0.4rem 0; font-size: 0.78rem; color: var(--fg, #f5f5f5);
    display: flex; align-items: center; gap: 0.35rem; font-weight: 600;
  }
  .g-icon { color: var(--accent-2, #87ceeb); }
  .g-count { color: var(--fg-muted, #888); font-size: 0.72rem; font-weight: 400; }
  ul { list-style: none; padding: 0; margin: 0; display: flex; flex-direction: column; gap: 0.32rem; }
  .entry {
    background: var(--bg-elevated, #1a1a1a); border: 1px solid var(--border, #2a2a2a);
    border-radius: 4px; padding: 0.42rem 0.6rem;
    display: flex; flex-direction: column; gap: 0.18rem;
  }
  .entry.bad { border-color: rgba(231,76,60,0.4); background: rgba(231,76,60,0.06); }
  .line { display: flex; align-items: baseline; gap: 0.5rem; }
  .label { font-weight: 600; font-size: 0.86rem; color: var(--fg, #f5f5f5); flex: 1; word-break: break-all; }
  .when { font-size: 0.72rem; color: var(--fg-muted, #888); }
  .sub-line { display: flex; align-items: center; gap: 0.5rem; }
  .sub { font-size: 0.76rem; color: var(--fg-muted, #aaa); flex: 1; word-break: break-all; }
  .entry.bad .sub { color: #e74c3c; }
  .del {
    background: transparent; border: 0; color: var(--fg-muted, #888);
    cursor: pointer; padding: 0 0.32rem; font: inherit; font-size: 0.9rem;
  }
  .del:hover { color: var(--danger, #e74c3c); }
  .danger {
    background: rgba(231,76,60,0.18); border: 1px solid rgba(231,76,60,0.45);
    color: #e74c3c; padding: 0.18rem 0.55rem; border-radius: 3px;
    cursor: pointer; font: inherit; font-size: 0.72rem; font-weight: 600;
  }
  .link {
    background: transparent; border: 0; color: var(--accent-2, #87ceeb);
    cursor: pointer; font: inherit; font-size: 0.86rem; padding: 0;
  }
  .link:hover { text-decoration: underline; }
  .add { display: flex; flex-direction: column; gap: 0.4rem; margin-bottom: 0.8rem; }
  .add select, .add input {
    width: 100%; box-sizing: border-box; padding: 0.4rem 0.5rem; border-radius: 4px; font: inherit; font-size: 0.86rem;
    border: 1px solid var(--border, #2a2a2a); background: var(--bg, #0a0a0a); color: var(--fg, #f5f5f5);
  }
  .save {
    margin-left: auto; padding: 0.3rem 0.8rem; border-radius: 4px; cursor: pointer; font: inherit; font-size: 0.82rem;
    border: 1px solid var(--border, #2a2a2a); background: var(--bg-elevated, #1a1a1a); color: var(--fg, #f5f5f5);
  }
  .save:disabled { opacity: 0.55; cursor: default; }
  .hint { color: var(--fg-muted, #888); font-size: 0.84rem; line-height: 1.45; margin: 0.4rem 0; }
  .hint strong { color: var(--accent-2, #87ceeb); }
  .err { color: var(--danger, #e74c3c); font-size: 0.84rem; margin: 0.4rem 0; }
</style>
