<!--
  LinkBox: a link that lets somebody in, for as long as it is on the screen: nobody can read it again later.

    link     { id, link, onlyHere, until, name, mine }; mine: it is for another device of whoever looks
    onback   it is taken back
    onclose
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { w } from '../../words/index.js';
  let { link, busy = false, onback, onclose } = $props();
  const p = w.people;
  let copied = $state('');
  const until = $derived(new Date(link.until).toLocaleString([], { weekday: 'long', hour: '2-digit', minute: '2-digit' }));
  async function copy() { const text = link.link; try { await navigator.clipboard.writeText(text); copied = text; } catch { copied = ''; } }
</script>

<div class="link" data-testid="people-link">
  <Field label={link.mine ? p.openThere : p.sendTo(link.name)} why={p.linkWhy(until, link.mine ? p.you : link.name)}>
    <input type="text" readonly value={link.link} onfocus={(e) => e.currentTarget.select()} />
  </Field>
  {#if !link.mine}<p>{p.trust}</p>{/if}
  {#if link.onlyHere}<p>{p.onlyHere[0]}<code>--public-url</code>{p.onlyHere[1]}</p>{/if}
  <div class="acts">
    <Button full onclick={copy}>{copied === link.link ? p.copied : p.copy}</Button>
    <Button {busy} onclick={onback}>{p.takeItBack}</Button>
    <Button onclick={onclose}>{p.close}</Button>
  </div>
</div>

<style>
  .link { max-width: 44rem; padding: var(--s4); border-radius: var(--round); background: var(--tint); }
  p { margin: var(--s2) 0 0; color: var(--soft); font-size: var(--small); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); margin-block-start: var(--s3); }
</style>
