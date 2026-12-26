<!--
  AskFirst: one question before something that cannot be taken back. What happens and
  what stays is in the text, the button says what is done. Esc, Cancel and a click
  beside it are a no.
-->
<script>
  let { title, text, yes, danger = false, onyes, onno } = $props();
  let dialog;

  $effect(() => { dialog.showModal(); });

  function answer(is) {
    dialog.close(); // the keyboard goes back to where it was
    if (is) onyes?.(); else onno?.();
  }
</script>

<dialog
  bind:this={dialog}
  aria-labelledby="ask-title"
  aria-describedby="ask-text"
  oncancel={(e) => { e.preventDefault(); answer(false); }}
  onkeydown={(e) => e.stopPropagation()}
  onclick={(e) => { e.stopPropagation(); if (e.target === dialog) answer(false); }}
>
  <div class="ask">
    <h2 id="ask-title">{title}</h2>
    <p id="ask-text">{text}</p>
    <div class="row">
      <!-- svelte-ignore a11y_autofocus -->
      <button type="button" autofocus onclick={() => answer(false)}>Cancel</button>
      <button type="button" class="yes" class:danger onclick={() => answer(true)}>{yes}</button>
    </div>
  </div>
</dialog>

<style>
  dialog { margin: auto; max-width: min(26rem, calc(100vw - 2rem)); padding: 0; background: var(--calm-surface); color: var(--calm-fg); border: 1px solid var(--calm-border-strong); border-radius: 10px; box-shadow: var(--calm-shadow-lg); }
  dialog::backdrop { background: rgb(0 0 0 / 0.45); }
  .ask { padding: 1.1rem 1.2rem 1rem; }
  h2 { font-size: 1rem; margin: 0 0 0.5rem; overflow-wrap: anywhere; }
  p { font-size: 0.86rem; line-height: 1.5; margin: 0; color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  .row { display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 1rem; }
  button { padding: 0.45rem 0.9rem; background: var(--calm-chip); border: 1px solid var(--calm-border); color: var(--calm-fg); border-radius: 6px; font: inherit; font-size: 0.82rem; font-weight: 600; cursor: pointer; }
  button:hover { background: var(--calm-chip-hover); }
  .yes { border-color: var(--calm-accent); }
  .yes.danger { color: var(--calm-danger); border-color: var(--calm-danger); }
</style>
