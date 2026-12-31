<!--
  StepChanges: a step that is to come instead of one with the same name, and what is different (docs/adr/0059, 1).

    was, is   the two
    all       the answer of GET /api/v1/steps: what the keys and the clusters are called
-->
<script>
  import { lines, others } from '../../lib/stepChanges.js';
  import { w } from '../../words/index.js';

  let { was, is, all } = $props();
  const t = w.steps;
  const from = (k) => t.keyFromWhere(k, all?.keys?.find((one) => one.id === k.from?.id)?.label);
  const named = (s) => ({ ...s, cluster: all?.clusters?.[s.at] });
  const rest = $derived(others(named(was), named(is), t, from)), program = $derived(lines(was.program?.text, is.program?.text));
</script>

<div data-testid="step-changes">
  <p><b>{t.replaces(was.name)}</b> {rest.length || program.length ? t.whatDiffers : t.nothingDiffers}</p>
  {#if rest.length}<dl>{#each rest as o (o.what)}<div><dt>{o.what}</dt><dd>{#if o.was}<del>{o.was}</del>{/if} {#if o.is}<ins>{o.is}</ins>{:else}<b>{t.goneNow}</b>{/if}</dd></div>{/each}</dl>{/if}
  {#if program.length}<p>{t.program}</p><pre>{#each program as l, i (i)}{#if l.gone !== undefined}<del>{`− ${l.gone}\n`}</del>{:else}<ins>{`+ ${l.new}\n`}</ins>{/if}{/each}</pre>{/if}
</div>

<style>
  p { margin: 0 0 var(--s1); overflow-wrap: anywhere; }
  dl { margin: 0 0 var(--s2); }
  dl div { display: grid; grid-template-columns: minmax(6rem, min(35%, 11rem)) minmax(0, 1fr); align-items: baseline; gap: 0 var(--s3); padding: 2px 0; }
  dt { font-size: var(--small); overflow-wrap: anywhere; }
  dd { margin: 0; overflow-wrap: anywhere; }
  del, ins { display: block; text-decoration: none; }
  dd del { color: var(--soft); text-decoration: line-through; }
  dd ins, pre ins { font-weight: var(--w-strong); }
  pre { margin: 0 0 var(--s2); padding: var(--s3); max-height: 20rem; overflow: auto; border: 1px solid var(--line); font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }
  pre del { color: var(--soft); }
</style>
