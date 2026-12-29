/**
 * The camera reads a code with a library of Google, on the phone. That library also sends numbers
 * about its use to Google. Without the part that knows the way there, it has nobody to send them to.
 */
import { AndroidConfig, type ConfigPlugin, withAndroidManifest } from 'expo/config-plugins';

const WAY = 'com.google.android.datatransport.runtime.backends.TransportBackendDiscovery';

export const withNobodyToReportTo: ConfigPlugin = (config) =>
  withAndroidManifest(config, (android) => {
    AndroidConfig.Manifest.ensureToolsAvailable(android.modResults);
    const app = AndroidConfig.Manifest.getMainApplicationOrThrow(android.modResults);
    app.service = [...(app.service ?? []).filter((s) => s.$['android:name'] !== WAY), { $: { 'android:name': WAY, 'tools:node': 'remove' } } as any];
    return android;
  });
