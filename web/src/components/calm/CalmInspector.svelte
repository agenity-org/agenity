<!--
  CalmInspector — identity + scorecard + lifecycle actions for an agent.
  Reads from the live session object (real /api/v1/sessions data); writes
  via the documented session-action endpoints.
-->
<script>
  import Face from '../chat/Face.svelte';
  import { chatOf, modelOf } from '../../lib/chats.svelte.js';
  import { comingBack } from '../../lib/comingBack.js';
  import { agentHalt, haltAdvice } from '../../lib/agentHalt.js';
  import { lifecycle, question, callAgent, isStopped, keyboardTo } from '../../lib/lifecycle.js';
  import { askOnto, canContinue, stepOf } from '../../lib/continue.svelte.js';
  import AskFirst from '../ws/AskFirst.svelte';

  let { boundSession = null, sessions = [], named = true } = $props(); // named: false where its name stands above it

  const API = '/api/v1';
  let busy = $state('');
  let actionError = $state('');
  let handoffOpen = $state(false);
  let handoffTarget = $state('');

  let s = $derived(boundSession);

  // Repo URL for THIS agent. Prefer an explicit session field; otherwise
  // decode it from the cwd workspace path.
  //
  // chepherd's server.go sanitizeID() builds the workspace dir name from the
  // clone URL by replacing EVERY non-[A-Za-z0-9-_] rune with a single '-'.
  // So ':' '/' and '.' all collapse to '-', e.g.
  //   https://github.com/ping-cash/ping-cash.git
  //     → https---github-com-ping-cash-ping-cash-git
  // We recover the scheme + host (host labels are known providers, so the
  // dots are unambiguous) and rebuild the owner/repo path:
  //   .../workspaces/https---github-com-ping-cash-ping-cash-git
  //     → https://github.com/ping-cash/ping-cash
  // Owner/repo names that themselves contain '-' (e.g. ping-cash) survive
  // because we split the path into exactly two segments — owner = everything
  // up to the last path slash, repo = the final segment — using the known
  // provider host as the anchor. Returns '' when nothing usable can be
  // derived (caller hides the row rather than show a broken link).
  const KNOWN_HOSTS = [
    'github.com', 'gitlab.com', 'bitbucket.org', 'codeberg.org',
    'gitea.com', 'sr.ht', 'dev.azure.com',
  ];
  function decodeRepoFromCwd(cwd) {
    if (!cwd || typeof cwd !== 'string') return '';
    const seg = cwd.split('/').filter(Boolean).pop() || '';
    // scheme is the first dash-group; the ':' '/' '/' became '---'.
    const m = seg.match(/^(https?|git|ssh)---(.+)$/);
    if (!m) return '';
    const scheme = m[1] === 'http' ? 'https' : m[1];
    let rest = m[2].replace(/-git$/, '');   // drop encoded ".git"
    // Anchor on a known host: its dotted labels are encoded as dash-joined
    // labels (github.com → github-com), so match that prefix and take the
    // remainder as the path. This sidesteps the host '.'-vs-'/' ambiguity.
    for (const host of KNOWN_HOSTS) {
      const enc = host.replace(/[^A-Za-z0-9-_]/g, '-');   // github.com → github-com
      const prefix = enc + '-';                            // path begins after host '-'
      if (rest === enc) return `${scheme}://${host}`;      // host root, no repo → no link
      if (rest.startsWith(prefix)) {
        const pathEnc = rest.slice(prefix.length);         // owner/…/repo, '/'→'-'
        if (!pathEnc) return '';
        // GitHub-style repos are host/owner/repo. The remaining single '/'
        // (the owner→repo boundary) was flattened to '-'; reconstruct the
        // canonical two-segment path by splitting on the LAST '-' only when
        // that yields two non-empty halves, so dash-bearing names survive.
        const cut = pathEnc.lastIndexOf('-');
        if (cut <= 0 || cut >= pathEnc.length - 1) {
          // Single token (no resolvable owner/repo split) → host/token.
          return `${scheme}://${host}/${pathEnc}`;
        }
        const owner = pathEnc.slice(0, cut);
        const repo = pathEnc.slice(cut + 1);
        return `${scheme}://${host}/${owner}/${repo}`;
      }
    }
    return '';
  }

  let repoUrl = $derived.by(() => {
    if (!s) return '';
    // LOSSLESS ONLY: the backend derives repo_url from the cloned repo's real
    // git remote. We deliberately do NOT fall back to decoding the cwd path —
    // that mis-splits dashed repos (ping-cash/ping-cash → ping-cash-ping/cash),
    // and a WRONG link is worse than none. No repo field → hide the row.
    const direct = s.repo_url || s.clone_url || s.html_url || s.github_url || '';
    if (!/^(https?|git|ssh):\/\//.test(direct)) return '';
    return direct.replace(/^git@([^:]+):/, 'https://$1/').replace(/\.git$/, '').replace(/\/$/, '');
  });
  // Compact display label for the repo link (drop scheme + trailing .git).
  let repoLabel = $derived(
    repoUrl ? repoUrl.replace(/^[a-z]+:\/\//, '').replace(/\.git$/, '') : ''
  );

  // Scorecard geomean (G,V,F,E,D each 0..5-ish) → single 0..100 figure.
  const SCORE_KEYS = ['G', 'V', 'F', 'E', 'D'];
  let geomean = $derived.by(() => {
    if (!s?.scorecard) return null;
    const vals = SCORE_KEYS.map((k) => Number(s.scorecard[k])).filter((n) => n > 0);
    if (!vals.length) return null;
    const prod = vals.reduce((a, b) => a * b, 1);
    return Math.round(Math.pow(prod, 1 / vals.length) * 20); // ~0..100
  });

  function fmtIdle(sec) {
    if (sec == null) return '—';
    if (sec < 60) return `${Math.round(sec)}s`;
    if (sec < 3600) return `${Math.round(sec / 60)}m`;
    return `${Math.round(sec / 3600)}h`;
  }

  let asking = $state(null);   // { title, text, yes, danger?, onyes }: a question that stands open

  async function act(name, kind, anyway = false) {
    busy = kind; actionError = '';
    if (kind !== 'stop' && kind !== 'delete') keyboardTo(name);
    actionError = await callAgent(name, kind, { anyway, ask: (q) => { asking = { ...q, onyes: () => { asking = null; act(name, kind, true); } }; } });
    busy = '';
  }
  function pick(kind) {
    const name = s.name, q = question(kind, s);
    if (q) asking = { ...q, onyes: () => { asking = null; act(name, kind); } };
    else act(name, kind);
  }

  async function doHandoff() {
    if (!s || !handoffTarget) return;
    busy = 'handoff'; actionError = '';
    try {
      const r = await fetch(`${API}/sessions/${s.name}/handoff`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ target: handoffTarget }),
      });
      const e = await r.json().catch(() => ({}));
      if (!r.ok) { actionError = e.error || `HTTP ${r.status}`; }
      else { handoffOpen = false; handoffTarget = ''; actionError = e.note || ''; } // the source may still run
    } catch (e) { actionError = String(e); }
    busy = '';
  }

  let handoffOptions = $derived(sessions.filter((x) => x.name !== s?.name && !x.exited && x.live !== false));
</script>

<div class="inspector" class:named>
  {#if !s}
    <div class="empty">
      <p>Choose an agent to see more about it.</p>
    </div>
  {:else}
    <div class="ident">
      {#if named}<Face chat={chatOf(s.name) || s} size={42} />{/if}
      <div class="ident-text">
        {#if named}<div class="ident-name">{s.name}</div>{/if}
        <div class="ident-sub">
          {[chatOf(s.name)?.lead ? 'Tech Lead' : s.role === 'worker' ? '' : s.role, s.team].filter(Boolean).join(' · ') || 'agent'}
        </div>
      </div>
      <span class="state {s.exited ? 'exited' : isStopped(s) ? 'stopped' : agentHalt(s) ? 'halted' : s.live === false ? 'offline' : s.unknown ? 'unknown' : 'live'}">
        {s.exited ? 'exited' : isStopped(s) ? 'stopped' : agentHalt(s).split(',')[0] || (s.live === false ? 'offline' : s.unknown ? 'unknown' : 'live')}
      </span>
    </div>

    {#if s.continues}<div class="note" role="status">{stepOf(s)}.</div>
    {:else if s.coming_back}<div class="note" role="status">{comingBack(s)}</div>
    {:else if agentHalt(s)}<div class="note" role="status">{haltAdvice(s)}</div>
    {:else if s.far?.says && !s.exited}<div class="note" role="status">{s.far.says}</div>
    {:else if s.note}<div class="note">{s.note}</div>{/if}

    {#if geomean != null}
      <div class="score">
        <div class="score-head">
          <span>Scorecard</span>
          <span class="score-num">{geomean}</span>
        </div>
        <div class="score-bar"><span style={`width:${geomean}%`}></span></div>
        <div class="score-grid">
          {#each SCORE_KEYS as k}
            <div class="score-cell"><span class="sk">{k}</span><span class="sv">{s.scorecard?.[k] ?? '—'}</span></div>
          {/each}
        </div>
      </div>
    {/if}

    <div class="facts">
      {#if modelOf(s)}<div class="fact"><span>Model</span><b>{modelOf(s)}</b></div>{/if}
      {#if s.agent}<div class="fact"><span>Program</span><b>{s.agent}</b></div>{/if}
      <div class="fact"><span>Runs on</span><b>{s.where ? s.far?.place ?? s.where : 'This installation'}</b></div>
      <div class="fact"><span>Last active</span><b>{s.idle_seconds == null || s.idle_seconds < 0 ? 'not yet' : s.idle_seconds < 6 ? 'now' : `${fmtIdle(s.idle_seconds)} ago`}</b></div>
      {#if !repoUrl && !s.where && s.cwd}<div class="fact"><span>Folder</span><b>{s.cwd}</b></div>{/if}
      {#if s.branch}<div class="fact"><span>Branch</span><b>{s.branch}</b></div>{/if}
      {#if repoUrl}
        <div class="fact">
          <span>Repository</span>
          <a class="repo-link" href={repoUrl} target="_blank" rel="noreferrer noopener" title={repoUrl}>{repoLabel}</a>
        </div>
      {/if}
    </div>

    {#if s.last_verdict}
      <div class="verdict">
        <div class="verdict-head">Last verdict · {s.last_verdict}</div>
        {#if s.last_verdict_msg}<div class="verdict-msg">{s.last_verdict_msg}</div>{/if}
      </div>
    {/if}

    <div class="actions">
      <button class="act whole" disabled={!!busy || !canContinue(s)} onclick={() => askOnto(s.name)}>Continue with …</button>
      {#each lifecycle(s) as it (it.kind)}
        <button class="act" class:danger={it.danger} disabled={!!busy || it.disabled} onclick={() => pick(it.kind)}>{busy === it.kind ? '…' : it.label}</button>
      {/each}
      {#if !s.coming_back}
        <button class="act" disabled={!!busy || !handoffOptions.length} onclick={() => (handoffOpen = !handoffOpen)}>Hand over</button>
      {/if}
    </div>
    {#if asking}<AskFirst {...asking} onno={() => (asking = null)} />{/if}

    {#if handoffOpen}
      <div class="handoff">
        <select bind:value={handoffTarget}>
          <option value="">choose target…</option>
          {#each handoffOptions as o}<option value={o.name}>{o.name}</option>{/each}
        </select>
        <button class="act" disabled={!handoffTarget || busy === 'handoff'} onclick={doHandoff}>Send</button>
      </div>
    {/if}

    {#if actionError}<div class="err">{actionError}</div>{/if}
  {/if}
</div>

<style>
  .inspector { height: 100%; box-sizing: border-box; overflow: auto; padding: 1.1rem 1rem; display: flex; flex-direction: column; gap: 1rem; color: var(--calm-fg); }
  .inspector:not(.named) { padding: 0 0 1rem; }
  .empty { margin: auto; text-align: center; color: var(--calm-fg-muted); font-size: 0.88rem; }
  .ident { display: flex; flex-wrap: wrap; align-items: center; gap: 0.7rem; }
  .ident-text { min-width: 0; flex: 1; }
  .ident-name { font-weight: 700; font-size: 1.02rem; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ident-sub { color: var(--calm-fg-muted); font-size: 0.82rem; }
  .state { flex: 0 0 auto; padding: 0.12rem 0.55rem; border-radius: 8px; font-size: 0.76rem; font-weight: 600; }
  .state.live { color: var(--calm-ok-text); background: var(--sea-wash); }
  .state.halted { color: var(--calm-warn-text); background: var(--sun-wash); flex: 1 0 100%; box-sizing: border-box; text-align: center; } /* longer words, on a line of their own */
  .state.exited, .state.offline, .state.unknown, .state.stopped { color: var(--calm-fg-muted); background: var(--calm-chip); }
  .note { padding: 0.6rem 0.75rem; border-radius: 10px; background: var(--calm-surface-2); font-size: 0.84rem; line-height: 1.45; overflow-wrap: anywhere; }

  .facts { display: flex; flex-direction: column; }
  .fact { display: flex; justify-content: space-between; align-items: baseline; gap: 1rem; padding: 0.5rem 0; border-top: 1px solid var(--calm-border); font-size: 0.86rem; }
  .fact:first-child { border-top: 0; }
  .fact span { flex: 0 0 auto; color: var(--calm-fg-muted); }
  .fact b, .repo-link { min-width: 0; font-weight: 500; text-align: right; overflow-wrap: anywhere; }
  .repo-link { color: var(--calm-accent-text); text-decoration: none; }
  .repo-link:hover { text-decoration: underline; }

  .score { padding: 0.8rem; border-radius: 12px; background: var(--calm-surface-2); }
  .score-head { display: flex; justify-content: space-between; align-items: baseline; font-size: 0.84rem; color: var(--calm-fg-muted); }
  .score-num { font-size: 1.3rem; font-weight: 700; color: var(--calm-fg); }
  .score-bar { height: 6px; margin: 0.5rem 0; overflow: hidden; border-radius: 6px; background: var(--calm-border); }
  .score-bar span { display: block; height: 100%; border-radius: 6px; background: var(--calm-primary); }
  .score-grid { display: grid; grid-template-columns: repeat(5, 1fr); gap: 0.3rem; }
  .score-cell { text-align: center; }
  .sk { display: block; font-size: 0.72rem; color: var(--calm-fg-muted); }
  .sv { display: block; font-size: 0.86rem; font-weight: 600; }
  .verdict { padding: 0.6rem 0.75rem; border-radius: 10px; background: var(--calm-surface-2); }
  .verdict-head { font-size: 0.8rem; font-weight: 600; color: var(--calm-fg-muted); }
  .verdict-msg { margin-top: 0.2rem; font-size: 0.86rem; }

  .actions { display: grid; grid-template-columns: 1fr 1fr; gap: 0.5rem; }
  .act.whole { grid-column: 1 / -1; }
  .act { min-height: 36px; padding: 0 0.6rem; border: 1px solid var(--calm-border); border-radius: 9px; background: var(--calm-surface); color: var(--calm-fg); font: inherit; font-size: 0.86rem; font-weight: 500; cursor: pointer; }
  .act:hover:not(:disabled) { background: var(--calm-chip-hover); }
  .act:disabled { opacity: 0.45; cursor: not-allowed; }
  .act.danger { color: var(--calm-danger-text); }
  .handoff { display: flex; gap: 0.5rem; }
  .handoff select { flex: 1; min-width: 0; min-height: 36px; padding: 0 0.5rem; border: 1px solid var(--calm-border); border-radius: 9px; background: var(--calm-input); color: var(--calm-fg); font: inherit; font-size: 0.86rem; }
  .err { padding: 0.5rem 0.7rem; border-radius: 10px; color: var(--calm-danger-text); background: var(--red-wash); font-size: 0.84rem; }
  @media (max-width: 719px) { .act, .handoff select { min-height: 44px; } }
</style>
