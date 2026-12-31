<!--
  WsItselfModel: on which model Agenity itself answers. It offers what is connected, as the daemon says it: the models
  of the subscriptions, and those that cost per use with what an answer costs.
  onclose(words)   it is closed; words say what was changed, '' when nothing was
-->
<script>
  import ChooseModel, { PAID } from './ChooseModel.svelte';
  import { UNTRIED, chooseModel, costOf, readItself } from '../../lib/itself.svelte.js';

  import words from '../../words/works.js';

  const w = words.itself;
  let { onclose } = $props();
  let view;
  let options = $state.raw(null);
  let picked = $state(-1);
  let trouble = $state('');
  let waits = $state(false);

  const aboutOf = (o) => [!o.program && o.from, costOf(o.about_usd), o.usual && w.usual, o.untried && UNTRIED].filter(Boolean).join(' · ');
  readItself().then(({ got, trouble: why }) => {
    const all = got?.options ?? [];
    options = [...all.filter((o) => o.program), ...all.filter((o) => !o.program)]
      .map((o) => ({ ...o, about: aboutOf(o), group: o.program ? w.subscription(o.from, o.runs) : PAID }));
    picked = options.findIndex((o) => o.chosen);
    trouble = why || '';
  });

  async function choose() {
    const o = options[picked];
    if (o.chosen) return view.close();
    waits = true;
    trouble = await chooseModel(o);
    waits = false;
    if (!trouble) view.close(w.said(o.name));
  }
</script>

<ChooseModel bind:this={view} bind:picked {onclose} {trouble} items={options}
  title={w.title}
  intro={w.why}
  none={w.nothing}
  notes={[
    ...(options?.some((o) => o.untried) ? [w.untriedWhy] : []),
    w.more,
  ]}
  yes={w.yes} ready={picked >= 0 && !waits} onyes={choose} />
