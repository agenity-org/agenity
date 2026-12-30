<!--
  WsItselfModel: on which model Agenity itself answers. It offers what is connected, as the daemon says it: the models
  of the subscriptions, and those that cost per use with what an answer costs.
  onclose(words)   it is closed; words say what was changed, '' when nothing was
-->
<script>
  import ChooseModel, { PAID } from './ChooseModel.svelte';
  import { UNTRIED, chooseModel, costOf, readItself } from '../../lib/itself.svelte.js';

  let { onclose } = $props();
  let view;
  let options = $state.raw(null);
  let picked = $state(-1);
  let trouble = $state('');
  let waits = $state(false);

  const aboutOf = (o) => [!o.program && o.from, costOf(o.about_usd), o.usual && 'the usual one', o.untried && UNTRIED].filter(Boolean).join(' · ');
  readItself().then(({ got, trouble: why }) => {
    const all = got?.options ?? [];
    options = [...all.filter((o) => o.program), ...all.filter((o) => !o.program)]
      .map((o) => ({ ...o, about: aboutOf(o), group: o.program ? `On your ${o.from}, with ${o.runs}` : PAID }));
    picked = options.findIndex((o) => o.chosen);
    trouble = why || '';
  });

  async function choose() {
    const o = options[picked];
    if (o.chosen) return view.close();
    waits = true;
    trouble = await chooseModel(o);
    waits = false;
    if (!trouble) view.close(`Agenity answers on ${o.name} from your next message on.`);
  }
</script>

<ChooseModel bind:this={view} bind:picked {onclose} {trouble} items={options}
  title="On which model does Agenity answer?"
  intro="The choice counts from your next message on. The conversation goes on."
  none="Nothing is connected that Agenity could answer on."
  notes={[
    ...(options?.some((o) => o.untried) ? ['“Not tried yet” means: we have not tested how well this model passes on what you say. You can use it.'] : []),
    'To have more to choose from, connect another subscription, or a source of models that cost per use, under Settings, Accounts.',
  ]}
  yes="Use this model" ready={picked >= 0 && !waits} onyes={choose} />
