<!-- Tiles: `Tile`s in as many columns as there is room for. `label` says of what, where no heading stands above them. -->
<script>
  let { label = undefined, children } = $props();
</script>

<div class="tiles" role={label ? 'group' : undefined} aria-label={label}>{@render children()}</div>

<style>
  .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(17rem, 100%), 1fr)); gap: var(--s3); }
</style>
