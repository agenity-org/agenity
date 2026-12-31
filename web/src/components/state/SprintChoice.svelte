<!--
  SprintChoice: how long the sprints of a project are, or that it has none. Only they change with it: points, burn-down and
  the date of the end know nothing of them (docs/adr/0035, 26). What was measured here is said beside it.

    team
    is        lib/sprints.js, as it is now
    onclose
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { askAgain } from '../../lib/courses.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import { wants } from '../../lib/sprints.js';
  import { untrack } from 'svelte';
  import { w as words } from '../../words/index.js';

  let { team, is, onclose } = $props();
  const w = words.sprint, id = $props.id();
  const was = untrack(() => (is.off ? 0 : is.hours));
  let hours = $state(was || is.hours), busy = $state(false), failed = $state('');

  async function keep() {
    if (hours === was) { onclose(); return; }
    busy = true;
    failed = '';
    try {
      await wants(team, hours);
      askAgain(team);
      flash(w.since(hours));
      onclose();
    } catch (e) { failed = e.message; } finally { busy = false; }
  }
</script>

<Sheet title={w.chooseTitle} small {onclose} data-testid="sprint-choice">
  <p>{w.about}</p>
  <fieldset>
    <legend class="heard">{w.length}</legend>
    {#each w.lengths as [n, name, why] (n)}
      <label><input type="radio" name={id} value={n} bind:group={hours} aria-describedby={`${id}-${n}`} /><span><b>{name}</b><span class="why" id={`${id}-${n}`}>{why}</span></span></label>
    {/each}
  </fieldset>
  <p class="why">{is.fits ? w.fits(is.fits) : w.notMeasured}</p>
  {#if failed}<Trouble title={w.notChanged} why={failed} />{/if}
  {#snippet actions()}<Button full {busy} onclick={keep}>{words.settings.save}</Button><Button onclick={onclose}>{words.parts.cancel}</Button>{/snippet}
</Sheet>

<style>
  p { margin: 0 0 var(--s3); }
  fieldset { margin: 0 0 var(--s3); padding: 0; border: 0; }
  label { display: flex; align-items: flex-start; gap: var(--s3); min-height: var(--size-tap); padding: var(--s2) 0; border-top: 1px solid var(--line); cursor: pointer; }
  input { flex: 0 0 auto; width: 20px; height: 20px; margin: 2px 0 0; }
  b { display: block; font-weight: var(--w-strong); }
  .why { font-size: var(--small); color: var(--soft); }
</style>
