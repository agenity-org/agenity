<!--
  DeviceChoice: which microphone hears the person, or which speaker they hear (lib/devices.js).

  Props:
    kind          audioinput or audiooutput
    look          anything that changes when it is worth looking again, as after the permission
    onchange()    after a choice
-->
<script>
  import { onMount } from "svelte";
  import { choose, chosen, devicesOf, idOf } from "../../lib/devices.js";

  let { kind, look = "", onchange = () => {} } = $props();
  let all = $state([]), standard = $state(""), id = $state(""), missing = $state("");

  async function load() {
    const some = await devicesOf(kind), now = await idOf(kind);
    ({ all, standard } = some);
    id = now;
    missing = chosen(kind).id && !now ? chosen(kind).name || "Your choice" : "";
  }
  $effect(() => { look; load(); });
  onMount(() => {
    const media = navigator.mediaDevices;
    media?.addEventListener?.("devicechange", load);
    return () => media?.removeEventListener?.("devicechange", load);
  });
  function take(e) {
    id = e.currentTarget.value;
    missing = "";
    choose(kind, all.find((d) => d.id === id));
    onchange();
  }
</script>

{#if all.length}
  <label>{kind === "audioinput" ? "Microphone" : "Speaker"}
    <select value={id} onchange={take}>
      <option value="">Standard{standard ? `: ${standard}` : ""}{missing ? ` (${missing} is not there)` : ""}</option>
      {#each all as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
    </select>
  </label>
{/if}

<style>
  label { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 0.2rem 0.5rem; max-width: 100%; }
  select { font: inherit; min-height: 32px; max-width: min(20rem, 100%); padding: 0.3rem 0.6rem; border-radius: 6px; cursor: pointer; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong); }
  select:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  @media (max-width: 700px) { select { min-height: 40px; } }
</style>
