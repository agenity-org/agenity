// The safe place of the phone: the keychain, or what Android has for it. Nothing in it leaves the phone.
import * as store from 'expo-secure-store';

const how = { keychainAccessible: store.WHEN_UNLOCKED_THIS_DEVICE_ONLY };
export const safe = {
  get: (key: string) => { try { return store.getItem(key, how); } catch { return null; } },
  set: (key: string, value: string) => store.setItem(key, value, how),
  remove: (key: string) => store.deleteItemAsync(key, how).catch(() => {}),
};
