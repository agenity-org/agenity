<!--
  WsComeIn: the page was opened with a link that lets somebody in. It works once, so nothing uses it before the
  person presses the button.

  Props:
    link     { code, isNew, named }: isNew for somebody who has not been here, named where their name is known already
    inside   somebody is signed in here already
    oncame(token)   they are in, or it returns why this browser cannot keep them so
    onstay()        the link is not used
-->
<script>
  import Door from '../../frame/Door.svelte';
  import { NO_ANSWER } from '../../lib/answer.js';
  import Button from '../../parts/Button.svelte';
  import { w } from '../../words/index.js';

  let { link, inside = false, oncame, onstay } = $props();
  const p = w.people;

  let name = $state('');
  let asksName = $state(null); // null until the daemon has asked for it too
  let error = $state('');
  let over = $state(false);
  let busy = $state(false);
  const named = $derived(asksName ?? (link.isNew && !link.named));
  const does = $derived(link.isNew ? p.comeIn : p.signIn);

  async function comeIn() {
    if (busy) return;
    if (named && !name.trim()) { error = p.noName; return; }
    busy = true; error = '';
    try {
      // The browser may have the token of somebody else. It says nothing here.
      const r = await fetch('/api/v1/people/come-in', { method: 'POST', headers: { 'content-type': 'application/json', Authorization: '' }, body: JSON.stringify({ code: link.code, name: name.trim() }) });
      const a = await r.json().catch(() => ({}));
      if (r.ok && a.token) { error = oncame(a.token); return; }
      over = r.status === 410;
      if (r.status === 409) asksName = true;
      error = a.error || NO_ANSWER;
    } catch { error = NO_ANSWER; } finally { busy = false; }
  }
</script>

<Door title={over ? p.linkOver : link.isNew ? p.comeIn : p.signInHere} data-testid="come-in">
  {#if over}
    <p>{p.linkOverWhy}</p>
  {:else}
    <p>{link.isNew ? p.whyComeIn : p.whySignIn}{inside ? ` ${p.endsTheOther}` : ''}</p>
    <form onsubmit={(e) => { e.preventDefault(); comeIn(); }}>
      {#if named}
        <label for="come-in-name">{p.yourName}</label>
        <input id="come-in-name" type="text" maxlength="80" autocomplete="name" bind:value={name} />
      {/if}
      {#if error}<p class="wrong" role="alert">{error}</p>{/if}
      <Button full type="submit" {busy}>{busy ? p.oneMoment : does}</Button>
    </form>
  {/if}
  {#if inside || over}<Button onclick={onstay}>{inside ? p.stay : p.haveToken}</Button>{/if}
</Door>

<style>
  form { display: grid; gap: var(--s2); width: 100%; }
  label { font-weight: var(--w-strong); }
  input { box-sizing: border-box; width: 100%; min-height: var(--size-tap); padding: 0 var(--s3); border: 1px solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font: inherit; }
  p.wrong { color: var(--red); font-weight: var(--w-strong); }
</style>
