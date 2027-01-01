<!--
  AccountForm: one account of a connector is connected, by what its file asks for: fields to fill in, a yes on its page in the browser, or the window of
  its own program.

    c             the connector
    ask           what it asks for: one of c.asks
    account       the ID of the one that signs in again
    may           who asks may change this Agenity: an address is for everybody here
    onconnected   (words) it is there
    onread        the page reads the connectors again
    oncancel      without it there is no way back
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import ClaudeAccountConnect from '../setup/ClaudeAccountConnect.svelte';
  import { goesTo, hostOf, oneAt } from '../../lib/connectors.js';
  import { to } from '../../lib/here.svelte.js';
  import { ask as call } from '../../lib/setup.js';
  import { SIGN_INS } from '../../lib/signIn.js';
  import { w } from '../../words/index.js';
  let { c, ask, account = '', may = true, onconnected, onread = () => {}, oncancel = null } = $props();
  const t = w.connectors, a = t.account;
  const many = $derived(c.accounts.filter((one) => one.ask === ask.id).length), fields = $derived(ask.fields ?? []), secret = $derived(fields.some((f) => f.secret));
  let typed = $state({}), name = $state(''), busy = $state(false), no = $state(''), missing = $state(''), opens = $state(false), began = $state(false);
  // What is no secret is known already, and can be changed. What nobody has touched goes on being what is known.
  let was = {};
  $effect(() => {
    const now = fields.map((f) => [f.id, (!f.secret && c.values?.[f.id]) || '']);
    untrack(() => { for (const [id, is] of now) { if ((typed[id] ?? '') === (was[id] ?? '')) typed[id] = is; was[id] = is; } });
  });

  async function saves(e) {
    e.preventDefault();
    const empty = fields.find((f) => !f.optional && !typed[f.id]?.trim());
    missing = empty?.id ?? '';
    if (empty || busy) return;
    const values = Object.fromEntries(fields.map((f) => [f.id, typed[f.id] ?? '']));
    await does(async () => { await call(oneAt(c.id, 'account'), 'POST', { ask: ask.id, values, name, to: ask.to, stands: c.stands }); typed = {}; was = {}; onconnected(t.connected(name.trim() || c.name)); });
  }
  const begins = () => does(async () => { await call(oneAt(c.id, 'account'), 'POST', { ask: ask.id, to: ask.to, stands: c.stands }); began = true; await onread(); });
  async function does(it) {
    busy = true; no = '';
    try { await it(); } catch (why) { no = why.message; await onread(); } // it may be another one than the page shows
    busy = false;
  }
  // The person says yes on its page. Here one sees it as soon as the daemon has the account.
  $effect(() => {
    if (ask.with !== 'browser') return;
    if (ask.waiting?.url) { const again = setTimeout(onread, 2000); return () => clearTimeout(again); }
    if (began && ask.waiting?.reason) { no = ask.waiting.reason; began = false; } else if (began && !busy && many) { began = false; onconnected(t.connected(c.name)); }
  });
</script>

<div class="form" data-testid="connects">
  {#if ask.with === 'browser'}
    {#if ask.waiting?.url}
      <p role="status">{a.waits}</p>
      {#if ask.waiting.code}<p>{a.code} <code>{ask.waiting.code}</code></p>{/if}
      <div class="does"><Button full sign="out" href={ask.waiting.url} target="_blank" rel="noopener">{a.open(hostOf(ask.waiting.url))}</Button></div>
    {:else}
      <p>{a.browser}</p>
      {@render goes()}
      <div class="does"><Button full {busy} onclick={begins}>{a.goThere}</Button>{@render back()}</div>
    {/if}
  {:else if ask.with === 'program'}
    {#if SIGN_INS[ask.id]}
      <p>{a.program}</p>
      <div class="does"><Button full onclick={() => { opens = true; }}>{a.window}</Button>{@render back()}</div>
      {#if opens}<ClaudeAccountConnect kind={ask.id} {account} oncomplete={() => { opens = false; onconnected(t.connected(c.name)); }} oncancel={() => { opens = false; }} />{/if}
    {:else}
      <p>{a.there}</p>
      <div class="does"><Button href={to('me', 'subscriptions')}>{a.toThere}</Button>{@render back()}</div>
    {/if}
  {:else if !may && fields.some((f) => !f.secret && !c.values?.[f.id])}
    <p>{t.onlyWho}</p>
  {:else}
    <form onsubmit={saves} novalidate>
      {#each fields as f (f.id)}
        {#if f.secret || may}
          <Field label={f.optional ? a.optional(f.name) : f.name} why={f.hint} trouble={missing === f.id ? a.missing(f.name) : ''} code>
            <input type={f.secret ? 'password' : 'text'} bind:value={typed[f.id]} autocomplete="off" autocapitalize="off" spellcheck="false" aria-required={!f.optional} />
          </Field>
        {/if}
      {/each}
      {#if secret}{@render goes()}{/if}
      {#if secret && many}<Field label={a.name} why={a.nameWhy}><input bind:value={name} autocomplete="off" /></Field>{/if}
      <div class="does">
        <Button full type="submit" {busy}>{busy ? a.saving : a.save}</Button>
        {#if ask.get_key}<Button sign="out" href={ask.get_key} target="_blank" rel="noopener">{a.getKey(hostOf(ask.get_key))}</Button>{/if}
        {@render back()}
      </div>
    </form>
  {/if}
  {#if no}<p class="bad" role="alert">{no}</p>{/if}
</div>

{#snippet goes()}{#if goesTo(ask.to).hosts.length}<p class="soft" data-testid="account-goes">{a.goes(goesTo(ask.to).hosts)}</p>{/if}{/snippet}
{#snippet back()}{#if oncancel}<Button quiet onclick={oncancel}>{w.parts.cancel}</Button>{/if}{/snippet}

<style>
  .form { padding: var(--s4); border-radius: var(--round); background: var(--tint); }
  .does { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); margin-top: var(--s4); }
  p { overflow-wrap: anywhere; }
  p + p { margin-top: var(--s2); }
  code { font-family: var(--code); font-weight: var(--w-strong); }
  .soft { margin-top: var(--s2); color: var(--soft); font-size: var(--small); }
  .bad { margin-top: var(--s3); color: var(--red); font-weight: var(--w-strong); }
</style>
