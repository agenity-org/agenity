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
  import { EMBEDDED, hostOf, howItWas, signInAt } from '../../lib/git.js';
  import './setup.css';
  import Button from '../../parts/Button.svelte';
  import Waiting from '../../parts/Waiting.svelte';

  let { onchange = () => {} } = $props();

  const KINDS = [
    { kind: 'github', name: 'GitHub', about: 'github.com or your company\'s own' },
    { kind: 'gitlab', name: 'GitLab', about: 'gitlab.com or your own' },
    { kind: 'gitea', name: 'Gitea', about: 'your own server' },
    { kind: 'bitbucket', name: 'Bitbucket', about: 'bitbucket.org' },
  ];
  const named = (kind) => KINDS.find((k) => k.kind === kind)?.name ?? kind;

  let git = $state(null);
  let error = $state('');
  const back = howItWas(); // from a sign-in at a Git server
  let news = $state(back?.good ? back.words : '');
  let trouble = $state(back && !back.good ? back.words : '');
  async function load() {
    error = '';
    try {
      git = (await ask('/setup')).git;
      if (!what && (trouble || !git.accounts.length)) what = brought();
      if (trouble && what) open = true;
    } catch (e) { error = e?.message || String(e); }
  }
  let words = $state(null);
  $effect(() => { load().then(tick).then(() => { if (back) words?.focus(); }); }); // it can be far down in the settings

  let open = $state(false);
  let what = $state(null); // { kind, address, signIn } of the account to connect
  // The server that the installation brings is chosen already, until there is an account on it.
  const brought = () => {
    const s = git.servers.find((s) => !git.accounts.some((a) => hostOf(a.address) === hostOf(s.address)));
    return s ? of(s) : null;
  };
  const of = (s) => ({ kind: s.kind, address: s.address, signIn: s.sign_in ? s.id : '' });
  // Where the person of an account signs in again, for an account that began so.
  const door = (a) => a.sign_in && git.servers.find((s) => s.sign_in && s.kind === a.kind && hostOf(s.address) === hostOf(a.address));
  async function again(server) {
    news = trouble = '';
    try { await signInAt(server.id); } catch (e) { trouble = e?.message || String(e); }
  }
  const adding = $derived(open || (!!git && !git.accounts.length));
  let adder = $state(null);

  async function changed(words) {
    open = false;
    what = null;
    trouble = '';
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
    <p class="bad" role="alert">{error} <Button quiet onclick={load}>Try again</Button></p>
  {:else if !git}
    <Waiting what="your Git accounts" rows={2} />
  {/if}

  {#if git?.accounts.length}
    <ul class="entries" aria-label="Connected Git accounts">
      {#each git.accounts as a (a.id)}
        <Entry name={a.name} about={a.id === EMBEDDED ? '' : `${named(a.kind)}${a.name.includes(hostOf(a.address)) ? '' : ` at ${hostOf(a.address)}`}`} says={a.trouble ? 'Does not run' : a.ended ? 'Sign-in ended' : ''} lines={a.trouble ? [a.trouble] : []} wrong={!!a.trouble || a.ended} installation={a.installation} remove={remove(a)}>
          {#if git.accounts.length > 1}
            <label class="tick"><input type="radio" name="first-git-account" checked={git.default === a.id} onchange={() => first(a.id)} aria-label={`New projects on ${a.name}`} /> for new projects</label>
          {/if}
          {#if door(a)}
            <Button quiet aria-label={`Sign in again for ${a.name}`} onclick={() => again(door(a))}>Sign in again</Button>
          {:else if !a.installation}
            <Button quiet aria-label={`New token for ${a.name}`} onclick={() => { open = true; news = ''; what = { kind: a.kind, address: a.address }; }}>New token</Button>
          {/if}
        </Entry>
      {/each}
    </ul>
  {/if}
  <div class="told" bind:this={words} tabindex="-1">
    <p role="status" hidden={!news}>{news}</p>
    {#if trouble}<p class="bad" role="alert">{trouble}</p>{/if}
  </div>

  {#if git?.accounts.length}
    <p><Button bind:element={adder} quiet aria-expanded={adding} onclick={() => { open = !open; what = open ? brought() : null; news = ''; }}>{adding ? 'Close' : 'Add a Git account'}</Button></p>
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

<style>
  .told:has(p:not([hidden])) { margin-block: var(--s2) var(--s4); } /* the ring of the keyboard lies around it, and not over the button below */
</style>
