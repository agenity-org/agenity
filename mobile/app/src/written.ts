// What the person has begun to write and not sent, in whatever field it stands: a message, an answer. Another screen with the
// same field goes on with it. It is gone with the app, and when the phone is connected with another Agenity.
import { useCallback, useSyncExternalStore } from 'react';
import { itself, state, subscribe as onStore, useApp } from './store';

const texts = new Map<string, string>(), ears = new Set<() => void>();
const tell = () => { for (const ear of ears) ear(); };
const subscribe = (ear: () => void) => { ears.add(ear); return () => { ears.delete(ear); }; };
let whom = '';
onStore(() => { if (state().phase === 'new' && (texts.size || whom)) { texts.clear(); whom = ''; tell(); } });

/** of: the name of the agent, or another name for where it stands. */
export function useDraft(of: string): [string, (text: string) => void] {
  const text = useSyncExternalStore(subscribe, () => texts.get(of) ?? '', () => '');
  return [text, useCallback((is: string) => { if (is) texts.set(of, is); else texts.delete(of); tell(); }, [of])];
}

/** With whom the field at the foot of the places speaks: Agenity itself, until they choose somebody else. '' where there is nobody. */
export function useWhom() {
  const chats = useApp((a) => a.chats), asked = useSyncExternalStore(subscribe, () => whom, () => '');
  return chats?.some((c) => c.name === asked) ? asked : itself(chats)?.name ?? '';
}
export function speakWith(name: string) { whom = name; tell(); }
