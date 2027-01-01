<!--
  Sign: the picture of a connector, as its file brings it, and the first letter of its name where it has none. For the eye alone: the name stands beside it.

    c      the connector
    src    its picture, where it is not added yet
    size   in pixels
-->
<script>
  import { signOf } from '../../lib/connectors.js';
  let { c, src = '', size = 36 } = $props();
  let picture = $state('');
  $effect(() => {
    let gone = false;
    if (src || !c.sign) { picture = src; return; }
    signOf(c).then((at) => { if (!gone) picture = at; });
    return () => { gone = true; };
  });
</script>

<span class="sign" aria-hidden="true" style:--sign="{size}px">{#if picture}<img src={picture} alt="" />{:else}{[...c.name][0]?.toLocaleUpperCase()}{/if}</span>

<style>
  .sign { flex: 0 0 auto; display: grid; place-items: center; width: var(--sign); height: var(--sign); border-radius: calc(var(--sign) * 0.23); background: var(--tint); font-size: calc(var(--sign) * 0.45); font-weight: var(--w-head); line-height: 1; overflow: hidden; }
  img { display: block; width: 100%; height: 100%; object-fit: contain; }
</style>
