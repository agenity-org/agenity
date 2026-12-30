// Messages while the app is closed. Android lets the app wait for them itself (Closed.kt). An iPhone
// lets only its own push service do that, and Agenity has no server for it.
import { PermissionsAndroid, Platform } from 'react-native';
import core from '../modules/agenity-core';

export const closed = {
  can: Platform.OS === 'android',
  /** Asks the person whether the app may show notes. */
  async may() { return Number(Platform.Version) < 33 || (await PermissionsAndroid.request('android.permission.POST_NOTIFICATIONS')) === 'granted'; },
  on: (connection: string, quiet: boolean) => core.tell(connection, quiet),
  off() { if (closed.can) core.tellNoMore(); },
  stayAwake: () => core.askToStayAwake(),
};
