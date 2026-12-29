<!--
  Entry: one thing that is connected, in a list of the setup. Removing asks once more, in place.

  Props:
    name, about    what a person reads
    says           its state in a word or two; with wrong it needs the person
    lines          more about it, each in a line of its own
    installation   the installation brings it: nobody removes it here
    remove()       takes it out, and throws an error with words for a person
    children       more to do with it
-->
<script>
  import { tick } from 'svelte';

  let { name, about = '', says = '', lines = [], wrong = false, installation = false, remove = null, children } = $props();

  let sure = $state(false);
  let busy = $state(false);
  let error = $state('');
  let yes = $state(null);
  let first = $state(null);

  async function turn(on) {
    sure = on;
    await tick();
    (on ? yes : first)?.focus();
  }
  async function go() {
    busy = true;
    error = '';
    try {
      await remove();
    } catch (e) {
      error = e?.message || String(e);
      turn(false);
    } finally {
      busy = false;
    }
  }
</script>

<li class="entry" class:wrong>
  <div class="what">
    <b>{name}</b>
    {#if about}<span>{about}</span>{/if}
    {#if installation}<span class="mark">from your installation</span>{/if}
    {#if says}<span class:bad={wrong} class="says">{says}</span>{/if}
  </div>
  {#each lines as line (line)}<p class="line">{line}</p>{/each}
  <div class="do">
    {@render children?.()}
    {#if remove && !installation}
      {#if sure}
        <button bind:this={yes} class="link" type="button" disabled={busy} onclick={go}>Yes, remove {name}</button>
        <button class="link" type="button" disabled={busy} onclick={() => turn(false)}>Keep it</button>
      {:else}
        <button bind:this={first} class="link" type="button" aria-label={`Remove ${name}`} onclick={() => turn(true)}>Remove</button>
      {/if}
    {/if}
  </div>
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
</li>

<style>
  .entry { padding: 0.55rem 0.8rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 12px; }
  .entry.wrong { border-color: var(--danger); }
  .what { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 0.7rem; overflow-wrap: anywhere; }
  .what span { color: var(--calm-fg-muted); font-size: 0.85rem; }
  .what .says { margin-left: auto; }
  .what .bad { color: var(--danger); }
  .what .mark { padding: 0 0.5rem; border: 1px solid var(--calm-border-strong); border-radius: 999px; }
  .do { display: flex; flex-wrap: wrap; gap: 0 1rem; font-size: 0.85rem; }
  p { margin: 0.3rem 0 0 !important; }
  .line { color: var(--calm-fg-muted); font-size: 0.85rem; }
</style>
