<!--
  ContinueWith: a person gives the work of an agent to another model or program, or lets it go on in another place.
  What there is, and why something cannot be used now, says the daemon. What happens stands above the button, in the name of the agent.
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

  let { session, onclose } = $props();
  const s = untrack(() => session), name = s.name; // the choice is about the agent as it was when the person asked
  const stands = isStopped(s) || s.exited || s.live === false;
  let view;
  let items = $state.raw(null);
  let picked = $state(-1);
  let trouble = $state('');
  let waits = $state(false);

  const some = (...all) => all.filter(Boolean).join(' · ');
  readOnto(name).then(({ got, trouble: why }) => {
    const role = got?.role;
    items = [
      ...(role ? [{ ...role, asRole: true, name: 'As its role says', model: role.name, about: some(role.name, role.paid ? 'costs per use' : `on ${role.from}`), group: 'Without your choice' }] : []),
      ...(got?.options ?? []).map((o) => ({
        ...o, model: o.name, id: o.model, about: some(o.paid && `${o.from}, with ${o.runs}`, o.now && (stands ? 'it ran on this' : 'it runs on this now'), o.untried && UNTRIED),
        group: o.paid ? PAID : `On your subscription ${o.from}, with ${o.runs}`,
      })),
      ...(got?.places ?? []).map((o) => ({ ...o, place: o.id, model: o.name, about: o.now ? (stands ? 'it ran here' : 'it runs here now') : '', group: 'The same model, somewhere else' })),
    ].map((o) => ({ ...o, why: o.why && timesHere(o.why) }));
    picked = items.findIndex((o) => o.now && !o.asRole && !o.place);
    trouble = why || '';
  });

  const o = $derived(items?.[picked]);
  const called = $derived(calledOf(name, true));
  const what = $derived.by(() => {
    if (!o) return '';
    if (o.place) {
      if (o.now) return s.continues?.place ? `${called} stays where it is and goes on with its work.` : '';
      return `${stands ? `${called} starts there` : `${called} finishes what it is doing and goes on there`}, with the same model, tickets and chat. ${o.stays ?? ''} If it does not start there, it goes on where it is.`;
    }
    if (o.now) return o.asRole ? `${called} stays on ${o.model}, and your choice no longer counts.` : s.continues ? `${called} stays on ${o.model} and goes on with its work.` : '';
    const goesOn = stands ? `${called} starts on ${o.model}, and goes on from its tickets and its commits.`
      : agentHalt(s) ? `${called} cannot write a note now. So it goes on as ${o.model} from its tickets and its commits.`
      : chatOf(name)?.lead ? `${called} writes down where everything stands. ${o.model} reads that, and then leads in its place, with the same name, plan and helpers.`
      : `${called} finishes what it is doing, writes down where it is, and goes on as ${o.model} on the same branch with the same tickets.`;
    return `${goesOn}${s.where ? ' It gets a new container there. Its files come along, also those in no commit, and only what programs make again, as node_modules, does not.' : ''} If ${o.model} does not start, ${called} stays as it is.`;
  });

  async function choose() {
    waits = true;
    trouble = await continueWith(name, o.place ? { place: o.place } : { ...o, model: o.id });
    waits = false;
    if (!trouble && o.place) return view.close(o.now ? `${called} stays where it is.` : `${called} moves soon.`);
    if (!trouble) view.close(o.now ? `${called} stays on ${o.model}.` : stands ? `${called} starts on ${o.model}.` : `${called} goes on as ${o.model} soon.`);
  }
</script>

<ChooseModel bind:this={view} bind:picked {items} {trouble} {what} {onclose}
  title={`Continue ${called} with …`}
  intro="Its name, its role, its files and your chat stay."
  none="Nothing is connected that it could go on with."
  notes={items?.some((x) => x.untried) ? ['“Not tried yet” means: we have not measured this model at such work. You can use it.'] : []}
  yes={o?.place ? (o.now ? 'Stay there' : 'Move it there') : o ? (o.now ? `Stay on ${o.model}` : `Continue with ${o.model}`) : 'Continue'}
  ready={!!what && !waits} onyes={choose} />
