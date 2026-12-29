// Which microphone hears the person and which speaker they hear. The choice stays in this browser,
// because each computer has other ones. A choice that is not there gives way to the standard.
const KEY = { audioinput: "ws-microphone", audiooutput: "ws-speaker" };
const CLEAR = { echoCancellation: true, noiseSuppression: true, autoGainControl: true, channelCount: 1 };

/** What a person chose: { id, name }, both empty for the standard one. */
export function chosen(kind) {
  try { const { id, name } = JSON.parse(localStorage.getItem(KEY[kind])); return { id: id || "", name: name || "" }; } catch { return { id: "", name: "" }; }
}
export function choose(kind, { id = "", name = "" } = {}) {
  try { if (id) localStorage.setItem(KEY[kind], JSON.stringify({ id, name })); else localStorage.removeItem(KEY[kind]); } catch {}
}

/**
 * The devices of one kind: { all: [{ id, name }], standard }, standard is the name of the one that
 * the browser takes by itself. A browser names them only once it may use the microphone; before
 * that there are none here.
 */
export async function devicesOf(kind) {
  const some = ((await navigator.mediaDevices?.enumerateDevices?.().catch(() => [])) ?? []).filter((d) => d.kind === kind && d.label);
  const all = some.filter((d) => !["default", "communications"].includes(d.deviceId)).map((d) => ({ id: d.deviceId, name: d.label }));
  const usual = some.find((d) => d.deviceId === "default")?.label ?? "";
  return { all, standard: all.find((d) => usual.endsWith(d.name))?.name ?? usual };
}

/** The ID that the chosen device has now, "" for the standard one. A browser can give new IDs. */
export async function idOf(kind) {
  const { id, name } = chosen(kind);
  if (!id) return "";
  const { all } = await devicesOf(kind);
  return (all.find((d) => d.id === id) ?? all.find((d) => d.name === name))?.id ?? (all.length ? "" : id);
}

/** Opens the chosen microphone, and the standard one when that is not there. */
export async function microphone() {
  const open = (more) => navigator.mediaDevices.getUserMedia({ audio: { ...CLEAR, ...more } });
  const id = await idOf("audioinput");
  if (!id) return open();
  try { return await open({ deviceId: { exact: id } }); } catch (e) { if (e?.name === "NotAllowedError") throw e; return open(); }
}

/** The name of the microphone that a stream comes from. */
export const nameOf = (stream) => (stream.getAudioTracks()[0]?.label ?? "").replace(/^Default - /, "");

/** Lets a sound come from the chosen speaker. Not every browser can. */
export async function throughSpeaker(context) {
  if (!context.setSinkId) return;
  const id = await idOf("audiooutput");
  if (id !== (context.sinkId || "")) await context.setSinkId(id).catch(() => {});
}
export const canChooseSpeaker = () => !!globalThis.AudioContext && "setSinkId" in AudioContext.prototype;

/**
 * Whether what this browser itself turns into text can come from a chosen microphone. Otherwise it
 * always takes the standard one. A browser that cannot do it does not say so, so its version counts
 * (developer.mozilla.org, SpeechRecognition.start, parameter audioTrack).
 */
export function canHearChosen(agent = navigator.userAgent) {
  if (/Android|Mobile/.test(agent)) return false;
  const [, name, version] = /(Chrome|Firefox)\/(\d+)/.exec(agent) ?? [];
  return name === "Chrome" ? version >= 135 : version >= 160;
}
