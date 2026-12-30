<!--
  Question: what only the person can answer (docs/adr/0031). It says why, and what goes on until the answer
  is there, and it has answers to tap. "You decide" is always one of them. It stands on the first page, and
  in the chat under the words of the question.

  Props:
    q       of GET /api/v1/home, or the item of a message in the chat
    who     who asks, for the person. "" in the chat, which shows that and the question itself
    when    when that was, as somebody says it
    past    it waited at a moment that is over: it can only be read
    onsent  the answer has gone out
-->
<script>
  import { tick } from 'svelte';
  import { answerIt } from '../../lib/home.svelte.js';
  import Words from '../chat/Words.svelte';

  let { q, who = '', when = '', past = false, onsent = () => {} } = $props();
  const YOURS = 'You decide';
  const choices = $derived((q.choices || []).filter((c) => c.toLowerCase() !== YOURS.toLowerCase()));

  let sent = $state(''), wrong = $state(''), writes = $state(false), own = $state(''), field = $state();
  async function answer(text) {
    if (!text.trim() || sent) return;
    sent = text.trim(); wrong = '';
    wrong = await answerIt(q.id, sent);
    if (wrong) sent = ''; else onsent();
  }
  async function write() { writes = true; await tick(); field?.focus(); }
  function keys(e) {
    if (e.key === 'Escape') { writes = false; return; }
    if (e.key !== 'Enter' || e.shiftKey || e.isComposing) return;
    e.preventDefault();
    answer(own);
  }
</script>

<div class="question" class:whole={who} data-testid="question">
  {#if who}
    <p class="who">{who} <span>· {when}</span></p>
    <div class="asks" role="heading" aria-level="3"><Words text={q.text} repo={q.repo} by={q.from} /></div>
  {/if}
  {#if q.why}<p class="why">{q.why}</p>{/if}
  {#if q.meanwhile}<p class="why"><b>Until then:</b> {q.meanwhile}</p>{/if}
  {#if past}<!-- nothing can be answered there -->
  {:else if sent}
    <p class="sent" role="status">Your answer: {sent}</p>
  {:else}
    <div class="answers">
      {#each choices as c, i (c)}<button type="button" class:first={i === 0} onclick={() => answer(c)}>{c}</button>{/each}
      {#if !writes}<button type="button" class:first={!choices.length} onclick={write}>{choices.length ? 'Something else' : 'Answer'} …</button>{/if}
      <button type="button" onclick={() => answer(YOURS)}>{YOURS}</button>
    </div>
    {#if writes}
      <form onsubmit={(e) => { e.preventDefault(); answer(own); }}>
        <textarea bind:this={field} bind:value={own} rows="2" aria-label="Your answer" placeholder="Your answer" onkeydown={keys}></textarea>
        <button type="submit" class="first" disabled={!own.trim()}>Send</button>
      </form>
    {/if}
  {/if}
  {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
</div>

<style>
  .whole { padding: 1rem 1.1rem 1.05rem; border: 1px solid var(--calm-border-strong); border-radius: 14px; background: var(--calm-surface); }
  p { margin: 0; }
  .who { font-size: 0.82rem; font-weight: 600; }
  .who span, .why { color: var(--calm-fg-muted); }
  .who span { font-weight: 400; }
  .asks { margin: 0.3rem 0 0.5rem; font-size: 1.08rem; font-weight: 650; line-height: 1.4; }
  .why { margin-top: 0.3rem; font-size: 0.9rem; line-height: 1.5; overflow-wrap: anywhere; }
  .why b { font-weight: 600; }
  .answers { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-top: 0.85rem; }
  button { min-height: 44px; max-width: 100%; padding: 0.4rem 1.05rem; font: inherit; font-size: 0.92rem; font-weight: 600; text-align: left; overflow-wrap: anywhere; color: var(--calm-fg); background: transparent; border: 1px solid var(--calm-border-strong); border-radius: 22px; cursor: pointer; }
  button:hover { background: var(--calm-chip); }
  button.first { color: var(--calm-on-primary); background: var(--calm-primary); border-color: var(--calm-primary); }
  button.first:hover { filter: brightness(1.07); }
  button:disabled { color: var(--calm-fg-muted); background: var(--calm-chip); border-color: transparent; cursor: default; }
  button:focus-visible, textarea:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  form { display: flex; align-items: flex-end; gap: 0.5rem; margin-top: 0.7rem; }
  textarea { flex: 1; min-width: 0; box-sizing: border-box; padding: 0.55rem 0.8rem; font: inherit; font-size: 1rem; color: var(--calm-fg); background: var(--calm-input); border: 1px solid var(--calm-border-strong); border-radius: 12px; resize: vertical; }
  .sent { margin-top: 0.75rem; font-size: 0.92rem; font-weight: 600; }
  .wrong { margin-top: 0.6rem; font-size: 0.88rem; color: var(--calm-danger-text); }
</style>
