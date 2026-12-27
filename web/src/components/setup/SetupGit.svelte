<!--
  SetupGit: the Git accounts, and a way to add one. An account is a person on a Git server, not
  a project: two on the same server stand side by side. The one that is ticked is offered first
  for a new project.

  Props:
    onchange()   an account came, went or is offered first now
-->
<script>
  import { tick } from 'svelte';
  import Entry from './Entry.svelte';
  import GitAccountForm from './GitAccountForm.svelte';
  import { ask } from '../../lib/setup.js';
  import { EMBEDDED, hostOf } from '../../lib/git.js';
  import './setup.css';

  let { onchange = () => {} } = $props();

  const KINDS = [
    { kind: 'github', name: 'GitHub', about: 'github.com' },
    { kind: 'gitlab', name: 'GitLab', about: 'gitlab.com or your own' },
    { kind: 'gitea', name: 'Gitea', about: 'your own server' },
    { kind: 'bitbucket', name: 'Bitbucket', about: 'bitbucket.org' },
  ];
  const named = (kind) => KINDS.find((k) => k.kind === kind)?.name ?? kind;

  let git = $state(null);
  let error = $state('');
  let news = $state('');
  async function load() {
    error = '';
    try {
      git = (await ask('/setup')).git;
      if (!git.accounts.length && !what) what = brought();
    } catch (e) { error = e?.message || String(e); }
  }
  $effect(() => { load(); });

  let open = $state(false);
  let what = $state(null); // { kind, address, signIn } of the account to connect
  // The server that the installation brings is chosen already, until there is an account on it.
  const brought = () => {
    const s = git.servers.find((s) => !git.accounts.some((a) => hostOf(a.address) === hostOf(s.address)));
    return s ? of(s) : null;
  };
  const of = (s) => ({ kind: s.kind, address: s.address, signIn: s.sign_in });
  const adding = $derived(open || (!!git && !git.accounts.length));
  let adder = $state(null);

  async function changed(words) {
    open = false;
    what = null;
    news = words;
    await load();
    onchange();
    await tick();
    adder?.focus();
  }
  async function first(id) {
    error = '';
    try {
      git = (await ask('/setup', 'PUT', { git_account: id })).git;
      onchange();
    } catch (e) {
      error = e?.message || String(e);
      git = { ...git }; // the tick goes back
    }
  }
  const remove = (a) => async () => {
    await ask(`/git-providers/?id=${encodeURIComponent(a.id)}`, 'DELETE');
    await changed(`${a.name} is removed. What your agents have pushed stays on the server.`);
  };
</script>

<div class="setup" data-testid="setup-git">
  {#if error}
    <p class="bad" role="alert">{error} <button class="link" type="button" onclick={load}>Try again</button></p>
  {:else if !git}
    <p role="status">Loading…</p>
  {/if}

  {#if git?.accounts.length}
    <ul class="entries" aria-label="Connected Git accounts">
      {#each git.accounts as a (a.id)}
        <Entry name={a.name} about={a.id === EMBEDDED ? '' : `${named(a.kind)}${a.name.includes(hostOf(a.address)) ? '' : ` at ${hostOf(a.address)}`}`} installation={a.installation} remove={remove(a)}>
          {#if git.accounts.length > 1}
            <label class="tick"><input type="radio" name="first-git-account" checked={git.default === a.id} onchange={() => first(a.id)} aria-label={`New projects on ${a.name}`} /> for new projects</label>
          {/if}
          {#if !a.installation}
            <button class="link" type="button" aria-label={`New token for ${a.name}`} onclick={() => { open = true; news = ''; what = { kind: a.kind, address: a.address }; }}>New token</button>
          {/if}
        </Entry>
      {/each}
    </ul>
  {/if}
  <p role="status" hidden={!news}>{news}</p>

  {#if git?.accounts.length}
    <p><button bind:this={adder} class="link" type="button" aria-expanded={adding} onclick={() => { open = !open; what = open ? brought() : null; news = ''; }}>{adding ? 'Close' : 'Add a Git account'}</button></p>
  {/if}
  {#if git && adding}
    <div class="choices" role="group" aria-label="Where is your Git account?">
      {#each git.servers as s (s.id)}
        <button class="choice" type="button" aria-pressed={!!what && what.address === s.address} onclick={() => (what = of(s))}>{s.name} <small>from your installation</small></button>
      {/each}
      {#each KINDS as k (k.kind)}
        <button class="choice" type="button" aria-pressed={what?.kind === k.kind && !what.address} onclick={() => (what = { kind: k.kind, address: '' })}>{k.name} <small>{k.about}</small></button>
      {/each}
    </div>
    {#if what}
      {#key what}
        <GitAccountForm kind={what.kind} address={what.address} signIn={what.signIn} onconnected={(a) => (a.left ? load().then(onchange) : changed(`${a.name} is connected.`))} />
      {/key}
    {/if}
  {/if}
</div>
