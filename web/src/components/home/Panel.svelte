<!--
  Panel: one picture of the numbers with what it answers above it, and the answer in a few words at the right.

    title     the question or the name
    href      where the name leads, when it does
    state     the answer: "10 behind"
    tone      good, late (after the plan) or bad (it does not end)
    children  the picture and its sentence
-->
<script>
  let { title, href = '', state = '', tone = '', children, ...rest } = $props();
  const id = $props.id();
</script>

<section class="panel" aria-labelledby={id} {...rest}>
  <div class="head"><h2 {id}>{#if href}<a {href}>{title}</a>{:else}{title}{/if}</h2>{#if state}<b class={tone}>{state}</b>{/if}</div>
  {@render children?.()}
</section>

<style>
  .panel { --bar: var(--burn, var(--ink)); --bar-high: 10px; --bar-round: 5px; display: flex; flex-direction: column; gap: var(--s3); min-width: 0; padding: var(--s4) var(--s5); border-radius: 18px; background: var(--tint); }
  .panel :global(p) { font-size: var(--small); color: var(--soft); }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: var(--s1) var(--s3); }
  h2 { min-width: 0; font-size: var(--small); font-weight: var(--w-strong); color: var(--soft); overflow-wrap: anywhere; }
  a { display: inline-flex; align-items: center; min-width: var(--size-tap); min-height: var(--size-tap); color: var(--ink); font-size: var(--name); }
  b { font-variant-numeric: tabular-nums; }
  .good { color: var(--good); }
  .late { color: var(--warn); }
  .bad { color: var(--red); }
  @media (max-width: 600px) { .panel { padding: var(--s4); } }
  @media (forced-colors: active) { .panel { border: 1px solid; } }
</style>
