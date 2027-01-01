<!--
  Shapes: the scores of each project beside those of the others (docs/adr/0047). The name leads to the page that says why each score is what it is.

    projects   their numbers, from the daemon
-->
<script>
  import Spider from '../state/Spider.svelte';
  import Panel from './Panel.svelte';
  import { open, to } from '../../lib/here.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { fewOf } from '../../lib/scores.js';
  import { w as words } from '../../words/index.js';
  let { projects } = $props();
  const w = words.home.numbers, names = words.scores.axis;
  const href = (name) => to('home', 'quality', '', { project: name });
  const axes = (p) => (p.scores ?? []).map((s) => ({ axis: s.axis, score: s.score ?? null, few: fewOf(s) }));
</script>

<p class="says">{w.scoresOf}</p>
<div class="panels" data-testid="shapes">
  {#each projects as p (p.name)}
    {@const its = axes(p)}
    <Panel title={projectName(p.name)} href={href(p.name)}>
      {#if its.some((a) => a.score !== null)}
        <Spider axes={its} {names} onopen={() => open(href(p.name))} />
        <ul class="heard">{#each its as a (a.axis)}<li>{names[a.axis]}: {a.score ?? w.scoreNone}{#if a.score !== null && a.few !== null}, {words.scores.few(a.few)}{/if}</li>{/each}</ul>
      {:else}<p>{p.trouble ? w.trouble[p.trouble] : w.noScores}</p>{/if}
    </Panel>
  {/each}
</div>

<style>
  .says { margin-bottom: var(--s3); color: var(--soft); }
  .panels { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 21rem), 1fr)); gap: var(--s4); }
</style>
