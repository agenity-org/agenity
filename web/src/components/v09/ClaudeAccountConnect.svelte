<!--
  ClaudeAccountConnect: the window in which a person signs in to a subscription: the terminal
  of its maker's own command, as `claude auth login`, and nothing else. What they type goes to
  that program. Agenity keeps no copy of the sign-in (docs/adr/0005).

  It closes when the command ends. When nobody is signed in then, its last screen stays,
  with one sentence and a way to try again. Leaving in any way (Cancel, the wizard, the
  page) ends the command; the daemon ends it too, after a while.

  Props:
    kind            whose subscription, a key of SIGN_INS
    account         the account that gets a new sign-in, '' for a new one
    there           it is signed in to in the cluster of this installation, in a small container
    oncomplete(id)  somebody is signed in to it
    oncancel()      the person closed the window
-->
<script>
  import { onMount } from 'svelte';
  import WidgetTerminal from '../v08/widgets/WidgetTerminal.svelte';
  import { signInOf } from '../../lib/signIn.js';

  let { kind = 'claude-oauth', account = '', there = false, oncomplete, oncancel } = $props();
  const by = $derived(signInOf(kind));

  const API = '/api/v1';
  let dialog = $state(null);
  let terminal = $state(null);
  let login = $state(null); // the window as the daemon has it: its id and its account
  let over = $state(false); // the command has ended
  let wrong = $state('');
  let name = $state('');
  let known = $state(null); // the account, when it is an earlier one
  let running = ''; // no $state: while a component goes away Svelte hands out the value from before
  let left = false; // the person went away
  let done = false; // somebody is signed in
  let timer = null;

  const whose = $derived(known ? known.label + (known.email && known.email !== known.label ? ` (${known.email})` : '') : '');

  async function ask(path, method = 'GET', body) {
    const r = await fetch(`${API}${path}`, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
    const answer = await r.json().catch(() => ({}));
    if (!r.ok) throw Object.assign(new Error(answer.error || `HTTP ${r.status}`), { code: r.status });
    return answer;
  }

  // keepalive: the request goes out although the page is being closed.
  function end(id) {
    if (id) fetch(`${API}/claude-logins/${id}`, { method: 'DELETE', keepalive: true }).catch(() => {});
  }
  function leave() {
    left = true;
    clearTimeout(timer);
    end(running);
    running = '';
  }

  async function begin() {
    left = over = false; wrong = ''; login = null;
    try {
      const it = await ask('/claude-logins', 'POST', { kind, account, ...(there && { there }) });
      if (left) { end(it.id); return; }
      running = it.id;
      login = it;
      look(it);
    } catch (e) {
      if (!left) wrong = `The sign-in does not start: ${e.message || e}`;
    }
  }

  // Asks every second whether the command has ended.
  async function look(it) {
    let is = null;
    try {
      is = await ask(`/claude-logins/${it.id}`);
    } catch (e) {
      if (e.code === 404) is = { over: true }; // the daemon was started again
    }
    if (running !== it.id) return;
    if (!is?.over) { timer = setTimeout(() => look(it), 1000); return; }
    running = '';
    over = true;
    if (!is.signed_in) { wrong = 'Nobody is signed in. The window says why.'; return; }
    if (!account && name.trim()) await ask(`/claude-accounts/${it.account}`, 'PATCH', { name }).catch(() => {}); // then it has the address
    done = true;
    dialog?.close(); // the keyboard goes back to where it was
    oncomplete?.(it.account);
  }

  onMount(() => {
    dialog.showModal();
    if (account) ask('/claude-accounts').then((all) => { known = all.accounts?.find((a) => a.id === account) ?? null; }, () => {});
    begin();
    const leavePage = () => {
      if (!running) return;
      leave();
      over = true;
      wrong = 'This sign-in ended when you left the page.'; // seen when the browser goes back to it
    };
    window.addEventListener('pagehide', leavePage);
    return () => { window.removeEventListener('pagehide', leavePage); leave(); };
  });

  function closed() {
    if (done) return;
    leave();
    oncancel?.();
  }
</script>

<!-- Esc is a key of the program in the terminal, and closes nothing. -->
<dialog
  class="claude-connect"
  bind:this={dialog}
  aria-labelledby="claude-connect-title"
  closedby="none"
  oncancel={(e) => e.preventDefault()}
  onclose={closed}
  onkeydown={(e) => e.stopPropagation()}
  onclick={(e) => e.stopPropagation()}
>
  <header>
    <h4 id="claude-connect-title">Sign in to {by.maker}{there ? ' in your cluster' : account ? ' again' : ''}</h4>
    <button type="button" class="link" onclick={() => dialog.close()}>{over || wrong ? 'Close' : 'Cancel'}</button>
  </header>
  {#if whose}<p class="whose">Sign in to the same account: {whose}</p>{/if}
  <p class="helper">
    This is {by.program} itself. {by.how} Agenity keeps no copy of your sign-in.
    {#if by.first}{by.first}{/if}
    {#if there}This window runs in a small container of your cluster and opens in a moment. The first time that can take some minutes.{/if}
  </p>
  <div class="window">
    {#if login}
      <WidgetTerminal bind:this={terminal} selectedAgent={by.command} at={`claude-logins/${login.id}`}
        sessions={[{ name: by.command, id: login.id, live: !over }]} />
    {:else if !wrong}
      <p class="helper wait" role="status">Starting {by.program}…</p>
    {/if}
  </div>
  {#if wrong}
    <p class="connect-error" role="alert">⚠ {wrong}</p>
  {/if}
  <div class="below">
    {#if !account}
      <label><span>Name <em>(optional)</em></span>
        <input type="text" bind:value={name} placeholder="for example Work" autocomplete="off" />
      </label>
    {/if}
    {#if wrong}
      <button type="button" class="primary" onclick={begin}>Try again</button>
    {:else if by.brings}
      <button type="button" class="primary" onclick={() => terminal?.paste()} disabled={!login}>Paste the code</button>
    {/if}
  </div>
</dialog>

<style>
  dialog {
    margin: auto; width: min(46rem, calc(100vw - 1rem)); max-width: none; max-height: calc(100dvh - 1rem); box-sizing: border-box;
    padding: 0.8rem 1rem; overflow-y: auto; text-align: left; font-weight: 400;
    background: var(--bg-elevated, #1a1a1a); color: var(--fg, #f5f5f5);
    border: 1px solid var(--border, #2a2a2a); border-radius: 8px;
  }
  dialog[open] { display: flex; flex-direction: column; gap: 0.6rem; }
  dialog::backdrop { background: rgb(0 0 0 / 0.55); }
  header { display: flex; align-items: center; gap: 0.6rem; }
  h4 { margin: 0; flex: 1; font-size: 0.95rem; color: var(--fg, #f5f5f5); }
  .helper { margin: 0; font-size: 0.82rem; color: var(--fg-muted, #aaa); line-height: 1.5; }
  .whose { margin: 0; font-size: 0.85rem; font-weight: 600; overflow-wrap: anywhere; }
  .window { height: 19rem; min-height: 9rem; flex: 0 1 auto; border: 1px solid var(--border, #2a2a2a); border-radius: 4px; overflow: hidden; }
  .wait { padding: 0.6rem 0.7rem; }
  .below { display: flex; flex-wrap: wrap; align-items: end; justify-content: space-between; gap: 0.6rem; }
  label { display: flex; flex-direction: column; gap: 0.2rem; flex: 0 1 16rem; font-size: 0.78rem; color: var(--fg-muted, #aaa); }
  input { padding: 0.4rem 0.55rem; border-radius: 4px; border: 1px solid var(--border, #2a2a2a); background: var(--bg, #0a0a0a); color: var(--fg, #f5f5f5); font: inherit; }
  .primary {
    margin-left: auto; background: var(--accent-2, #87ceeb); border: 0; color: var(--bg-elevated, #0a0a0a);
    padding: 0.45rem 0.95rem; border-radius: 4px; cursor: pointer; font: inherit; font-size: 0.86rem; font-weight: 600;
  }
  .primary:disabled { background: var(--border, #2a2a2a); color: var(--fg-muted, #888); cursor: not-allowed; }
  .link {
    background: transparent; border: 0; color: var(--accent-2, #87ceeb);
    cursor: pointer; font: inherit; font-size: 0.82rem; padding: 0; text-decoration: underline;
  }
  .link:hover { color: var(--fg, #fff); }
  .connect-error {
    margin: 0; padding: 0.45rem 0.7rem;
    background: color-mix(in srgb, var(--danger, #e74c3c) 10%, transparent); border: 1px solid color-mix(in srgb, var(--danger, #e74c3c) 35%, transparent);
    border-radius: 4px; color: var(--danger, #e74c3c); font-size: 0.82rem;
  }
</style>
