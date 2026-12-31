// What calls the person while nobody looks at the app (docs/adr/0022, 0038). Android lets the app wait for it itself
// (Closed.kt). An iPhone lets it wait for half a minute, and then look now and then (Closed.swift).
import { PermissionsAndroid, Platform } from 'react-native';
import core from '../modules/agenity-core';

const iPhone = Platform.OS === 'ios';
export const closed = {
  can: true,
  /** It rings at once, however long the app has been closed. */
  atOnce: !iPhone,
  /** Asks the person whether the app may show notes. */
  async may() { return iPhone ? core.mayTell() : Number(Platform.Version) < 33 || (await PermissionsAndroid.request('android.permission.POST_NOTIFICATIONS')) === 'granted'; },
  on: (connection: string, quiet: boolean) => core.tell(connection, quiet),
  off() { core.tellNoMore(); },
  stayAwake() { if (!iPhone) core.askToStayAwake(); },
  /** The number at the icon. Android has none of its own: there each note brings it. */
  count(questions: number) { if (iPhone) core.count(questions); },
  /** One speaks on while nobody sees the app. Its line stays open, so the app itself says what it hears. */
  stays(title: string, newest: string) { if (iPhone) core.stays(title, newest); },
  hears(chats: string, partner: string) { if (iPhone) core.hears(chats, partner); },
  /** Somebody has ended that on its note. */
  onEnd(hear: () => void) { const end = core.addListener('ends', hear); return () => end.remove(); },
};
