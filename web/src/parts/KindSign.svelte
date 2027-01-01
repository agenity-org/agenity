<!--
  KindSign: which kind of ticket this is, the same sign and colour on every page.

    kind    story, bug, test, text, research or epic
    type    the word of the ledger, where it says more than the kind does: it is the name then
    named   the name stands beside the sign
-->
<script>
  import Icon from '../components/Icon.svelte';
  import { w } from '../words/index.js';
  let { kind = 'story', type = '', named = false } = $props();
  const is = $derived(Object.hasOwn(w.parts.kinds, kind) ? kind : 'story'), name = $derived(type || w.parts.kinds[is]);
</script>

<span class="kind {is}" title={named ? undefined : name}><Icon name={is} size={18} />{#if named}<span>{name}</span>{:else}<span class="heard">{name}</span>{/if}</span>

<style>
  .kind { flex: 0 0 auto; display: inline-flex; align-items: center; gap: var(--s1); font-size: var(--small); font-weight: var(--w-strong); }
  .story { color: var(--good); }
  .bug { color: var(--red); }
  .test { color: var(--sea); }
  .text { color: var(--id-purple); }
  .research { color: var(--warn); }
  .epic { color: var(--ink); }
</style>
