import type { ExpoConfig } from 'expo/config';
import { LOOKS } from '../../web/src/lib/look.js';
import { withNothingOfThisMachine } from './machine.ts';
import { version } from './package.json';
import { withNobodyToReportTo } from './quiet.ts';

const { light, dark } = LOOKS;

// Each of these is what the phone shows a person when it asks them the first time.
const CAMERA = 'The camera reads the code that Agenity shows on your computer.';
const MICROPHONE = 'Speak with Agenity and with your agents.';
const SPEECH = 'What you say is turned into text, so that your agents can read it.';
const FACE = 'Only you can open your conversations.';
const NETWORK = 'When your Agenity is in the same network, the phone talks to it directly.';

// A phone takes a newer app only with a higher number: 0.33.0 is 33000.
const [major, minor, patch] = version.split('.').map(Number);
const NUMBER = major * 1_000_000 + minor * 1_000 + patch;

const config: ExpoConfig = {
  name: 'Agenity',
  slug: 'agenity',
  version,
  scheme: 'agenity',
  orientation: 'default',
  userInterfaceStyle: 'automatic',
  icon: './assets/icon.png',
  backgroundColor: light.ground,
  ios: {
    bundleIdentifier: 'org.agenity.app',
    buildNumber: process.env.IOS_BUILD_NUMBER || String(NUMBER), // ios-build.sh gives each package its own
    supportsTablet: true,
    infoPlist: {
      NSLocalNetworkUsageDescription: NETWORK,
      CADisableMinimumFrameDurationOnPhone: true,
      // Sound while one speaks with the screen off, and a look now and then for what calls the person (docs/adr/0038).
      UIBackgroundModes: ['audio', 'fetch'],
      BGTaskSchedulerPermittedIdentifiers: ['org.agenity.look'], // as in Closed.swift
    },
  },
  android: {
    package: 'org.agenity.app',
    versionCode: NUMBER,
    adaptiveIcon: { foregroundImage: './assets/icon-front.png', monochromeImage: './assets/icon-front.png', backgroundColor: light.sun },
    allowBackup: false, // the key of a phone is for this phone alone
    softwareKeyboardLayoutMode: 'resize',
    permissions: ['android.permission.INTERNET', 'android.permission.ACCESS_NETWORK_STATE'],
    // Libraries ask for these, and the app needs none of them.
    blockedPermissions: ['android.permission.SYSTEM_ALERT_WINDOW', 'android.permission.READ_EXTERNAL_STORAGE', 'android.permission.WRITE_EXTERNAL_STORAGE'],
  },
  web: { bundler: 'metro', output: 'single' }, // for the tests of the screens only
  plugins: [
    ['expo-router', { asyncRoutes: false }],
    ['expo-splash-screen', { image: './assets/icon-front.png', imageWidth: 132, backgroundColor: light.sun, dark: { image: './assets/splash-dark.png', backgroundColor: dark.ground } }],
    ['expo-font', { fonts: ['Regular', 'SemiBold', 'ExtraBold'].map((weight) => `./assets/fonts/Archivo-${weight}.ttf`) }],
    // With false here the text of the next line goes too, and iOS ends an app that opens the microphone without one.
    ['expo-camera', { cameraPermission: CAMERA, recordAudioAndroid: false, microphonePermission: MICROPHONE }],
    ['expo-speech-recognition', { microphonePermission: MICROPHONE, speechRecognitionPermission: SPEECH }],
    // It plays only while one speaks, and never records. What an iPhone needs for that behind a dark screen stands above.
    ['expo-audio', { microphonePermission: MICROPHONE, recordAudioAndroid: false, enableBackgroundPlayback: false }],
    ['expo-local-authentication', { faceIDPermission: FACE }],
    ['expo-secure-store', { configureAndroidBackup: false, faceIDPermission: FACE }],
    ['expo-build-properties', { android: { minSdkVersion: 26 }, ios: { deploymentTarget: '17.0' } }],
  ],
  experiments: { typedRoutes: false },
};

export default withNobodyToReportTo(withNothingOfThisMachine(config));
