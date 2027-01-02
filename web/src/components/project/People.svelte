<!--
  People: who is in a project, and what each of them may do there (docs/adr/0062). Whoever owns it lets others in, changes what they may, and takes
  them out. Everybody can leave. What each one may do says the daemon (`can`), and it says no when that is not so any more.

    team     the project
    about    what counts for everybody in it is asked, to bind: the sign for it stands in the head of the page
    beside   what stands at the right of its name
-->
<script>
  import { tick } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import { refresh } from '../../lib/live.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { calledBy, needsLink, people } from '../../lib/people.svelte.js';
  import Button from '../../parts/Button.svelte';
  import Face from '../../parts/Face.svelte';
  import Field from '../../parts/Field.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { w } from '../../words/index.js';
  import NewOwner from './NewOwner.svelte';

  let { team, after = null, about = $bindable(false), beside } = $props(); // after: whenever this is another one, the list is read again
  const p = w.people.inProject, id = $props.id();
  const at = $derived(`/teams/${encodeURIComponent(team)}/people`);

  let all = $state.raw(null); // the answer of the daemon
  let error = $state(''), wrong = $state(''), news = $state(''), busy = $state(false);
  let open = $state(''); // what is open: 'in', the ID of a person whose right is changed, or 'out ' and the ID of one who goes
  let may = $state('orders'), whom = $state(''), mail = $state('');
  let told = $state(false), title = $state();

  async function load() {
    try { all = await ask(at); error = ''; } catch (e) { error = e?.message || String(e); }
  }
  $effect(() => { void after; load(); const again = setInterval(load, 30_000); return () => clearInterval(again); });
  $effect(() => onBack(load));

  const decides = $derived(!!all?.can.includes('people.change'));
  const others = $derived(all?.others ?? []), nobodyLeft = $derived(decides && all.how !== 'address' && !others.length);
  const inLine = (...parts) => parts.filter(Boolean).join(' · ');
  const day = (when) => new Date(when).toLocaleDateString([], { day: 'numeric', month: 'short' });
  const time = (when) => new Date(when).toLocaleString([], { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
  // What they have besides: by a group, for everything, or a role that somebody made here.
  const also = (one) => (one.also ?? []).map((is) => p.also(is.role, is.group, is.all)).join(', ');
  const says = (one) => inLine(p.rights[one.may], also(one), one.you && p.you, one.awaited ? (needsLink(one) ? w.users.linkOver : p.notYet) : one.gone ? p.gone : one.by && !one.you ? p.letInBy(one.by, day(one.since)) : p.since(day(one.since)));

  // Who came and went, and who has looked into it without being in it, the newest first.
  const past = $derived([
    ...(all?.looks ?? []).map((l) => ({ at: l.at, says: p.looked(l.name, l.why) })),
    ...(all?.changes ?? []).map((c) => ({ at: c.at, says: happened(c) })),
  ].filter((one) => one.says).sort((a, b) => (a.at < b.at ? 1 : -1)));
  function happened(c) {
    const was = p.was, right = p.rights[c.now]?.toLowerCase();
    if (c.why === 'given') return (c.was ? was.changed : was.given)(c.name, c.who, right);
    if (c.why === 'taken') return !c.who || c.who === c.name ? was.left(c.name) : was.taken(c.name, c.who);
    return was[c.why]?.(c.name);
  }

  function shows(what, right = 'orders') { open = what; may = right; whom = mail = wrong = news = ''; keepsPlace(); }
  // What they pressed can be gone then, and the keyboard is where it leads instead of at the top of the page.
  const keepsPlace = () => tick().then(() => { if (document.activeElement === document.body) (document.getElementById(`${id}-open`) ?? title)?.focus({ preventScroll: true }); });
  async function set(call, says) {
    if (busy) return;
    busy = true; wrong = news = '';
    try { news = says(await call()); open = ''; } catch (e) { wrong = e?.message || String(e); }
    busy = false;
    await load();
    keepsPlace();
    refresh(); // the faces, and what is offered elsewhere
  }
  function letIn(e) {
    e.preventDefault();
    const who = all.how === 'address' ? { mail: mail.trim() } : { who: whom };
    set(() => ask(at, 'POST', { ...who, may }), (got) => (got.waits ? p.comes : p.isIn)(got.name));
  }
  const change = (one) => set(() => ask(at, 'POST', { who: one.id, may }), () => p.isNow(one.name, p.rights[may].toLowerCase()));
  const goes = (one) => set(() => ask(`${at}?who=${encodeURIComponent(one.id)}`, 'DELETE'), () => p.isOut(one.name));
  const takeBack = (one) => set(() => ask(`${at}?mail=${encodeURIComponent(one.mail)}`, 'DELETE'), () => p.notAsked(one.mail));
</script>

{#snippet rights(label)}
  <fieldset>
    <legend>{label}</legend>
    {#each Object.keys(p.rights) as right (right)}
      <label><input type="radio" name="{id}-may" value={right} bind:group={may} aria-describedby="{id}-{right}" /> <span>{p.rights[right]}<small id="{id}-{right}">{p.means[right]}</small></span></label>
    {/each}
  </fieldset>
{/snippet}
{#snippet no()}{#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}{/snippet}

<section aria-labelledby="{id}-title" data-testid="project-people">
  <header>
    <h2 id="{id}-title" tabindex="-1" bind:this={title}>{p.inside(projectName(team))}</h2>
    {#if decides && !nobodyLeft && open !== 'in'}<Button onclick={() => shows('in')}>{p.letIn}</Button>{/if}
    {@render beside?.()}
  </header>
  {#if all}
    {#if decides && open === 'in'}
      <form class="in" id="{id}-open" tabindex="-1" onsubmit={letIn}>
        {#if all.how === 'address'}
          <Field label={p.address} why={p.addressWhy}><input type="email" bind:value={mail} required autocomplete="off" placeholder="grace@example.org" /></Field>
        {:else}
          <Field label={p.who}><select bind:value={whom} required><option value="" disabled>{p.choose}</option>{#each others as o (o.id)}<option value={o.id}>{o.name}</option>{/each}</select></Field>
        {/if}
        {@render rights(p.may)}
        {@render no()}
        <div class="acts"><Button full type="submit" {busy}>{p.yes}</Button><Button onclick={() => shows('')}>{p.keep}</Button></div>
      </form>
    {/if}
    <Rows label={p.title}>
      {#each all.people as one (one.id)}
        {#snippet changes()}<Button quiet label={p.changeOf(one.name)} aria-expanded={open === one.id} onclick={() => (open === one.id ? shows('') : shows(one.id, one.may))}>{p.change}</Button>{/snippet}
        {#snippet lead()}<Face person name={one.name} size={36} />{/snippet}
        {#snippet leaves()}<Button quiet onclick={() => shows(`out ${one.id}`)}>{p.leave}</Button>{/snippet}
        <Row title={one.name} more={says(one)} clip={!one.gone} href={one.gone ? undefined : to('users', 'users', one.id)} {lead} tail={decides && one.may ? changes : one.you && one.may ? leaves : undefined}>
          {#if open === one.id}
            <form id="{id}-open" tabindex="-1" onsubmit={(e) => { e.preventDefault(); change(one); }}>
              {@render rights(one.you ? p.mayYou : p.may)}
              {@render no()}
              <div class="acts">
                <Button full type="submit" {busy} disabled={may === one.may}>{p.save}</Button>
                <Button label={one.you ? undefined : p.takeOutOf(one.name)} onclick={() => shows(`out ${one.id}`)}>{one.you ? p.leave : p.takeOut}</Button>
                <Button onclick={() => shows('')}>{p.keep}</Button>
              </div>
            </form>
          {:else if open === `out ${one.id}`}
            <div id="{id}-open" tabindex="-1" role="group" aria-labelledby="{id}-sure">
              <p class="soft" id="{id}-sure">{one.you ? p.sureLeave : p.sureOut}</p>
              {@render no()}
              <div class="acts"><Button danger {busy} onclick={() => goes(one)}>{one.you ? p.leave : p.takeOut}</Button><Button onclick={() => shows('')}>{p.keep}</Button></div>
            </div>
          {/if}
        </Row>
      {/each}
      {#each all.asked as one (one.mail)}
        {#snippet lead()}<Face person name={one.mail} size={36} />{/snippet}
        {#snippet back()}<Button quiet label={p.takeBackOf(one.mail)} {busy} onclick={() => takeBack(one)}>{p.takeBack}</Button>{/snippet}
        <Row title={one.mail} more={inLine(p.rights[one.may], also(one), p.waits)} clip href={to('users', 'users', one.mail)} {lead} tail={decides && one.may ? back : undefined} />
      {/each}
    </Rows>

    {#if all.pass_on && !decides}<NewOwner {team} ondone={(name) => { news = p.isIn(name); load(); refresh(); }} />{/if}
    {#if !open}{@render no()}{/if}
    <p class="soft" role="status" hidden={!news}>{news}</p>
    {#if past.length}
      <Fold title={p.news} says={`${past[0].says} · ${time(past[0].at)}`} level={3} open={told} onopen={(is) => (told = is)}>
        <Rows label={p.news}>{#each past as one, i (i)}<Row title={one.says} more={time(one.at)} />{/each}</Rows>
      </Fold>
    {/if}
  {:else if error}<Trouble title={p.title} why={error} onagain={load} />
  {:else}<Waiting what={p.what} rows={2} />{/if}
</section>

{#if about}
  <Sheet title={p.about} small onclose={() => (about = false)}>
    {#if nobodyLeft}<p>{p.nobodyLeft} {people().me?.first ? p.newFirst : p.askFirst(calledBy(''))}</p>{/if}
    <p>{p.runs}</p>
  </Sheet>
{/if}

<style>
  header { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s1) var(--s3); margin-bottom: var(--s1); }
  h2 { flex: 1; min-width: min-content; margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); outline: 0; }
  p { margin: 0; max-width: 64ch; }
  .soft { color: var(--soft); }
  .soft, .wrong { margin-block: var(--s2); }
  p + p { margin-top: var(--s3); }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
  form { max-width: 40rem; padding-block: var(--s2); }
  [tabindex='-1'] { outline: 0; }
  .in { margin-block: var(--s2); padding: var(--s4); background: var(--tint); }
  fieldset { margin: var(--s3) 0; padding: 0; border: 0; }
  legend { padding: 0; font-weight: var(--w-strong); }
  label { display: flex; align-items: flex-start; gap: var(--s3); min-height: var(--size-tap); padding: var(--s2) 0; box-sizing: border-box; cursor: pointer; }
  input[type='radio'] { flex: 0 0 auto; width: 20px; height: 20px; margin: 2px 0 0; accent-color: var(--ink); }
  small { display: block; color: var(--soft); font-size: var(--small); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); margin: var(--s2) 0; }
</style>
