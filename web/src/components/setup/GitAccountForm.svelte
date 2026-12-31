<!--
  GitAccountForm: connects one account of a Git server, with a token, or where the installation
  is known there with a sign-in at the server (lib/git.js). The daemon asks the server who it is
  before it keeps anything (POST /api/v1/git-providers): the same person again gets the new
  token, another person is one more account.

  Props:
    kind               github, gitlab, gitea or bitbucket
    address            of the server, where it is known already
    signIn             the id of the server where a person can sign in instead, else ''
    onconnected(a)     { id, login, name } of the account; left: the form was gone by then
    oncancel           given where there is something to go back to
-->
<script>
  import { onDestroy, untrack } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import { hostOf, signInAt } from '../../lib/git.js';
  import './setup.css';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import w from '../../words/setup.js';

  let { kind, address = '', signIn = '', onconnected = () => {}, oncancel = null } = $props();

  const g = w.git;
  const HOME = { github: 'https://github.com', gitlab: 'https://gitlab.com', bitbucket: 'https://bitbucket.org', gitea: '' };
  // Where a person makes a token, with all that agents use ticked already: the code, tasks,
  // pull requests and builds, and new projects. Not among them is what destroys something, such
  // as delete_repo. It has no end, because agents would stop on the day that it has one (#265).
  const PAGES = {
    github: '/settings/tokens/new?scopes=repo,workflow,read:org,write:org,project,write:packages,read:packages,delete:packages,user:email,read:user,gist,notifications,admin:repo_hook,write:gpg_key,read:gpg_key&expiration=none&description=agenity',
    gitlab: '/-/user_settings/personal_access_tokens?name=agenity&scopes=api,write_repository',
    bitbucket: '/account/settings/app-passwords/',
    gitea: '/user/settings/applications',
  };

  let there = $state(untrack(() => !!signIn)); // else with a token
  let server = $state(untrack(() => address));
  let token = $state('');
  let busy = $state(false);
  let left = false;
  onDestroy(() => { left = true; });
  let error = $state('');

  const page = $derived.by(() => {
    const at = (server.trim() || HOME[kind]).replace(/\/+$/, '');
    return /^https?:\/\/[^/]+/.test(at) ? at + PAGES[kind] : '';
  });

  async function connect(event) {
    event.preventDefault();
    if (busy) return;
    if (there) {
      busy = true;
      error = '';
      try { await signInAt(signIn); } catch (e) { error = e?.message || String(e); busy = false; }
      return;
    }
    const at = server.trim() || HOME[kind];
    error = !at ? g.noServer : '';
    if (error) return;
    busy = true;
    try {
      const { id, login, name } = await ask('/git-providers', 'POST', { kind, repo_url: at, display_name: at, token: token.trim() });
      onconnected({ id, login, name: name || hostOf(at), left });
    } catch (e) {
      error = e?.message || String(e);
    } finally {
      busy = false;
    }
  }
</script>

<!-- Who comes back with the button of the browser finds the page as it was left. -->
<svelte:window onpageshow={(e) => { if (e.persisted) busy = false; }} />

<form class="setup form git-account" onsubmit={connect}>
  <h3>{g.title(g.kinds[kind][0], address && (there || !g.servers[kind]) ? hostOf(address) : '')}</h3>
  {#if signIn}
    <div class="choices" role="group" aria-label={g.how}>
      <button class="choice" type="button" aria-pressed={there} disabled={busy} onclick={() => { there = true; error = ''; }}>{g.there[0]} <small>{g.there[1]}</small></button>
      <button class="choice" type="button" aria-pressed={!there} disabled={busy} onclick={() => { there = false; error = ''; }}>{g.token[0]} <small>{g.token[1]}</small></button>
    </div>
  {/if}
  {#if there}
    <p>{g.opens(hostOf(address))}</p>
  {:else}
    {#if g.servers[kind]}
      <Field label={g.servers[kind]}><input type="text" inputmode="url" bind:value={server} placeholder={HOME[kind] || 'https://gitea.example.com'} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
    {/if}
    <p>
      {#if page}<a href={page} target="_blank" rel="noopener noreferrer">{g.makeOn(hostOf(page))}</a>{:else}{g.makeThere}{/if}
      {g.paste} {g.ticks[kind]}
    </p>
    <Field label={g.tokenLabel}><input type="password" bind:value={token} placeholder={g.pasteToken} autocomplete="off" /></Field>
  {/if}
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  <div class="buttons">
    {#if there}
      <Button full {busy} type="submit">{busy ? g.opening(hostOf(address)) : w.connect}</Button>
    {:else}
      <Button full {busy} disabled={!token.trim()} type="submit">{busy ? w.asking : g.save}</Button>
    {/if}
    {#if oncancel}<Button quiet onclick={() => oncancel()}>{w.cancel}</Button>{/if}
  </div>
</form>
