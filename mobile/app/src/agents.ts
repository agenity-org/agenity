// How an agent is at this moment, in the words of the page, for every place of the app that shows one.
import { agentHalt } from '../../../web/src/lib/agentHalt.js';
import frame from '../../../web/src/words/frame.js';
import type { Chat } from './store';
import { w } from './words';

/** needs: what only the person can do for it, '' for nothing. says: what it does, '' where nothing is to be said. */
export type Now = { needs: string; says: string; works: boolean };
export const isOff = (c: Chat) => c.state === 'stopped' || c.state === 'ended';
export const nowOf = (c: Chat): Now => ({
  needs: c.needs ? agentHalt({ halt: { kind: c.needs } }) : c.state === 'off' ? w.chat.off(c.why) : '', works: c.state === 'works',
  says: c.state === 'works' ? frame.works : c.state === 'stopped' ? frame.stopped : c.state === 'ended' ? frame.ended : c.state === 'starts' ? w.agents.starts : '',
});
