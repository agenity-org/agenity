import core from '../../modules/agenity-core';
import type { Line, State } from './line';

let ends: { remove(): void }[] = [];
const quiet = () => { for (const end of ends) end.remove(); ends = []; };

export const line: Line = {
  isCode: (link) => core.isCode(link),
  connect: (link, name) => core.connect(link, name),
  giveUp: () => core.giveUp(),
  open(connection, heard) {
    quiet();
    ends = [
      core.addListener('state', (e) => heard.state(e.state as State, e.why)),
      core.addListener('news', (e) => heard.news(e.kind, e.data)),
    ];
    core.open(connection);
  },
  ask: (method, path, body) => core.ask(method, path, body),
  picture: (path) => core.picture(path),
  sound: (path, kind, body, most, before = '') => core.sound(path, kind, before, body, Math.round(most)),
  sleep: (newest) => core.sleep(newest),
  wake: () => core.wake(),
  close() { quiet(); core.close(); },
};
