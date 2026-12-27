<!--
  GitAccountForm: connects one account of a Git server with a token. The daemon asks the server
  who it is before it keeps anything (POST /api/v1/git-providers): the same person again gets
  the new token, another person is one more account.

  Props:
    kind               github, gitlab, gitea or bitbucket
    address            of the server, where it is known already
    signIn             the installation has a client there, for a sign-in instead of a token.
                       Its place is here; the way itself is not built
    onconnected(a)     { id, login, name } of the account; left: the form was gone by then
    oncancel           given where there is something to go back to
-->
<script>
  import { onDestroy, untrack } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import { hostOf } from '../../lib/git.js';
  import './setup.css';

  let { kind, address = '', signIn = false, onconnected = () => {}, oncancel = null } = $props();

  const NAMES = { github: 'GitHub', gitlab: 'GitLab', gitea: 'Gitea', bitbucket: 'Bitbucket' };
  const HOME = { github: 'https://github.com', gitlab: 'https://gitlab.com', bitbucket: 'https://bitbucket.org', gitea: '' };
  const SERVER = {
    gitea: { label: 'Address of your server', placeholder: 'https://gitea.example.com' },
    gitlab: { label: 'Address of your server, if it is not gitlab.com', placeholder: 'https://gitlab.com' },
  };
  // Where a person makes a token, with all that agents use ticked already: the code, tasks,
  // pull requests and builds, and new projects. Not among them is what destroys something, such
  // as delete_repo. It has no end, because agents would stop on the day that it has one (#265).
  const PAGES = {
    github: ['/settings/tokens/new?scopes=repo,workflow,read:org,write:org,project,write:packages,read:packages,delete:packages,user:email,read:user,gist,notifications,admin:repo_hook,write:gpg_key,read:gpg_key&expiration=none&description=agenity',
      'What your agents use is ticked there already. Take away what you do not want.'],
    gitlab: ['/-/user_settings/personal_access_tokens?name=agenity&scopes=api,write_repository', 'What your agents use is ticked there already: api and write_repository.'],
    bitbucket: ['/account/settings/app-passwords/', 'Tick there: Account read, Workspace read, Repositories read, write and admin, Pull requests read and write. Then paste your user name, a colon and the password here.'],
    gitea: ['/user/settings/applications', 'Choose “Read and write” there for issue, repository and user, and “Read” for organization. New projects need the one for user.'],
  };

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

<form class="setup form git-account" onsubmit={connect}>
  <h3>Connect {NAMES[kind]}{address && !SERVER[kind] ? ` at ${hostOf(address)}` : ''}</h3>
  {#if signIn}
    <div class="choices" role="group" aria-label="How do you connect?">
      <button class="choice" type="button" aria-pressed="true">With a token</button>
      <button class="choice" type="button" disabled>Sign in there <small>not in this version yet</small></button>
    </div>
  {/if}
  {#if SERVER[kind]}
    <label class="field">{SERVER[kind].label}
      <input type="text" inputmode="url" bind:value={server} placeholder={SERVER[kind].placeholder} autocomplete="off" autocapitalize="off" spellcheck="false" />
    </label>
  {/if}
  <p>
    {#if page}<a class="link" href={page} target="_blank" rel="noopener noreferrer">Make a token on {hostOf(page)}</a>{:else}Make a token on your server, under Settings, Applications{/if}
    and paste it here. {PAGES[kind][1]}
  </p>
  <label class="field">Token <input type="password" bind:value={token} placeholder="paste here" autocomplete="off" /></label>
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  <div class="buttons">
    <button class="main" disabled={busy || !token.trim()}>{busy ? 'Asking the server…' : 'Save + Connect'}</button>
    {#if oncancel}<button class="link" type="button" onclick={() => oncancel()}>Cancel</button>{/if}
  </div>
</form>
