<!--
  ClaudeAccountConnect — seamless OAuth capture flow for an Anthropic
  Claude account. Ported from the v0.8 SpawnWizard (#136 R5 redo) when
  the v0.9 wizard split into Stage1-4 components.

  5-step dance (all 4 endpoints already exist on the backend):
    1. POST /claude-tokens/login-begin       → spawn ephemeral agent
    2. GET  /claude-tokens/login-url/{name}  → poll for OAuth URL once
                                              claude-code prints it
    3. operator clicks URL in their browser, authorises on claude.ai,
       gets redirected to a page showing the authorisation code
    4. operator pastes that code → POST /claude-tokens/login-submit/{name}
    5. server injects code into agent PTY, harvests credentials.json,
       upserts vault, terminates ephemeral agent, returns the new
       token's vault id.
  Leaving in any other way (Cancel, the wizard, the page) ends the
  ephemeral agent; the server ends it too when nobody asks for it (#770).

  Same conversational shape as the git-PAT inline flow: button → status
  → URL → code paste → done. No browser alert(); inline error banner.

  Props:
    oncomplete(tokenID): fires once the new vault entry is saved; the
                        caller can preselect it.
    oncancel():          fires when the operator cancels mid-flow.
    replaces:            the account that this one takes the place of. Where all
                         agents share one sign-in it always takes that place.
-->
<script>
  import { onMount, tick as drawn } from 'svelte';

  // autostart=true: begin the OAuth flow on mount so the parent's
  // "+ Connect Claude account" click goes straight to "Spawning
  // capture agent…" — no double-button.
  let { oncomplete, oncancel, autostart = false, replaces = '' } = $props();

  let oauthMode = $state(false);
  let oauthAgentName = ''; // no $state: while a component goes away Svelte hands out the value from before
  let oauthURL = $state('');
  let oauthCode = $state('');
  let oauthLabel = $state('');
  let oauthBusy = $state(false);
  let oauthError = $state('');
  let oauthStatus = $state('');
  let oauthPollHandle = null;
  let left = false;       // the person went away from this sign-in
  let submitting = false; // the server has the code and ends the agent itself

  const API = '/api/v1';

  // Said before it is done: whose sign-in goes away. One that has ended is no loss.
  let instead = $state('');
  async function sayWhatGoes() {
    try {
      const { tokens, shared } = await (await fetch(`${API}/claude-tokens`)).json();
      const old = tokens.find((t) => t.id === (shared ? 'host' : replaces));
      if (!old || old.ended) return;
      const name = old.address || (old.id === 'host' ? 'the account that is connected now' : old.label);
      instead = `This replaces ${name} for ${shared ? 'all agents' : 'the agents that use it'}.`;
    } catch {} // then it does not know
  }

  $effect(() => {
    if (autostart) beginOAuthLogin();
  });

  // keepalive: the request goes out although the page is being closed.
  function endAgent(name) {
    if (name) fetch(`${API}/claude-tokens/login-cancel/${name}`, { method: 'POST', keepalive: true }).catch(() => {});
  }
  function leave(cancelled) {
    left = true;
    if (cancelled || !submitting) endAgent(oauthAgentName); // a code that was sent may still be saved
    resetState();
  }
  onMount(() => {
    sayWhatGoes();
    const leavePage = () => {
      const running = oauthMode || oauthBusy;
      leave();
      if (running) oauthError = 'This sign-in ended when you left the page.'; // seen when the browser goes back to it
    };
    window.addEventListener('pagehide', leavePage);
    return () => { window.removeEventListener('pagehide', leavePage); leave(); };
  });

  async function beginOAuthLogin() {
    left = false;
    oauthBusy = true; oauthError = ''; oauthURL = ''; oauthCode = '';
    oauthStatus = 'Starting the sign-in…';
    try {
      const r = await fetch(`${API}/claude-tokens/login-begin`, { method: 'POST' });
      if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
      const d = await r.json();
      if (left) { endAgent(d.name); return; }
      oauthAgentName = d.name;
      oauthMode = true;
      oauthStatus = 'Waiting for the link from Claude…';
      pollForOAuthURL();
    } catch (e) {
      oauthError = e.message || String(e);
      oauthBusy = false;
    }
  }

  let card = $state(null);
  function pollForOAuthURL() {
    let attempts = 0;
    const tick = async () => {
      if (!oauthMode || !oauthAgentName) return;
      attempts++;
      try {
        const r = await fetch(`${API}/claude-tokens/login-url/${oauthAgentName}`);
        if (r.status === 200) {
          const d = await r.json();
          if (left) return;
          oauthURL = d.url;
          oauthStatus = 'Click the link below to authorise, then paste the code that Claude shows you.';
          oauthBusy = false;
          await drawn(); // on a phone the link and the field for the code stand below the screen
          card?.scrollIntoView({ block: matchMedia('(max-width: 719px)').matches ? 'start' : 'nearest' });
          return;
        }
      } catch {}
      if (left) return;
      if (attempts > 60) {
        oauthError = 'Claude gave no link to sign in with. Cancel and try again.';
        oauthBusy = false;
        return;
      }
      oauthPollHandle = setTimeout(tick, 1000);
    };
    tick();
  }

  async function submitOAuthCode() {
    if (!oauthCode.trim()) {
      oauthError = 'Paste the code Claude showed you after authorising.';
      return;
    }
    oauthBusy = true; oauthError = '';
    oauthStatus = 'Connecting…';
    const name = oauthAgentName;
    submitting = true;
    try {
      const r = await fetch(`${API}/claude-tokens/login-submit/${name}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ code: oauthCode.trim(), label: oauthLabel.trim(), replaces: replaces || undefined }),
      });
      if (!r.ok) {
        const why = (await r.text()).trim() || `HTTP ${r.status}`;
        if (r.status === 404 && !left) { resetState(); oauthError = why; return; } // the agent has ended: offer "Try again"
        throw new Error(why);
      }
      const d = await r.json();
      if (left) return;
      resetState();
      oncomplete?.(d.id);
    } catch (e) {
      if (left) { endAgent(name); return; }
      oauthStatus = '';
      oauthError = e.message || String(e);
      oauthBusy = false;
    } finally {
      submitting = false;
    }
  }

  function cancelOAuthLogin() {
    leave(true);
    oncancel?.();
  }

  function resetState() {
    oauthMode = false;
    oauthAgentName = '';
    oauthURL = '';
    oauthCode = '';
    oauthLabel = '';
    oauthBusy = false;
    oauthError = '';
    oauthStatus = '';
    if (oauthPollHandle) { clearTimeout(oauthPollHandle); oauthPollHandle = null; }
  }
</script>

<div class="claude-connect" bind:this={card}>
  {#if !oauthMode && !autostart}
    <header>
      <h4>Connect a Claude account</h4>
    </header>
    <p class="helper">
      Sign in to Claude in your browser, copy the code that Claude shows you, and paste it here.
      Agenity keeps the sign-in for your agents.
    </p>
    {#if oauthError}
      <p class="connect-error" role="alert">⚠ {oauthError}</p>
    {/if}
    <button class="primary" onclick={beginOAuthLogin} disabled={oauthBusy}>
      {oauthBusy ? 'Starting…' : '+ Connect Claude'}
    </button>
  {:else if !oauthMode && oauthError}
    <!-- autostart errored before reaching the URL — show retry. -->
    <header>
      <h4>Connect a Claude account</h4>
    </header>
    <p class="connect-error" role="alert">⚠ {oauthError}</p>
    <button class="primary" onclick={beginOAuthLogin} disabled={oauthBusy}>
      {oauthBusy ? 'Starting…' : 'Try again'}
    </button>
  {:else}
    <header>
      <h4>Connecting Claude account…</h4>
      <button type="button" class="link" onclick={cancelOAuthLogin}>Cancel</button>
    </header>
    {#if instead}
      <p class="instead">{instead}</p>
    {/if}
    {#if oauthStatus}
      <p class="status">{oauthStatus}</p>
    {/if}
    {#if oauthURL}
      <div class="url-block">
        <span class="label">Step 1 — Authorise:</span>
        <a href={oauthURL} target="_blank" rel="noopener">{oauthURL} ↗</a>
      </div>
      <label class="onprem-row">
        <span>Step 2 — Paste the code Claude showed you</span>
        <input type="text" bind:value={oauthCode} placeholder="e.g. abc123#xyz789" autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false" />
      </label>
      <label class="onprem-row">
        <span>Label <em class="optional">(optional)</em></span>
        <input type="text" bind:value={oauthLabel} placeholder="e.g. work / personal" />
      </label>
    {/if}
    {#if oauthError}
      <p class="connect-error" role="alert">⚠ {oauthError}</p>
    {/if}
    <div class="actions">
      {#if oauthURL}
        <button class="primary" onclick={submitOAuthCode} disabled={oauthBusy || !oauthCode.trim()}>
          {oauthBusy ? 'Submitting…' : 'Save + Connect'}
        </button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .claude-connect {
    background: var(--bg-elevated, #1a1a1a);
    border: 1px solid var(--border, #2a2a2a);
    border-radius: 6px;
    padding: 0.8rem 1rem;
    margin: 0.6rem 0;
    display: flex; flex-direction: column; gap: 0.6rem;
  }
  header { display: flex; align-items: center; gap: 0.6rem; }
  h4 { margin: 0; flex: 1; font-size: 0.9rem; color: var(--fg, #f5f5f5); }
  .helper { margin: 0; font-size: 0.82rem; color: var(--fg-muted, #aaa); line-height: 1.5; }
  .instead { margin: 0; font-size: 0.85rem; font-weight: 600; color: var(--fg, #f5f5f5); }
  .status { margin: 0; font-size: 0.85rem; color: var(--accent-2, #87ceeb); font-style: italic; }
  .url-block {
    background: var(--bg, #0a0a0a); border: 1px solid var(--border, #2a2a2a);
    border-radius: 4px; padding: 0.5rem 0.7rem;
    display: flex; flex-direction: column; gap: 0.25rem;
  }
  .url-block .label { font-size: 0.76rem; color: var(--fg-muted, #aaa); }
  .url-block a {
    color: var(--accent-2, #87ceeb); text-decoration: none; word-break: break-all;
    font-size: 0.84rem;
  }
  .url-block a:hover { text-decoration: underline; }
  .onprem-row { display: flex; flex-direction: column; gap: 0.2rem; font-size: 0.78rem; color: var(--fg-muted, #888); }
  .onprem-row input { padding: 0.4rem 0.55rem; border-radius: 4px; border: 1px solid var(--border, #2a2a2a); background: var(--bg, #0a0a0a); color: var(--fg, #f5f5f5); font: inherit; }
  .optional { color: var(--fg-muted, #888); font-style: italic; font-size: 0.72rem; font-weight: 400; }
  .primary {
    background: var(--accent-2, #87ceeb); border: 0; color: var(--bg-elevated, #0a0a0a);
    padding: 0.45rem 0.95rem; border-radius: 4px; cursor: pointer; font-weight: 600; font: inherit;
  }
  .primary:disabled { background: var(--border, #2a2a2a); color: var(--fg-muted, #888); cursor: not-allowed; }
  .link {
    background: transparent; border: 0; color: var(--accent-2, #87ceeb);
    cursor: pointer; font: inherit; font-size: 0.78rem; padding: 0; text-decoration: underline;
  }
  .link:hover { color: var(--fg, #fff); }
  .connect-error {
    margin: 0; padding: 0.45rem 0.7rem;
    background: color-mix(in srgb, var(--danger, #e74c3c) 10%, transparent); border: 1px solid color-mix(in srgb, var(--danger, #e74c3c) 35%, transparent);
    border-radius: 4px; color: var(--danger, #e74c3c); font-size: 0.82rem;
  }
  .actions { display: flex; gap: 0.4rem; justify-content: flex-end; }
</style>
