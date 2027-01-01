<!--
  MessageSign: what a message wants of this person: an answer, a yes, some work, a look, or nothing at all.

    kind    question, approval, task, reply (or answer), look or news
    named   the name stands beside the sign
-->
<script>
  import Icon from '../components/Icon.svelte';
  import { w } from '../words/index.js';
  let { kind = 'news', named = false } = $props();
  const is = $derived(Object.hasOwn(w.parts.messages, kind) ? kind : 'news'), name = $derived(w.parts.messages[is]);
</script>

<span class="message {is}" title={named ? undefined : name}><i><Icon name={is === 'approval' ? 'approve' : is === 'answer' ? 'reply' : is} size={18} /></i>{#if named}<span>{name}</span>{:else}<span class="heard">{name}</span>{/if}</span>

<style>
  .message { flex: 0 0 auto; display: inline-flex; align-items: center; gap: var(--s2); font-size: var(--small); font-weight: var(--w-strong); color: var(--ink); }
  i { display: grid; place-items: center; width: 32px; height: 32px; border-radius: var(--round-s); background: var(--tint); color: var(--soft); }
  .question i { background: var(--sun); color: var(--on-sun); }
  .approval i { background: var(--warn-wash); color: var(--warn); }
  .task i { background: var(--tint); color: var(--sea); }
  .look i { background: var(--good-wash); color: var(--good); }
</style>
