import { Stack, ThemeProvider, usePathname, useRouter } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import * as splash from 'expo-splash-screen';
import { useEffect, useMemo, useState } from 'react';
import { Appearance, AppState, Platform, View } from 'react-native';
import { GestureHandlerRootView } from 'react-native-gesture-handler';
import { KeyboardProvider } from 'react-native-keyboard-controller';
import { Follows } from '../parts/Follows';
import { Cover, Locked } from '../parts/Locked';
import { SHEET } from '../parts/Sheet';
import { listen } from '../coming';
import { liked, useLiked } from '../liked';
import { begin, isShut, state, toBack, toFront, useApp } from '../store';
import { useLetters } from '../letters';
import { theirs, useLook } from '../theme';
import { closed } from '../closed';
import { backToTalk, leaveTalk, stopTalk } from '../voice/talk';

splash.preventAutoHideAsync().catch(() => {});
begin();

const FORGETS = 60_000; // so long the app may be away and is still open

export default function Root() {
  const c = useLook(), router = useRouter(), path = usePathname(), { look } = useLiked();
  const phase = useApp((a) => a.phase);
  const [locked, lock] = useState(() => liked.get().lock && state().phase === 'ready');

  const [shut, setShut] = useState(isShut);
  const [covered, cover] = useState(false); // the system takes a picture of the app for its list

  const letters = useLetters();
  const theme = useMemo(() => theirs(c), [c]);
  useEffect(() => { if (letters) splash.hideAsync().catch(() => {}); }, [letters]);
  useEffect(() => {
    let away = 0;
    const end = AppState.addEventListener('change', (is) => {
      cover(is !== 'active' && liked.get().lock);
      if (is === 'active') { if (away && Date.now() - away > FORGETS && liked.get().lock) lock(true); away = 0; toFront(); setShut(false); backToTalk(); }
      if (is === 'background') { away = Date.now(); if (!leaveTalk()) toBack(); }
    });
    return () => end.remove();
  }, []);
  // A link can lead to any page, and before a phone is connected only this one is of use.
  useEffect(() => { if (phase === 'new' && path !== '/phone') router.replace('/phone'); }, [phase, path]);
  useEffect(listen, []);
  useEffect(() => closed.onEnd(() => stopTalk()), []);
  useEffect(() => { if (Platform.OS !== 'web') Appearance.setColorScheme(look || 'unspecified'); }, [look]); // the bar at the foot, the keyboard and the questions of the system

  if (shut) return null;
  return (
    <GestureHandlerRootView style={{ flex: 1 }}>
    <KeyboardProvider>
     <ThemeProvider value={theme}>
      <StatusBar style={c.dark ? 'light' : 'dark'} />
      <Follows />
      <View style={{ flex: 1, backgroundColor: c.ground }}>
        <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: c.ground } }}>
          <Stack.Screen name="index" options={{ animation: 'none' }} />
          <Stack.Screen name="(tabs)" options={{ animation: 'none' }} />
          <Stack.Screen name="state" />
          <Stack.Screen name="inbox/[id]" />
          <Stack.Screen name="artifact/[id]" />
          <Stack.Screen name="more" />
          <Stack.Screen name="chat/[name]" />
          <Stack.Screen name="settings" />
          <Stack.Screen name="filter" options={SHEET} />
          <Stack.Screen name="whom" options={SHEET} />
          <Stack.Screen name="ticket" options={SHEET} />
          <Stack.Screen name="sprint" options={SHEET} />
          <Stack.Screen name="source" options={SHEET} />
          <Stack.Screen name="own" options={SHEET} />
          <Stack.Screen name="sentence" />
          <Stack.Screen name="project/[name]" />
          <Stack.Screen name="room/[name]" />
          <Stack.Screen name="live" options={{ presentation: 'fullScreenModal', animation: 'fade' }} />
          <Stack.Screen name="phone" options={{ presentation: 'fullScreenModal', animation: 'fade', gestureEnabled: phase === 'ready' }} />
        </Stack>
        {locked ? <Locked onopen={() => lock(false)} /> : covered ? <Cover /> : null}
      </View>
     </ThemeProvider>
    </KeyboardProvider>
    </GestureHandlerRootView>
  );
}
