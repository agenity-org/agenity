<!--
  Proof: what somebody saw who has looked whether a ticket works: their words, and the picture that they showed.

    proof   one of GET /api/v1/teams/{name}/tickets/{number}
    sheet   that address
    who     who it was, as a person reads it
-->
<script>
  import Words from '../chat/Words.svelte';
  import { pictureOf } from '../../lib/board.svelte.js';
  import w from '../../words/board.js';
  let { proof, sheet, who } = $props();

  // The address holds until the proof is taken from the page. The same proof comes again with each answer.
  let picture = $state(''), gone = $state(false);
  const id = $derived(proof.shown === 'picture' ? proof.id : '');
  $effect(() => {
    if (!id) return;
    let left = false, mine = '';
    pictureOf(sheet, id).then((at) => { if (left) URL.revokeObjectURL(at); else picture = mine = at; }, () => { if (!left) gone = true; });
    return () => { left = true; if (mine) URL.revokeObjectURL(mine); };
  });
</script>

<article>
  <p><b>{proof.passed ? w.passed : w.failed_}</b> <span class="soft">{[who, w.when(new Date(proof.at))].filter(Boolean).join(', ')}</span></p>
  {#if proof.words}<Words text={proof.words} by={proof.by.agent} />{:else}<p class="soft">{w.noWords}</p>{/if}
  {#if picture}<a href={picture} target="_blank" title={w.bigger}><img src={picture} alt={w.picture(who)} /></a>
  {:else if gone}<p class="soft">{w.noPicture}</p>
  {:else if proof.shown === 'picture'}<div class="wait"></div>{/if}
</article>

<style>
  article { padding: var(--s2) 0; border-top: 1px solid var(--line); }
  article:first-of-type { border-top: 0; }
  .soft { color: var(--soft); font-size: var(--small); }
  a { display: inline-block; max-width: 100%; margin-top: var(--s2); }
  img, .wait { display: block; max-width: 100%; border: 1px solid var(--line); }
  img { max-height: 420px; width: auto; height: auto; }
  .wait { height: 200px; margin-top: var(--s2); background: var(--tint); }
</style>
