<!--
  WsDoor: nobody is signed in. Where a sign-in service is connected, one press leads there, and the token of this Agenity stands below it, closed: it
  lets its first person in whatever the service does (docs/adr/0084). Without a service there is only the token.
-->
<script>
  import Door from '../../frame/Door.svelte';
  import Button from '../../parts/Button.svelte';
  import Fold from '../../parts/Fold.svelte';
  import { live, signIn } from '../../lib/live.svelte.js';
  import { goesThere, serviceHere } from '../../lib/service.js';
  import { w } from '../../words/index.js';
  const f = w.frame, t = w.signin;

  let service = $state(null); // null until the daemon has said so
  let token = $state(''), opens = $state(false), goes = $state(false), no = $state('');
  serviceHere().then((is) => { service = is; });
  async function enter() { no = ''; if (await signIn(token.trim())) token = ''; }
  async function there() {
    goes = true; no = '';
    try { await goesThere(); } catch (why) { no = why.message; goes = false; } // on the way the button stays as it is
  }
</script>

{#snippet wrong()}{#if no || live.loginError}<p class="wrong" role="alert">{no || live.loginError}</p>{/if}{/snippet}
{#snippet withToken()}
  <form onsubmit={(e) => { e.preventDefault(); enter(); }}>
    <p>{f.pasteToken[0]} <code>auth.printed</code>{f.pasteToken[1]}</p>
    <textarea bind:value={token} rows="3" aria-label={f.token} placeholder="eyJhbGc…" spellcheck="false" autocomplete="off"></textarea>
    {#if !service}{@render wrong()}{/if}
    <Button full={!service} type="submit">{f.enter}</Button>
  </form>
{/snippet}

<Door title={f.welcome} class="login">
  {#if service}
    {@render wrong()}
    <Button full busy={goes} onclick={there}>{t.with(service)}</Button>
    <Fold title={t.orToken} level={2} open={opens} onopen={(is) => { opens = is; }}>{@render withToken()}</Fold>
  {:else if service === ''}{@render withToken()}{/if}
</Door>

<style>
  form { display: grid; gap: var(--s3); width: 100%; }
  textarea { box-sizing: border-box; width: 100%; padding: var(--s3); border: 1px solid var(--edge); border-radius: var(--round); background: var(--ground); color: var(--ink); font: var(--small) var(--code); resize: vertical; }
  p.wrong { color: var(--red); font-weight: var(--w-strong); }
  :global(.login .fold) { width: 100%; }
</style>
