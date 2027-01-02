<!--
  GitAccountForm: connects one account of a Git server, with a token, or where the installation
  is known there with a sign-in at the server (lib/git.js). Where the service has Apps, Agenity makes one of its own
  for the account, and the person copies nothing (docs/adr/0053). The daemon asks the server who it is
  before it keeps anything (POST /api/v1/git-providers): the same person again gets the new
  token, another person is one more account.

  Props:
    service            what the Git service says of itself: one of git.services of GET /api/v1/setup
    address            of the server, where it is known already
    owner              the organization there that is connected again
    token              it is a new one for an account that has one
    signIn             the id of the server where a person can sign in instead, else ''
    onconnected(a)     { id, login, name } of the account; left: the form was gone by then
    onstale()          the service is another one by now: what it says is asked again, and then stands here
    oncancel           given where there is something to go back to
-->
<script>
  import { onDestroy, untrack } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import { appAt, hostOf, signInAt } from '../../lib/git.js';
  import './setup.css';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import w from '../../words/setup.js';
  import its from '../../words/connectors.js';

  let { service, beside = false, address = '', signIn = '', owner = '', token: withToken = false, onconnected = () => {}, onstale = () => {}, oncancel = null } = $props();

  const g = w.git;
  const usual = $derived(service.address ?? ''); // of the server that it is when the person types none

  let way = $state(untrack(() => (withToken ? 'token' : service.app ? 'app' : signIn ? 'there' : 'token')));
  const there = $derived(way === 'there');
  let organization = $state(untrack(() => owner));
  let ofMine = $state(untrack(() => !owner)); // the person's own account, else an organization
  let server = $state(untrack(() => address));
  let token = $state('');
  let busy = $state(false);
  let left = false;
  onDestroy(() => { left = true; });
  let error = $state('');

  const page = $derived.by(() => {
    const at = (server.trim() || usual).replace(/\/+$/, '');
    return service.page && /^https?:\/\/[^/]+/.test(at) ? at + service.page : '';
  });

  async function connect(event) {
    event.preventDefault();
    if (busy) return;
    if (way === 'app') {
      if (!ofMine && !organization.trim()) { error = g.app.noOrganization; return; }
      busy = true;
      error = '';
      try { await appAt(service.kind, server.trim(), ofMine ? '' : organization.trim()); } catch (e) { error = e?.message || String(e); busy = false; }
      return;
    }
    if (there) {
      busy = true;
      error = '';
      try { await signInAt(signIn); } catch (e) { error = e?.message || String(e); busy = false; }
      return;
    }
    const at = server.trim() || usual;
    error = !at ? g.noServer : '';
    if (error) return;
    busy = true;
    try {
      const { id, login, name } = await ask('/git-providers', 'POST', { kind: service.kind, repo_url: at, display_name: at, token: token.trim(), stands: service.stands });
      onconnected({ id, login, name: name || hostOf(at), left });
    } catch (e) {
      error = e?.message || String(e);
      if (e?.status === 409) onstale();
    } finally {
      busy = false;
    }
  }
</script>

<!-- Who comes back with the button of the browser finds the page as it was left. -->
<svelte:window onpageshow={(e) => { if (e.persisted) busy = false; }} />

{#snippet goes()}{#if service.goes}<p class="soft" data-testid="account-goes">{service.program} {its.account.goes(service.goes)}</p>{/if}{/snippet}
{#snippet itsServer()}
  <Field label={g.address(hostOf(usual))}><input type="text" inputmode="url" bind:value={server} placeholder={usual || 'https://git.example.com'} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
{/snippet}

<form class="setup form git-account" onsubmit={connect}>
  <h3>{g.title(service.name, address && (there || !service.others) ? hostOf(address) : '')}</h3>
  {#if signIn || service.app}
    <div class="choices" role="group" aria-label={g.how}>
      {#each [service.app && ['app', g.app.way], signIn && ['there', g.there], ['token', g.token]].filter(Boolean) as [one, [name, about]] (one)}
        <button class="choice" type="button" aria-pressed={way === one} disabled={busy} onclick={() => { way = one; error = ''; }}>{name} <small>{about}</small></button>
      {/each}
    </div>
  {/if}
  {#if way === 'app'}
    <ol>{#each g.app.steps(hostOf(server.trim() || usual)) as step (step)}<li>{step}</li>{/each}</ol>
    <fieldset>
      <legend>{g.app.whose}</legend>
      <label class="tick"><input type="radio" name="whose" checked={ofMine} onchange={() => { ofMine = true; error = ''; }} /> {g.app.mine}</label>
      <label class="tick"><input type="radio" name="whose" checked={!ofMine} onchange={() => (ofMine = false)} /> {g.app.organization}</label>
    </fieldset>
    {#if !ofMine}<Field label={g.app.organizationName} why={g.app.organizationWhy(service.name)}><input type="text" bind:value={organization} placeholder="acme" autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>{/if}
    {@render itsServer()}
  {:else if there}
    <p>{g.opens(hostOf(address))}</p>
    {@render goes()}
  {:else}
    {#if service.others}{@render itsServer()}{/if}
    <p>
      {#if page}<a href={page} target="_blank" rel="noopener noreferrer">{g.makeOn(hostOf(page))}</a>{:else}{g.makeThere}{/if}
      {g.paste} {service.help}
    </p>
    <Field label={g.tokenLabel}><input type="password" bind:value={token} placeholder={g.pasteToken} autocomplete="off" /></Field>
    {@render goes()}
  {/if}
  {#if way === 'app' && beside}<p>{g.app.beside(service.name)}</p>{/if}
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  <div class="buttons">
    {#if way === 'app'}
      <Button full {busy} type="submit">{busy ? g.opening(hostOf(server.trim() || usual)) : g.app.go(service.name)}</Button>
    {:else if there}
      <Button full {busy} type="submit">{busy ? g.opening(hostOf(address)) : w.connect}</Button>
    {:else}
      <Button full {busy} disabled={!token.trim()} type="submit">{busy ? w.asking : g.save}</Button>
    {/if}
    {#if oncancel}<Button quiet onclick={() => oncancel()}>{w.cancel}</Button>{/if}
  </div>
</form>

<style>
  ol { margin: 0 0 var(--s4); padding-inline-start: 1.4em; color: var(--soft); }
  li + li { margin-top: var(--s1); }
  fieldset { min-width: 0; margin: 0 0 var(--s2); padding: 0; border: 0; }
  legend { padding: 0; font-weight: var(--w-strong); }
</style>
