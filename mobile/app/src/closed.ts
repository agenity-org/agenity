// For the tests of the screens in a browser: what a phone would do is noted.
const does = { may: true, atOnce: true, on: null as null | { quiet: boolean }, awake: false, count: 0, stays: null as null | { title: string; newest: string }, heard: [] as { chats: string; partner: string }[], ends: () => {} };
(globalThis as any).closedTest = does;
export const closed = {
  can: true,
  get atOnce() { return does.atOnce; },
  async may() { return does.may; },
  on(_connection: string, quiet: boolean) { does.on = { quiet }; },
  off() { does.on = null; },
  stayAwake() { does.awake = true; },
  count(questions: number) { does.count = questions; },
  stays(title: string, newest: string) { does.stays = { title, newest }; },
  hears(chats: string, partner: string) { does.heard.push({ chats, partner }); },
  onEnd(hear: () => void) { does.ends = hear; return () => { does.ends = () => {}; }; },
};
