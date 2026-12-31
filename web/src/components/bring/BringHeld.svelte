<!--
  BringHeld: the lines that are held back, because a password or a key could stand in them. The page has their places and not their words.
  Lines below each other are one piece: the person opens it, and lets it in when it holds none.

  Props:
    id, files             the draft, and its files as the daemon says them
    onlet(file, piece)    these lines come in, { from, to }; a promise
    level                 of its heading
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { heldPiece, pieces } from '../../lib/bring.js';
  import { w } from '../../words/index.js';
  import { tick } from 'svelte';

  let { id, files, onlet, level = 3 } = $props();
  const b = w.bring, FEW = 12;

  const rows = $derived(files.map((f, n) => ({ n, name: f.name, lines: (f.out || []).length, pieces: pieces(f.out || []) })).filter((f) => f.lines));
  const count = $derived(rows.reduce((sum, f) => sum + f.lines, 0));
  let whole = $state({}); // the files that show each of their pieces
  let at = $state(null), text = $state(null), error = $state(''), busy = $state(false), head = $state();
  const isAt = (f, piece) => at?.file === f.n && at.piece.from === piece.from;

  async function open(file, piece) {
    if (at?.file === file && at.piece.from === piece.from) { at = null; text = null; return; }
    const mine = at = { file, piece };
    text = null; error = '';
    try { const got = await heldPiece(id, file, piece); if (at === mine) text = got.text; } catch (e) { if (at === mine) error = e?.message || String(e); }
  }
  async function lets() {
    busy = true; error = '';
    try {
      await onlet(at.file, at.piece);
      at = null; text = null;
      await tick();
      head?.focus(); // the button that they pressed is gone
    } catch (e) { error = e?.message || String(e); } finally { busy = false; }
  }
</script>

{#if count}
  <section aria-labelledby="bring-held" data-testid="bring-held">
    <svelte:element this={`h${level}`} class="part" id="bring-held" tabindex="-1" bind:this={head}>{b.held(count)}</svelte:element>
    <p class="soft">{b.heldWhy}</p>
    <ul>
      {#each rows as f (f.n)}
        <li>
          <p class="name">{f.name}</p>
          <div class="lines">
            {#each whole[f.n] ? f.pieces : f.pieces.slice(0, FEW) as one (one.from)}<Button quiet label={b.openLines(one, f.name)} aria-expanded={isAt(f, one)} onclick={() => open(f.n, one)}>{b.lines(one)}</Button>{/each}
            {#if !whole[f.n] && f.pieces.length > FEW}<Button quiet onclick={() => (whole[f.n] = true)}>{b.more(f.pieces.length - FEW)}</Button>{/if}
          </div>
          {#if at?.file === f.n}
            <div class="one" role="group" aria-label={b.openLines(at.piece, f.name)}>
              {#if text !== null}<code dir="auto">{text}</code>{:else if !error}<p role="status">{b.opens}</p>{/if}
              {#if error}<p class="bad" role="alert">{error}</p>{/if}
              <div class="buttons">
                {#if text !== null}<Button onclick={lets} {busy}>{b.letIn(at.piece)}</Button>{/if}
                <Button quiet onclick={() => open(at.file, at.piece)}>{b.close}</Button>
              </div>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  section { margin-top: var(--s5); }
  .part { font-size: 1.0625rem; }
  .part:focus { outline: none; }
  .soft { color: var(--soft); }
  ul { margin: var(--s2) 0 0; padding: 0; list-style: none; border-bottom: 1px solid var(--line); }
  li { padding: var(--s2) 0; border-top: 1px solid var(--line); }
  .name { overflow-wrap: anywhere; unicode-bidi: plaintext; }
  .lines { display: flex; flex-wrap: wrap; gap: 0 var(--s4); }
  .one { display: grid; gap: var(--s3); justify-items: start; margin: var(--s2) 0; padding: var(--s4); background: var(--tint); }
  code { max-width: 100%; max-height: 12rem; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
  .buttons { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
</style>
