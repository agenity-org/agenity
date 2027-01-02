<!--
  Row: one thing of a list (it stands in Rows). With `onclick` or `href` the row opens the thing; what can be done with it
  besides stands in `tail` or under it in `children`, never inside of what opens it.

    title     its name
    says      what came of it, in its own words: at most two lines
    more      what one reads second
    clip      `more` stays one line
    onclick, href   opens it
    current   the page shows it now
    lead      what stands before it: a face
    tail      what stands behind it: a number, a small picture, a button
-->
<script>
  let { title, says = '', more = '', clip = false, onclick = undefined, href = undefined, current = false, lead, tail, children, ...rest } = $props();
</script>

<li class="row" class:current>
  <div class="line">
    <svelte:element this={href ? 'a' : onclick ? 'button' : 'div'} role={href || !onclick ? undefined : 'button'} class="body" class:opens={href || onclick} {href} type={onclick && !href ? 'button' : undefined} aria-current={current ? 'true' : undefined} data-leads={href || onclick ? '' : undefined} {onclick} {...rest}>
      {#if lead}<span class="lead">{@render lead()}</span>{/if}
      <span class="words"><b>{title}</b>{#if says}<span class="says">{says}</span>{/if}{#if more}<span class="more" class:clip>{more}</span>{/if}</span>
    </svelte:element>
    {#if tail}<div class="tail">{@render tail()}</div>{/if}
  </div>
  {#if children}<div class="under">{@render children()}</div>{/if}
</li>

<style>
  .row { border-top: 1px solid var(--line); padding: var(--row-pad, var(--s1)) 0; } /* settings/Set.svelte has them closer together */
  .row:first-child { border-top: 0; }
  .line { display: flex; align-items: center; gap: var(--s3); }
  .body { flex: 1; min-width: 0; display: flex; align-items: center; gap: var(--s3); min-height: 52px; padding: var(--row-in, var(--s2)) 0; border: 0; background: none; color: inherit; text-align: start; text-decoration: none; }
  .opens { cursor: pointer; }
  @media (hover: hover) { .opens:hover b { text-decoration: underline; text-underline-offset: 3px; } }
  .current { background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  .current .line { padding-inline: var(--s4) var(--s2); }
  .words { min-width: 0; display: grid; gap: 2px; overflow-wrap: anywhere; }
  .more { font-size: var(--small); color: var(--soft); }
  .says { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; }
  .clip { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .lead { flex: 0 0 auto; }
  .tail { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s2); }
  .under { padding-bottom: var(--s2); }
</style>
