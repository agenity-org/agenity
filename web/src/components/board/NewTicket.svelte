<!--
  NewTicket: the person writes a ticket: what is there when it is done, its kind, its epic, and more about it.

    repo
    epics     as the board has them
    epic      the one that is chosen at first, 0 for none
    onclose   (number, title): 0 when there is none
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { newTicket } from '../../lib/board.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import { w as words } from '../../words/index.js';

  let { repo, epics = [], epic = 0, onclose = () => {} } = $props();
  const w = words.board, id = $props.id();
  const KINDS = Object.entries(words.parts.kinds).filter(([kind]) => kind !== 'epic'), open = $derived(epics.filter((e) => !e.closed));
  let title = $state(''), text = $state(''), kind = $state('story'), into = $state(untrack(() => (open.some((e) => e.number === epic) ? epic : 0))), busy = $state(false), failed = $state('');

  async function submits(e) {
    e.preventDefault();
    const called = title.trim();
    if (!called || busy) return;
    busy = true; failed = '';
    try {
      const { number, error } = await newTicket(repo, { title: called, text: text.trim(), kind, epic: into });
      if (error) flash(w.halfMade(number, error), { stays: true });
      onclose(number, called);
    } catch (e) { failed = e.message; busy = false; }
  }
</script>

<Sheet title={w.newTicket} small onclose={() => onclose(0)} data-testid="new-ticket">
  <form {id} onsubmit={submits}>
    <Field label={w.title} why={w.titleWhy}><input bind:value={title} required maxlength="250" /></Field>
    <Field label={w.kind}><select bind:value={kind}>{#each KINDS as [one, name] (one)}<option value={one}>{name}</option>{/each}</select></Field>
    {#if open.length}<Field label={w.epicOf}><select bind:value={into}><option value={0}>{w.noEpic}</option>{#each open as e (e.number)}<option value={e.number}>{e.name}</option>{/each}</select></Field>{/if}
    <Field label={w.text} why={w.textWhy}><textarea bind:value={text} rows="5"></textarea></Field>
  </form>
  {#if failed}<Trouble title={w.notMade} why={failed} />{/if}
  {#snippet actions()}
    <Button full type="submit" form={id} {busy} disabled={!title.trim()}>{w.make}</Button>
    <Button onclick={() => onclose(0)}>{w.cancel}</Button>
  {/snippet}
</Sheet>

<style>
  form { display: grid; gap: var(--s4); margin-bottom: var(--s3); }
</style>
