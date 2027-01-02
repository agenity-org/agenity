<!--
  Entry: one thing that is connected, in a list of the setup. Removing stands at the end of its row, and asks once more below it.

  Props:
    name, about    what a person reads
    called         of what it is asked before it goes, where `name` is not its name
    says           its state: a few words stand in the row, a sentence below it; with wrong it needs the person
    lines          more about it, each in a line of its own
    installation   the installation brings it: nobody removes it here
    remove()       takes it out, and throws an error with words for a person
    children       more to do with it
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import w from '../../words/setup.js';

  let { name, called = name, about = '', says = '', lines = [], wrong = false, installation = false, remove = null, children } = $props();

  const sentence = $derived(says.length > 20);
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

<Row title={name} more={[about, installation && w.fromInstallation].filter(Boolean).join(', ')}>
  {#snippet tail()}
    {#if says && !sentence}<span class="says" class:bad={wrong}>{says}</span>{/if}
    {#if remove && !installation && !sure}<Button bind:element={first} quiet aria-label={w.entry.removeOf(called)} onclick={() => turn(true)}>{w.entry.remove}</Button>{/if}
  {/snippet}
  {#if sentence}<p class="line" class:bad={wrong}>{says}</p>{/if}
  {#each lines as line (line)}<p class="line">{line}</p>{/each}
  <div class="do">
    {@render children?.()}
    {#if sure}
      <Button bind:element={yes} quiet disabled={busy} onclick={go}>{w.entry.yes(called)}</Button>
      <Button quiet disabled={busy} onclick={() => turn(false)}>{w.entry.keep}</Button>
    {/if}
  </div>
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
</Row>

<style>
  .says { color: var(--soft); font-size: var(--small); text-align: end; }
  .line { font-size: var(--small); }
  .do { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s4); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
</style>
