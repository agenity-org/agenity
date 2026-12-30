<!--
  WsComeIn: the page was opened with a link that lets somebody in. It works once, so nothing uses it before the
  person presses the button.

  Props:
    link     { code, isNew }: isNew for somebody who has not been here
    inside   somebody is signed in here already
    oncame(token)   they are in, or it returns why this browser cannot keep them so
    onstay()        the link is not used
-->
<script>
  import { NO_ANSWER } from '../../lib/answer.js';
  import Icon from '../Icon.svelte';

  let { link, inside = false, oncame, onstay } = $props();

  let name = $state('');
  let asksName = $state(null); // null until the daemon has asked for it too
  let error = $state('');
  let over = $state(false);
  let busy = $state(false);
  const named = $derived(asksName ?? link.isNew);

  async function comeIn() {
    if (busy) return;
    if (named && !name.trim()) { error = 'What is your name? The others see it.'; return; }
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

<div class="whole" data-testid="come-in">
  <form onsubmit={(e) => { e.preventDefault(); comeIn(); }}>
    <div class="mark"><i><Icon name="wave" size={18} /></i>Agenity</div>
    {#if over}
      <h1>This link does not work any more</h1>
      <p>A link lets somebody in once, and only for a day. Ask the person who sent it for a new one.</p>
    {:else}
      <h1>{link.isNew ? 'Come in' : 'Sign in on this device'}</h1>
      <p>{link.isNew ? 'Somebody lets you in here. You speak with Agenity alone, and the projects belong to all who are here.' : 'From now on this browser is signed in as you.'} {inside ? 'Somebody is signed in here already: this ends that in this browser.' : ''}</p>
      {#if named}
        <label for="come-in-name">Your name, as the others see it</label>
        <input id="come-in-name" type="text" maxlength="80" autocomplete="name" bind:value={name} />
      {/if}
      {#if error}<p class="bad" role="alert">{error}</p>{/if}
      <button class="go" disabled={busy}>{busy ? 'One moment…' : link.isNew ? 'Come in' : 'Sign in'}</button>
    {/if}
    {#if inside || over}<button class="stay" type="button" onclick={onstay}>{inside ? 'Stay who is signed in here' : 'I have a sign-in token'}</button>{/if}
  </form>
</div>

<style>
  .whole { position: fixed; inset: 0; display: grid; place-items: center; padding: 1rem; background: var(--calm-bg); color: var(--calm-fg); }
  form { display: flex; flex-direction: column; gap: 0.7rem; box-sizing: border-box; width: 100%; max-width: 30rem; padding: 2rem; border: 1px solid var(--calm-border); border-radius: 10px; background: var(--calm-surface); box-shadow: var(--calm-shadow-lg); }
  .mark { display: inline-flex; align-items: center; gap: 0.6rem; font-weight: 700; font-size: 1.25rem; letter-spacing: -0.015em; }
  .mark i { display: grid; place-items: center; width: 32px; height: 32px; border-radius: 10px; color: var(--calm-on-primary); background: var(--calm-primary); }
  h1 { margin: 0; font-size: 1.5rem; }
  p { margin: 0; font-size: 0.88rem; color: var(--calm-fg-muted); }
  .bad { color: var(--calm-danger-text); }
  .go { min-height: 44px; border: 0; border-radius: 8px; background: var(--calm-primary); color: var(--calm-on-primary); font: inherit; font-weight: 700; font-size: 0.92rem; cursor: pointer; }
  .stay { min-height: 34px; padding: 0; border: 0; background: none; color: var(--calm-accent-text); font: inherit; font-size: 0.88rem; cursor: pointer; }
  label { font-size: 0.86rem; color: var(--calm-fg-muted); }
  input { min-height: 44px; padding: 0 0.7rem; border: 1px solid var(--calm-border-strong); border-radius: 8px; background: var(--calm-input); color: var(--calm-fg); font: inherit; }
</style>
