// Whether the phone has a network, as the phone itself says it.
import core from '../modules/agenity-core';

export const net = {
  online: () => core.online(),
  /** Calls when that changes. What it returns ends it. */
  heard(change: (online: boolean) => void) { const one = core.addListener('net', (e) => change(e.online)); return () => one.remove(); },
};
