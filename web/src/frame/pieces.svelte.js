// The large parts of the page that not every view needs: the terminal, the settings, the way to begin. Each is a file of its own, which is
// fetched when a place needs it, and before that while the page rests.
const FROM = {
  watch: () => import('./Watch.svelte'),
  agent: () => import('./Agent.svelte'),
  settings: () => import('../components/ws/WsSettings.svelte'),
  begin: () => import('../components/setup/Begin.svelte'),
};
let got = $state.raw({});

/** The component, or undefined while it is not here. */
export const piece = (name) => got[name];
export async function fetchPiece(name) {
  const it = (await FROM[name]()).default;
  if (!got[name]) got = { ...got, [name]: it };
}
/** All of them, one after another, once the page has nothing else to do. Returns what ends that. */
export function fetchAll() {
  const rest = window.requestIdleCallback ?? ((call) => setTimeout(call, 400)), names = Object.keys(FROM);
  let ends = false;
  const next = async () => {
    const name = names.shift();
    if (ends || !name) return;
    await fetchPiece(name).catch(() => {}); // the place says it, if it still cannot be fetched then
    rest(next);
  };
  rest(next);
  return () => { ends = true; };
}
