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
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import WidgetTerminal from '../v08/widgets/WidgetTerminal.svelte';
  import { signInOf } from '../../lib/signIn.js';
  import { w } from '../../words/index.js';

  let { kind = 'claude-oauth', account = '', there = false, oncomplete, oncancel } = $props();
  const by = $derived(signInOf(kind)), b = w.begin.signIn;

  const API = '/api/v1';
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
      if (!left) wrong = b.fails(e.message || e);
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
    if (!is.signed_in) { wrong = b.nobody; return; }
    if (!account && name.trim()) await ask(`/claude-accounts/${it.account}`, 'PATCH', { name }).catch(() => {}); // then it has the address
    done = true;
    oncomplete?.(it.account);
  }

  onMount(() => {
    if (account) ask('/claude-accounts').then((all) => { known = all.accounts?.find((a) => a.id === account) ?? null; }, () => {});
    begin();
    const leavePage = () => {
      if (!running) return;
      leave();
      over = true;
      wrong = b.left; // seen when the browser goes back to it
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
<Sheet title={b.title(by.maker, !!account, there)} fixed closedby="none" class="claude-connect" style="width: min(46rem, 100%)" onclose={closed}>
  {#if whose}<p class="whose">{b.same(whose)}</p>{/if}
  <p class="how">{b.how(by.program, by.how, by.first, there)}</p>
  <div class="window">
    {#if login}
      <WidgetTerminal bind:this={terminal} selectedAgent={by.command} at={`claude-logins/${login.id}`}
        sessions={[{ name: by.command, id: login.id, live: !over }]} />
    {:else if !wrong}
      <p class="wait" role="status">{b.starting(by.program)}</p>
    {/if}
  </div>
  {#if wrong}<p class="bad" role="alert">{wrong}</p>{/if}
  {#if !account}<Field label={b.name}><input type="text" bind:value={name} placeholder={b.example} autocomplete="off" /></Field>{/if}
  {#snippet actions()}
    {#if wrong}<Button full onclick={begin}>{w.parts.tryAgain}</Button>
    {:else if by.brings}<Button full onclick={() => terminal?.paste()} disabled={!login}>{b.paste}</Button>{/if}
    <Button onclick={closed}>{w.parts.cancel}</Button>
  {/snippet}
</Sheet>

<style>
  .whose { margin-bottom: var(--s1); font-weight: var(--w-strong); overflow-wrap: anywhere; }
  .how { margin-bottom: var(--s3); color: var(--soft); font-size: var(--small); }
  .window { height: 20.5rem; min-height: 9rem; margin-bottom: var(--s3); border: var(--size-stroke) solid var(--ink); overflow: hidden; }
  .wait { padding: var(--s3); color: var(--soft); }
  .bad { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); }
</style>
