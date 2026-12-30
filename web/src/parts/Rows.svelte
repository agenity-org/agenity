<!-- Rows: a list of Row. `label` says of what, where no heading stands above it. -->
<script>
  let { label = undefined, children, ...rest } = $props();
</script>

<ul role="list" aria-label={label} {...rest}>{@render children()}</ul>

<style>
  ul { list-style: none; margin: 0; padding: 0; }
</style>
