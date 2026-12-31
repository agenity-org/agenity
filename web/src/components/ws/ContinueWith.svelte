<!--
  ContinueWith: a person gives the work of an agent to another model or program. What there is, and why something
  cannot be used now, says the daemon. What happens stands above the button, in the name of the agent.
  session          the agent
  onclose(words)   it is closed; words say what begins now, '' when nothing does
-->
<script>
  import { untrack } from 'svelte';
  import ChooseModel, { PAID } from './ChooseModel.svelte';
  import { agentHalt, timesHere } from '../../lib/agentHalt.js';
  import { calledOf, chatOf } from '../../lib/chats.svelte.js';
  import { continueWith, readOnto } from '../../lib/continue.svelte.js';
  import { UNTRIED } from '../../lib/itself.svelte.js';
  import { isStopped } from '../../lib/lifecycle.js';
  import words from '../../words/works.js';

  let { session, onclose } = $props();
  const s = untrack(() => session), name = s.name; // the choice is about the agent as it was when the person asked
  const stands = isStopped(s) || s.exited || s.live === false;
  const w = words.continue;
  let view;
  let items = $state.raw(null);
  let picked = $state(-1);
  let trouble = $state('');
  let waits = $state(false);

  const some = (...all) => all.filter(Boolean).join(' · ');
  readOnto(name).then(({ got, trouble: why }) => {
    const role = got?.role;
    items = [
      ...(role ? [{ ...role, asRole: true, name: w.asRole, model: role.name, about: some(role.name, role.paid ? w.perUse : w.on(role.from)), group: w.noChoice }] : []),
      ...(got?.options ?? []).map((o) => ({
        ...o, model: o.name, id: o.model, about: some(o.paid && w.from(o.from, o.runs), o.now && (stands ? w.ranOn : w.runsOn), o.untried && UNTRIED),
        group: o.paid ? PAID : w.subscription(o.from, o.runs),
      })),
    ].map((o) => ({ ...o, why: o.why && timesHere(o.why) }));
    picked = items.findIndex((o) => o.now && !o.asRole);
    trouble = why || '';
  });

  const o = $derived(items?.[picked]);
  const called = $derived(calledOf(name, true));
  const what = $derived.by(() => {
    if (!o) return '';
    if (o.now) return o.asRole ? w.noLonger(called, o.model) : s.continues ? w.stays(called, o.model) : '';
    const goesOn = (stands ? w.starts : agentHalt(s) ? w.noNote : chatOf(name)?.lead ? w.leads : w.helps)(called, o.model);
    return [goesOn, s.where && w.elsewhere, w.ifNot(called, o.model)].filter(Boolean).join(' ');
  });

  async function choose() {
    waits = true;
    trouble = await continueWith(name, { ...o, model: o.id });
    waits = false;
    if (!trouble) view.close((o.now ? w.saidStays : stands ? w.saidStarts : w.saidSoon)(called, o.model));
  }
</script>

<ChooseModel bind:this={view} bind:picked {items} {trouble} {what} {onclose}
  title={w.title(called)}
  intro={w.why}
  none={w.nothing}
  notes={items?.some((x) => x.untried) ? [w.untried] : []}
  yes={o?.now ? w.yesStay(o.model) : w.yes(o?.model)}
  ready={!!what && !waits} onyes={choose} />
