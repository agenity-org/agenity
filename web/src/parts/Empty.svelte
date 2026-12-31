<!--
  Empty: there is nothing here, and that is no fault. It says in one sentence why, or what is missing, and at most one
  button leads on. Never a made-up number in its place.

    title      what there is not: "No tickets yet"
    children   why, or what comes here
    action     the button
-->
<script>
  let { title, children, action, ...rest } = $props();
</script>

<div class="empty" {...rest}>
  <h3>{title}</h3>
  {#if children}<p>{@render children()}</p>{/if}
  {#if action}<div>{@render action()}</div>{/if}
</div>

<style>
  .empty { display: grid; justify-items: start; gap: var(--s2); max-width: 36rem; padding: var(--s4); border-radius: var(--round); background: var(--tint); }
  p { color: var(--soft); }
  div > div { margin-top: var(--s1); }
</style>
