<!--
  Look: something that an agent shows the person (docs/adr/0031). They look at it, and keep it for the
  project, for themselves, or not at all; and then it says where it lies.

  Props:
    l         of GET /api/v1/home, or the item of a message in the chat
    who       who shows it, for the person. "" in the chat, which shows that and the words itself
    when      when that was, as somebody says it
    past      it waited at a moment that is over: it can only be looked at
    opens     the first of its files stands open at once
    onwho()   to talk with that agent
    onkept(l) it is kept, or not
-->
<script>
  import { keepIt } from '../../lib/home.svelte.js';
  import Words from '../chat/Words.svelte';
  import Shown from './Shown.svelte';

  let { l, who = '', when = '', past = false, opens = false, onwho = () => {}, onkept = () => {} } = $props();

  let done = $state(null), waits = $state(''), wrong = $state('');
  const is = $derived(done || l);
  async function keep(whom) {
    if (waits) return;
    waits = whom; wrong = '';
    const got = await keepIt(l.id, whom);
    waits = '';
    if (got.item) done = got.item; // also when another device was faster: then it says what is so
    wrong = got.item && !got.ok ? got.error : got.ok ? '' : got.error;
    if (got.item) onkept(got.item);
  }
</script>

<div class="look" data-testid="look">
  {#if who}
    <div class="says"><Words text={l.text} repo={l.repo} by={l.from} /></div>
    <p class="by"><button type="button" onclick={onwho}>{who}</button> · {when}{#if l.ticket}&nbsp;· #{l.ticket}{/if}</p>
  {/if}
  <Shown files={l.files || []} at={`/api/v1/for-you/${encodeURIComponent(l.id)}/files/`} {opens} />
  {#if past}<!-- nothing can be pressed there -->
  {:else if is.ended}
    <p class="kept" role="status">
      {#if is.how === 'kept'}Kept for the project: {#if is.link}<a href={is.link} target="_blank" rel="noopener noreferrer">{is.where}</a>{:else}{is.where}{/if} in its repository.
      {:else if is.how === 'kept for me'}Kept for you {is.where}.
      {:else}Not kept.{/if}
    </p>
  {:else}
    <div class="keep">
      <button type="button" class="first" disabled={!!waits} onclick={() => keep('project')}>{waits === 'project' ? 'Keeping it …' : 'Keep for the project'}</button>
      <button type="button" disabled={!!waits} onclick={() => keep('me')}>{waits === 'me' ? 'Keeping it …' : 'Keep for me'}</button>
      <button type="button" disabled={!!waits} onclick={() => keep('nobody')}>No</button>
    </div>
  {/if}
  {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
</div>

<style>
  p { margin: 0; }
  .says { font-size: 0.97rem; line-height: 1.5; overflow-wrap: anywhere; }
  .by { margin-top: 0.15rem; font-size: 0.84rem; color: var(--calm-fg-muted); }
  .by button { padding: 0; font: inherit; color: inherit; background: none; border: 0; cursor: pointer; }
  .by button:hover { text-decoration: underline; }
  .keep { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-top: 0.75rem; }
  .keep button { min-height: 44px; padding: 0.4rem 1.05rem; font: inherit; font-size: 0.92rem; font-weight: 600; color: var(--calm-fg); background: transparent; border: 1px solid var(--calm-border-strong); border-radius: 22px; cursor: pointer; }
  .keep button:hover { background: var(--calm-chip); }
  .keep .first { color: var(--calm-on-primary); background: var(--calm-primary); border-color: var(--calm-primary); }
  .keep .first:hover { filter: brightness(1.07); }
  .keep button:disabled { color: var(--calm-fg-muted); background: var(--calm-chip); border-color: transparent; cursor: default; }
  .kept { margin-top: 0.6rem; font-size: 0.9rem; font-weight: 600; overflow-wrap: anywhere; }
  .kept a { color: var(--calm-accent-text); }
  .wrong { margin-top: 0.6rem; font-size: 0.88rem; color: var(--calm-danger-text); }
  button:focus-visible, a:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
</style>
