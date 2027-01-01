<!--
  EpicSheet: an epic is made, gets another name or text, or is closed and opened again. It is a milestone at the Git server (docs/adr/0067).

    repo
    epic      the one that is changed, null for a new one
    onclose   (number): 0 when nothing was kept
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { writeEpic } from '../../lib/board.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import w from '../../words/board.js';

  let { repo, epic = null, onclose = () => {} } = $props();
  const id = $props.id(), was = untrack(() => epic);
  let name = $state(was?.name ?? ''), text = $state(was?.text ?? ''), busy = $state(''), failed = $state('');

  async function keeps(which, what, says) {
    busy = which; failed = '';
    try {
      const { number } = await writeEpic(repo, was ? { number: was.number, ...what } : what);
      flash(says);
      onclose(number ?? was?.number ?? 0);
    } catch (e) { failed = e.message; busy = ''; }
  }
  function submits(e) {
    e.preventDefault();
    const called = name.trim();
    if (called && !busy) keeps('keeps', { name: called, text: text.trim() }, was ? w.epicChanged(called) : w.epicMade(called));
  }
  const turns = () => keeps('turns', { closed: !was.closed }, was.closed ? w.epicOpened(was.name) : w.epicClosed(was.name));
</script>

<Sheet title={was ? was.name : w.newEpic} kicker={was ? w.epicKicker : ''} small onclose={() => onclose(0)} data-testid="epic-sheet">
  <form {id} onsubmit={submits}>
    <Field label={w.epicName} why={w.epicWhy}><input bind:value={name} required maxlength="200" /></Field>
    <Field label={w.epicText}><textarea bind:value={text} rows="4"></textarea></Field>
  </form>
  {#if failed}<Trouble title={w.epicNot} why={failed} />{/if}
  {#snippet actions()}
    <Button full type="submit" form={id} busy={busy === 'keeps'} disabled={!name.trim() || busy === 'turns'}>{was ? w.save : w.make}</Button>
    {#if was}<Button busy={busy === 'turns'} disabled={busy === 'keeps'} onclick={turns}>{was.closed ? w.reopenEpic : w.closeEpic}</Button>{/if}
    <Button onclick={() => onclose(0)}>{w.cancel}</Button>
  {/snippet}
</Sheet>

<style>
  form { display: grid; gap: var(--s4); margin-bottom: var(--s3); }
</style>
