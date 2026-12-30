<!--
  Shown: the files that came with something to look at, over the page: one of them large, and all of them to
  download. An agent wrote them, so they stand in the frame that can do nothing (ws/WsPreview.svelte).

  Props:
    title     what it is
    files     [{ name, size }]
    at        the address of the first one without its number: /api/v1/for-you/<id>/files/
    first     the number of the one that is open first
    onclose
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { w } from '../../words/index.js';
  import WsPreview from '../ws/WsPreview.svelte';
  import { lyingOf } from './files.js';

  let { title, files, at, first = 0, onclose } = $props();
  const t = w.home;
  const all = $derived(lyingOf(files));
  let open = $state(untrack(() => first));
</script>

<Sheet {title} {onclose} data-testid="shown">
  {#if all[open]?.shows}<div class="large">{#key open}<WsPreview address={(id) => at + id} file={all[open]} lying={all} />{/key}</div>{/if}
  <Rows label={t.files(all.length)}>
    {#each all as f, n (f.id)}
      <Row title={f.path} more={t.bytes(f.size)} current={f.shows && n === open} onclick={f.shows ? () => { open = n; } : undefined}>
        {#snippet tail()}<Button sign="load" label={t.download(f.path, t.bytes(f.size))} href={at + f.id} download={f.path.split('/').pop()} />{/snippet}
      </Row>
    {/each}
  </Rows>
</Sheet>

<style>
  .large { display: flex; flex-direction: column; min-height: min(56dvh, 34rem); margin-bottom: var(--s3); }
</style>
