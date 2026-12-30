// For the tests of the screens in a browser: what a phone would do is noted.
const does = { may: true, on: null as null | { quiet: boolean }, awake: false };
(globalThis as any).closedTest = does;
export const closed = {
  can: true,
  async may() { return does.may; },
  on(_connection: string, quiet: boolean) { does.on = { quiet }; },
  off() { does.on = null; },
  stayAwake() { does.awake = true; },
};
