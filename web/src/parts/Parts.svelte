<!--
  Parts: every part in every state, for whoever builds a view. Its page is /parts/; tests/look.spec.ts measures it and takes
  its picture. What stands here is made up, as nothing in Agenity itself is.
-->
<script>
  import Badge from './Badge.svelte';
  import Bar from './Bar.svelte';
  import Button from './Button.svelte';
  import Card from './Card.svelte';
  import Empty from './Empty.svelte';
  import Face from './Face.svelte';
  import Field from './Field.svelte';
  import Find from './Find.svelte';
  import Fold from './Fold.svelte';
  import KindSign from './KindSign.svelte';
  import Menu from './Menu.svelte';
  import MessageSign from './MessageSign.svelte';
  import Of from './Of.svelte';
  import Popover from './Popover.svelte';
  import ProjectMark from './ProjectMark.svelte';
  import Row from './Row.svelte';
  import Rows from './Rows.svelte';
  import SayBox from './SayBox.svelte';
  import Sheet from './Sheet.svelte';
  import Side from './Side.svelte';
  import Switch from './Switch.svelte';
  import Tabs from './Tabs.svelte';
  import Tile from './Tile.svelte';
  import Tiles from './Tiles.svelte';
  import Trouble from './Trouble.svelte';
  import WaitStrip from './WaitStrip.svelte';
  import Waiting from './Waiting.svelte';
  import { LOOKS } from '../lib/look.js';

  let look = $state(''), place = $state('b'), open = $state('one');
  let sheet = $state(''), menu = $state(null);
  let text = $state(''), said = $state([]), pressed = $state(0), reads = $state(true);
  let picked = $state(''), tab = $state('open'), asked = $state(''), kind = $state(''), pop = $state(null), aside = $state(false);
  const paint = (id) => { if (id) document.documentElement.dataset.theme = id; else delete document.documentElement.dataset.theme; };
  const MENU = [
    { label: 'Continue with …', icon: 'reload', onpick: () => (picked = 'continue') },
    { label: 'Open the terminal', icon: 'terminal', onpick: () => (picked = 'terminal') },
    { label: 'Start again', disabled: true },
    null,
    { label: 'Show its costs', checked: true, onpick: () => (picked = 'costs') },
    { label: 'Delete ann', icon: 'close', danger: true, onpick: () => (picked = 'delete') },
  ];
  const LONG = 'Donaudampfschifffahrtsgesellschaftskapitän orders bread for the whole crew, and nobody has thought of a title that is shorter than this one';
</script>

<main class="parts">
  <header data-on="sun">
    <h1>39 of 60 points proven</h1>
    <p>Every part of the page, in every state. The rules are in docs/adr/0034.</p>
    <div class="some"><Button full>The main thing</Button><Button>Another one</Button></div>
  </header>

  <div class="columns">
    <section>
      <h2>Look</h2>
      <Switch label="Look" bind:value={look} options={[{ id: '', label: 'As the device' }, { id: 'light', label: 'Light' }, { id: 'dark', label: 'Dark' }]} onchange={paint} />
      <div class="colours">
        {#each Object.keys(LOOKS.light) as name (name)}<span><i style:background="var(--{name})"></i>{name}</span>{/each}
      </div>
      <p>What one reads. <small>What one reads second.</small> <strong class="red">What needs this person.</strong> <strong class="sea">What is in work.</strong></p>
    </section>

    <section data-testid="tabs">
      <h2>Tabs, and how much waits</h2>
      <Tabs label="Made up" value={tab} tabs={[{ id: 'open', label: 'Open', href: '#open', count: 12 }, { id: 'asked', label: 'I asked', href: '#asked' }, { id: 'done', label: 'Done', href: '#done' }]} />
      <WaitStrip n={12} href="#open" items={[{ id: 'a', kind: 'question', title: 'Which bank account gets the payments?', href: '#a' }, { id: 'b', kind: 'approval', title: 'May I send the price list?', href: '#b' }, { id: 'c', kind: 'task', title: LONG, href: '#c' }]} />
      <Find value={asked} label="Look for a ticket" onfind={(t) => (asked = t)} lists={[{ label: 'Kind', value: kind, options: [{ id: '', label: 'Every kind' }, { id: 'bug', label: 'Bugs' }], onchange: (id) => (kind = id) }]} />
      <p>{asked ? `Looks for “${asked}”` : 'Looks for nothing'}{kind ? `, only ${kind}` : ''}</p>
    </section>

    <section data-testid="signs">
      <h2>Signs</h2>
      <div class="some">{#each ['story', 'bug', 'test', 'text', 'research', 'epic'] as k (k)}<KindSign kind={k} type={k} named />{/each}</div>
      <div class="some">{#each ['question', 'approval', 'task', 'reply', 'look', 'news'] as k (k)}<MessageSign kind={k} named />{/each}</div>
      <div class="some"><ProjectMark name="shop" /><ProjectMark name="blog" /><Face person name="Ada Lovelace" letters="AL" /><Face name="ann" /></div>
      <Of n={12} all={44} unit={(n) => `${n} points`} label="The sprint" />
      <Of n={12} unit={(n) => `${n} points`} label="Nobody has said how much it is" />
    </section>

    <section data-testid="tiles">
      <h2>Tile</h2>
      <Tiles label="Made up">
        <Tile title="A forge" more="forge.example.com" state="Connected" tone="good" href="#git" />
        <Tile title="A long name" more={LONG} state="Rests until noon" tone="warn" onclick={() => (picked = 'tile')} />
        <Tile title="A search" more="Nobody has set it up" state="Not reached" tone="bad" />
      </Tiles>
      <div class="some"><Button onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); pop = { x: r.left, y: r.bottom + 6 }; }}>What is new</Button><Button onclick={() => (aside = true)}>Beside the list</Button></div>
    </section>

    <section data-testid="buttons">
      <h2>Button</h2>
      <div class="some">
        <Button full onclick={() => (pressed += 1)}>Main thing</Button><Button onclick={() => (pressed += 1)}>Another one</Button><Button full sun>Agenity’s own</Button>
        <Button sign="plus">With a sign</Button><Button aria-pressed="true">Pressed</Button><Button disabled>Not now</Button><Button full disabled>Not now</Button>
        <Button full busy onclick={() => (pressed += 100)}>Saving …</Button><Button href="#there">Goes somewhere</Button><Button sign="close" label="Close" />
        <Button quiet>Quiet</Button><Button quiet disabled>Quiet, not now</Button><Button danger>Takes away</Button>
      </div>
      <p>The Git server does not answer. <Button quiet>Try again</Button> It stands in a sentence.</p>
      <p><small data-testid="pressed">Pressed {pressed} times</small></p>
      <div data-on="ink" class="on some"><Button full sun>18:00</Button><Button>20:00</Button><Button disabled>Later</Button></div>
    </section>

    <section>
      <h2>Rows <Badge count={2} /></h2>
      <Rows label="The team">
        <Row title="Tech lead" more="Leads the team" onclick={() => {}}>{#snippet lead()}<i class="face">T</i>{/snippet}{#snippet tail()}<Badge count={120} />{/snippet}</Row>
        <Row title="Developer 1" more="Writes the Arabic menu, right to left, and compares it with the list of the baker" clip onclick={() => {}} current>{#snippet lead()}<i class="face">D</i>{/snippet}{#snippet tail()}<Button sign="more" label="More for Developer 1" />{/snippet}</Row>
        <Row title={LONG} more="Only to read" />
        <Row title="Prices are shown with tax" more="Usual for shops where people walk in.">{#snippet children()}<Button>Take back</Button>{/snippet}</Row>
      </Rows>
    </section>

    <section>
      <h2>Cards</h2>
      <Card ask title="Which bank account gets the payments?">Only you have it. “Pay by card” stands still until then, everything else goes on.{#snippet actions()}<Button full sun>Connect the account</Button><Button>Later</Button>{/snippet}</Card>
      <div class="cards">
        <Card title="Order bread and choose a time" onclick={() => {}}>Story, 8 points</Card>
        <Card title="Pay by card" needs onclick={() => {}}>Waits for you</Card>
        <Card title={LONG}>Only to read</Card>
      </div>
    </section>

    <section>
      <h2>Settings</h2>
      <Fold title="Its model and its limits" says="Opus 5.6" open={open === 'one'} onopen={(on) => (open = on ? 'one' : '')}>
        <Field label="Model" why="Another model counts from the next start."><select><option>Opus 5.6</option><option>{LONG}</option></select></Field>
        <Field label="What one session may cost" trouble="Write a number."><input value="much" /></Field>
        <Field label="Address" code><input placeholder="https://models.example.com/v1" /></Field>
        <Field label="Its rules"><textarea rows="2" placeholder="For example: write tests first."></textarea></Field>
      </Fold>
      <Fold mark="2" title="What it was told" says={LONG} open={open === 'two'} onopen={(on) => (open = on ? 'two' : '')}>Build the shop.</Fold>
      <Fold title="Keys of this installation" says="None" open={open === 'three'} onopen={(on) => (open = on ? 'three' : '')}>Nothing yet.</Fold>
    </section>

    <section>
      <h2>Switch</h2>
      <Switch label="Where it runs" bind:value={place} options={[{ id: 'a', label: 'The cluster' }, { id: 'b', label: 'My computer' }, { id: 'c', label: 'Company' }]} />
      <p><small data-testid="place">Chosen: {place}</small></p>
      <h2>Bar</h2>
      <Bar label="Memory" part={1.1 / 4} says="1.1 of 4 GB" />
      <Bar label="Claude, first plan" part={0.91} says="91%" more="Handed over at 12:00, free again at 17:00" needs />
      <Bar label="Nothing yet" part={0} says="0 of 60 points" />
    </section>

    <section>
      <h2>Nothing, waiting, trouble</h2>
      <Empty title="No tickets yet">Say what you want, and the lead cuts it into tickets.{#snippet action()}<Button full>Say what you want</Button>{/snippet}</Empty>
      <Waiting what="the board" rows={2} />
      <Trouble title="The board could not be shown" why="The Git server does not answer." onagain={() => new Promise((r) => setTimeout(r, 900))} />
    </section>

    <section>
      <h2>Write and speak</h2>
      <SayBox bind:value={text} label="Message to Agenity" placeholder="Say what you want" onsend={(t) => (said = [...said, t])}>{#snippet voice()}<Button full sun sign="wave" label="Talk aloud" />{/snippet}</SayBox>
      <SayBox label="Message to ann" placeholder="Agenity speaks" onstop={reads ? () => (reads = false) : undefined} stopLabel="Stop reading" testid="reads" />
      <p><small data-testid="said">Sent: {said.join(' | ')}</small></p>
    </section>

    <section>
      <h2>What lies over the page</h2>
      <div class="some">
        <Button onclick={() => (sheet = 'ticket')}>Open a sheet</Button><Button onclick={() => (sheet = 'question')}>Ask something</Button>
        <Button sign="more" label="More for ann" aria-haspopup="menu" onclick={(e) => { const b = e.currentTarget.getBoundingClientRect(); menu = { x: b.left, y: b.bottom + 4 }; }} />
      </div>
      <p><small data-testid="picked">{picked}</small></p>
    </section>
  </div>
  {#if pop}<Popover label="What is new" at={pop} onclose={() => (pop = null)}><p>Nothing waits for you.</p><Button href="#open">To the Inbox</Button></Popover>{/if}
  <Side open={aside} title="One thing" kicker="Story #7" onclose={() => (aside = false)}><p>What belongs to one thing of a list stands beside it.</p></Side>
</main>

{#if sheet === 'ticket'}
  <Sheet kicker="Ticket 3, Story" title="Order bread and choose a time" onclose={() => (sheet = '')}>
    <p><strong>Proven when:</strong> A customer orders two breads for tomorrow at 9 and gets a confirmation.</p>
    {#each { length: 14 } as _, i (i)}<h3 class="gap">Part {i + 1}</h3><p>What stands here is longer than a phone is high, and it scrolls under its name.</p>{/each}
    {#snippet actions()}<Button full onclick={() => (sheet = '')}>Good</Button>{/snippet}
  </Sheet>
{:else if sheet}
  <Sheet small title="Delete ann?" onclose={() => (sheet = '')}>
    <p>What it has saved stays on its branch.</p>
    {#snippet actions()}<Button onclick={() => (sheet = '')}>Cancel</Button><Button full onclick={() => (sheet = '')}>Delete ann</Button>{/snippet}
  </Sheet>
{/if}
{#if menu}<Menu label="ann" items={MENU} at={menu} onclose={() => (menu = null)} />{/if}

<style>
  .parts { height: 100%; overflow-y: auto; }
  header { padding: var(--s4) var(--size-side) var(--s5); display: grid; gap: var(--s2); }
  .columns { display: grid; gap: var(--s6); padding: var(--s5) var(--size-side) var(--s6); }
  section { display: grid; gap: var(--s3); align-content: start; }
  .some { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .on { padding: var(--s4); }
  .colours { display: flex; flex-wrap: wrap; gap: var(--s2) var(--s3); font-size: var(--small); }
  .colours i { display: inline-block; width: 18px; height: 18px; margin-inline-end: 6px; vertical-align: -4px; box-shadow: 0 0 0 1px var(--edge); }
  small { font-size: var(--small); color: var(--soft); }
  .red { color: var(--red); } .sea { color: var(--sea); }
  .face { display: grid; place-items: center; width: 44px; height: 44px; border: 2px solid var(--ink); border-radius: 50%; background: var(--sun); color: var(--on-sun); font-style: normal; font-weight: var(--w-head); }
  .cards { display: grid; gap: var(--s2); padding: var(--s3); background: var(--tint); }
  .gap { margin: var(--s4) 0 var(--s1); }
  @media (min-width: 760px) { .columns { grid-template-columns: repeat(2, minmax(0, 1fr)); padding-inline: var(--size-sideWide); } header { padding-inline: var(--size-sideWide); } }
  @media (min-width: 1240px) { .columns { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
</style>
