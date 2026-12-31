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

  let { kind, address = '', signIn = '', onconnected = () => {}, oncancel = null } = $props();

  const NAMES = { github: 'GitHub', gitlab: 'GitLab', gitea: 'Gitea', bitbucket: 'Bitbucket' };
  const HOME = { github: 'https://github.com', gitlab: 'https://gitlab.com', bitbucket: 'https://bitbucket.org', gitea: '' };
  const SERVER = {
    github: { label: 'Address of your server, if it is not github.com', placeholder: 'https://github.com' },
    gitea: { label: 'Address of your server', placeholder: 'https://gitea.example.com' },
    gitlab: { label: 'Address of your server, if it is not gitlab.com', placeholder: 'https://gitlab.com' },
  };
  // Where a person makes a token, with all that agents use ticked already: the code, tasks,
  // pull requests and builds, and new projects. Not among them is what destroys something, such
  // as delete_repo. It has no end, because agents would stop on the day that it has one (#265).
  const PAGES = {
    github: ['/settings/tokens/new?scopes=repo,workflow,read:org,write:org,project,write:packages,read:packages,delete:packages,user:email,read:user,gist,notifications,admin:repo_hook,write:gpg_key,read:gpg_key&expiration=none&description=agenity',
      'What your agents use is ticked there already, private repositories too. Take away what you do not want.'],
    gitlab: ['/-/user_settings/personal_access_tokens?name=agenity&scopes=api,write_repository', 'What your agents use is ticked there already: api and write_repository.'],
    bitbucket: ['/account/settings/app-passwords/', 'Tick there: Account read, Workspace read, Repositories read, write and admin, Pull requests read and write. Then paste your user name, a colon and the password here.'],
    gitea: ['/user/settings/applications', 'Choose “Read and write” there for issue, repository and user, and “Read” for organization. New projects need the one for user.'],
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
    return /^https?:\/\/[^/]+/.test(at) ? at + PAGES[kind][0] : '';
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
    error = !at ? 'Type the address of your server first.' : '';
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
  <h3>Connect {NAMES[kind]}{address && (there || !SERVER[kind]) ? ` at ${hostOf(address)}` : ''}</h3>
  {#if signIn}
    <div class="choices" role="group" aria-label="How do you connect?">
      <button class="choice" type="button" aria-pressed={there} disabled={busy} onclick={() => { there = true; error = ''; }}>Sign in there <small>nothing to copy</small></button>
      <button class="choice" type="button" aria-pressed={!there} disabled={busy} onclick={() => { there = false; error = ''; }}>With a token <small>that you make there</small></button>
    </div>
  {/if}
  {#if there}
    <p>{hostOf(address)} opens and asks whether Agenity may work with your account. When you agree, you are back here, and your account is connected.</p>
  {:else}
    {#if SERVER[kind]}
      <Field label={SERVER[kind].label}><input type="text" inputmode="url" bind:value={server} placeholder={SERVER[kind].placeholder} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
    {/if}
    <p>
      {#if page}<a href={page} target="_blank" rel="noopener noreferrer">Make a token on {hostOf(page)}</a>{:else}Make a token on your server, under Settings, Applications{/if}
      and paste it here. {PAGES[kind][1]}
    </p>
    <Field label="Token"><input type="password" bind:value={token} placeholder="paste here" autocomplete="off" /></Field>
  {/if}
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  <div class="buttons">
    {#if there}
      <Button full {busy} type="submit">{busy ? `Opening ${hostOf(address)}…` : 'Connect'}</Button>
    {:else}
      <Button full {busy} disabled={!token.trim()} type="submit">{busy ? 'Asking the server…' : 'Save + Connect'}</Button>
    {/if}
    {#if oncancel}<Button quiet onclick={() => oncancel()}>Cancel</Button>{/if}
  </div>
</form>
