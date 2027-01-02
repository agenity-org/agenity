<!--
  SignInThere: a person signs in at the service itself (docs/adr/0090). Before the click they read where that is, what the service is asked for, and what comes
  of it. The click holds for exactly that: when it is another one meanwhile, they read it once more.

    c          the connector
    ask        the ID of the account that comes of it
    door       where one signs in, when a try has found that. Without it the daemon is asked
    stands     what the connector is, as the daemon has said it with the door
    before     () what has to be done before one goes, and gives the ID of the connector: one that is only read is added first
    onkey      with it a person can type a key in its place
    oncancel   without it there is no way back
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { oneAt } from '../../lib/connectors.js';
  import { ask as call } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import CopyField from './CopyField.svelte';
  let { c, ask, door = null, stands = c.stands, before = null, onkey = null, oncancel = null } = $props();
  const t = w.there;
  let is = $state.raw(untrack(() => (door ? { there: door, stands } : null))), client = $state(''), secret = $state(''), missing = $state(''), busy = $state(false), no = $state('');
  const d = $derived(is?.there), all = $derived(c.asks?.some((a) => a.id === ask && a.for_all));
  const uses = $derived(t.uses[c.gives.some((g) => g.kind === 'tools' && g.ask === ask) ? 'tools' : all ? 'all' : 'other']);

  async function looks() {
    no = ''; busy = true;
    try { is = await call(oneAt(c.id, 'there'), 'POST', { ask }); } catch (why) { no = why.message; }
    busy = false;
  }
  $effect(() => { untrack(() => { if (!is) looks(); }); });

  async function goes(e) {
    e.preventDefault();
    missing = d.typed && !client.trim() ? t.missing : '';
    if (missing || busy) return;
    busy = true; no = '';
    try {
      const id = before ? await before() : c.id;
      const { address } = await call(oneAt(id, 'sign-in'), 'POST', { ask, stands: is.stands, door: d.door, client, secret });
      location.assign(address); // it stays busy until the browser is there
      return;
    } catch (why) {
      no = why.message;
      if (why.answer?.there) is = why.answer;
    }
    busy = false;
  }
  // Whoever comes back with the button of the browser finds the page as it was.
  const shown = (e) => { if (e.persisted) busy = false; };
</script>

<svelte:window onpageshow={shown} />

<form class="form" data-testid="signs-in-there" onsubmit={goes} novalidate>
  {#if d}
    {#if d.nowhere}<p>{d.nowhere}</p>
    {:else}
      {#if d.scopes?.length}<p>{t.asks} {#each d.scopes as one, i (one)}{i ? ', ' : ''}<code>{one}</code>{/each}</p>{:else}<p>{t.asksNothing}</p>{/if}
      <p class="soft">{d.besides?.length ? `${t.besides(d.besides)} ` : ''}{uses}</p>
      {#if d.typed}
        <p>{t.typed(d.host)}</p>
        <CopyField label={t.back} value={d.back} />
        <Field label={t.client} trouble={client.trim() ? '' : missing} code><input type="text" bind:value={client} autocomplete="off" autocapitalize="off" spellcheck="false" aria-required="true" /></Field>
        <Field label={t.secret} code><input type="password" bind:value={secret} autocomplete="off" /></Field>
      {/if}
    {/if}
  {:else if busy}<p role="status">{t.looks(c.name)}</p>{/if}
  {#if no}<p class="bad" role="alert">{no}</p>{/if}
  <div class="does">
    {#if d && !d.nowhere}<Button full sign="out" type="submit" {busy}>{t.goes(d.host)}</Button>{:else if !d && !busy}<Button onclick={looks}>{t.lookAgain}</Button>{/if}
    {#if onkey}<Button quiet onclick={onkey}>{t.aKey}</Button>{/if}
    {#if oncancel}<Button quiet onclick={oncancel}>{w.parts.cancel}</Button>{/if}
  </div>
</form>

<style>
  .form { padding: var(--s4); border-radius: var(--round); background: var(--tint); }
  .does { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); margin-top: var(--s4); }
  p { overflow-wrap: anywhere; }
  p + p { margin-top: var(--s2); }
  p + :global(.copy), :global(.copy) + :global(.field) { margin-top: var(--s4); }
  code { font-family: var(--code); font-weight: var(--w-strong); }
  .soft { color: var(--soft); font-size: var(--small); }
  .bad { margin-top: var(--s3); color: var(--red); font-weight: var(--w-strong); }
</style>
