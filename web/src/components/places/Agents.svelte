<!-- Agents: what holds for all of them: how many of one lead work at once, whether it asks first, and what each of them hears about this place. -->
<script>
  import Field from '../../parts/Field.svelte';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import Set from '../settings/Set.svelte';
  const all = w.more.runtime;
  let globalMd = $state('');
  let runtimeErr = $state('');
  let together = $state(null); // helpers of one lead at the same time
  let togetherSays = $state('');
  async function saveTogether(e) {
    togetherSays = '';
    try {
      together = (await ask('/setup', 'PUT', { together: Math.trunc(Number(e.currentTarget.value)) || 0 })).together;
      togetherSays = all.togetherSaved;
    } catch (e) { togetherSays = e?.message || String(e); }
  }
  let asks = $state(false); // a lead waits for a yes before bigger work
  let asksSays = $state('');
  async function saveAsks(e) {
    const box = e.currentTarget;
    asksSays = '';
    try {
      asks = (await ask('/setup', 'PUT', { ask_first: box.checked })).ask_first;
      asksSays = asks ? all.asksOn : all.asksOff;
    } catch (e) { box.checked = asks; asksSays = e?.message || String(e); }
  }
  let house = $state(null); // what every agent hears about this place: { about, installation, tools }
  let aboutSays = $state('');
  async function saveAbout(e) {
    aboutSays = '';
    try {
      house = await ask('/setup', 'PUT', { about: e.currentTarget.value });
      aboutSays = all.aboutSaved;
    } catch (e) { aboutSays = e?.message || String(e); }
  }
  async function loadRuntime() {
    runtimeErr = '';
    try {
      globalMd = (await ask('/runtime/global-md').catch(() => null))?.body || '';
      house = await ask('/setup');
      together = house.together;
      asks = !!house.ask_first;
    } catch (e) { runtimeErr = e?.message || String(e); }
  }
  $effect(() => { loadRuntime(); });
</script>

<Set>
  {#if runtimeErr}<p class="bad" role="alert">{runtimeErr}</p>{/if}
  {#if together !== null}
    <div class="field">
      <Field label={all.together}><input type="number" min="1" max="50" step="1" value={together} onchange={saveTogether} /></Field>
      <p class="says" role="status">{togetherSays || all.togetherWhy}</p>
    </div>
    <div class="field">
      <label class="tick"><input type="checkbox" checked={asks} onchange={saveAsks} aria-describedby="asks-about" /> {all.asks}</label>
      <p class="says" id="asks-about" role="status">{asksSays || all.asksWhy}</p>
    </div>
  {/if}
  {#if house}
    <div class="field">
      <Field label={all.about}><textarea rows="5" value={house.about ?? ''} onchange={saveAbout} placeholder={all.aboutExample}></textarea></Field>
      <p class="says" role="status">{aboutSays || all.aboutWhy}</p>
    </div>
    {#if house.installation || house.tools?.length}
      <div class="field">
        <div class="field-label">{all.hears(house.tools)}</div>
        {#if house.installation}<pre class="codeblock">{house.installation}</pre>{/if}
      </div>
    {/if}
  {/if}
  {#if globalMd}
    <div class="field">
      <div class="field-label">{all.house} <span class="fs-val">~/.claude/CLAUDE.md</span></div>
      <pre class="codeblock">{globalMd}</pre>
      <p class="says">{all.houseWhy}</p>
    </div>
  {/if}
</Set>
