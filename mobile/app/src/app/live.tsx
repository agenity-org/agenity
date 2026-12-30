// The live conversation, over the whole screen: who one speaks with, what is heard and said.
import { activateKeepAwakeAsync, deactivateKeepAwake } from 'expo-keep-awake';
import { useRouter } from 'expo-router';
import { useEffect } from 'react';
import { Pressable, ScrollView, Text, View } from 'react-native';
import Animated, { useAnimatedStyle, useReducedMotion, useSharedValue, withRepeat, withSequence, withTiming } from 'react-native-reanimated';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { feel } from '../feel';
import { Round } from '../parts/basics';
import { Icon } from '../parts/Icon';
import { itself, useApp } from '../store';
import { styles } from '../theme';
import { backToAgenity, mute, partner, stopTalk, tap, useTalk, type Talk } from '../voice/talk';

const useStyles = styles((c) => ({
  all: { flex: 1, backgroundColor: c.ground, alignItems: 'center' },
  head: { alignItems: 'center', gap: 4, paddingHorizontal: 24 }, who: { color: c.text, fontSize: 20, fontWeight: '700' }, does: { color: c.quiet, fontSize: 16 },
  middle: { flex: 1, alignSelf: 'stretch', alignItems: 'center', justifyContent: 'center' }, orbBox: { width: 220, height: 220, alignItems: 'center', justifyContent: 'center' },
  ring: { position: 'absolute', width: 160, height: 160, borderRadius: 80, backgroundColor: c.blue }, orb: { width: 160, height: 160, borderRadius: 80, backgroundColor: c.blue, alignItems: 'center', justifyContent: 'center' }, still: { backgroundColor: c.line2 },
  words: { alignSelf: 'stretch', height: 180, flexGrow: 0 }, wordsIn: { flexGrow: 1, justifyContent: 'flex-end', paddingHorizontal: 28, gap: 10 },
  bubble: { alignSelf: 'center', maxWidth: '100%', backgroundColor: c.mine, borderRadius: 20, paddingHorizontal: 15, paddingVertical: 9 }, open: { opacity: 0.65 }, heard: { color: c.text, fontSize: 17, lineHeight: 24 }, says: { color: c.text, fontSize: 21, lineHeight: 29, fontWeight: '600', textAlign: 'center' }, note: { color: c.quiet, fontSize: 14, lineHeight: 20, textAlign: 'center' }, trouble: { color: c.bad, fontSize: 16, lineHeight: 22, textAlign: 'center' },
  back: { minHeight: 44, justifyContent: 'center', paddingHorizontal: 16 }, backText: { color: c.link, fontSize: 16, fontWeight: '600' },
  foot: { flexDirection: 'row', justifyContent: 'center', gap: 40, paddingTop: 14 }, one: { alignItems: 'center', gap: 6 }, label: { color: c.quiet, fontSize: 13 },
}));
const SAYS: Record<Talk['does'], string> = { listens: 'Listening', thinks: 'Thinking', speaks: 'Tap to interrupt', rests: 'Tap to go on', stopped: '' };

export default function Live() {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const t = useTalk();
  const above = useApp((a) => itself(a.chats)?.name);
  useEffect(() => { if (!t.agent) { if (router.canGoBack()) router.back(); else router.replace('/chats'); } }, [t.agent]);
  useEffect(() => {
    const on = activateKeepAwakeAsync('live').catch(() => {}); // the screen stays on while one talks
    return () => { stopTalk(); on.then(() => deactivateKeepAwake('live')).catch(() => {}); };
  }, []);
  const says = t.muted ? 'Your microphone is off' : SAYS[t.does];
  return (
    <View style={[s.all, { paddingTop: edge.top + 24, paddingBottom: edge.bottom + 20 }]}>
      <View style={s.head}><Text style={s.who} role="heading">{partner(t)}</Text><Text style={s.does} role="status" testID="live-does">{says}</Text></View>
      <View style={s.middle}>
        <Pressable role="button" aria-label={t.does === 'speaks' ? 'Interrupt' : 'Listen again'} onPress={() => { feel.tap(); tap(); }} testID="live-orb"><Orb t={t} /></Pressable>
      </View>
      <ScrollView style={s.words} contentContainerStyle={s.wordsIn}>
        {t.heard ? <View style={[s.bubble, t.open && s.open]} testID="live-heard"><Text style={s.heard}>{t.heard}</Text></View> : null}
        {t.says ? <Text style={s.says}>{t.says}</Text> : null}
        {t.note ? <Text style={s.note} testID="live-note">{t.note}</Text> : null}
        {t.trouble ? <Text style={s.trouble} role="alert">{t.trouble}</Text> : null}
      </ScrollView>
      {t.live && above && t.agent !== above ? <Pressable role="button" style={s.back} onPress={backToAgenity}><Text style={s.backText}>Back to Agenity</Text></Pressable> : null}
      <View style={s.foot}>
        <View style={s.one}><Round icon={t.muted ? 'mute' : 'mic'} label={t.muted ? 'Switch the microphone on' : 'Switch the microphone off'} size={64} ground={t.muted ? s.c.text : s.c.chip} color={t.muted ? s.c.ground : s.c.text} onPress={() => mute(!t.muted)} /><Text style={s.label}>{t.muted ? 'Off' : 'Mute'}</Text></View>
        <View style={s.one}><Round icon="close" label="End the conversation" size={64} ground={s.c.bad} color={s.c.dark ? '#1b0b0b' : '#ffffff'} onPress={() => stopTalk()} /><Text style={s.label}>End</Text></View>
      </View>
    </View>
  );
}

/** It grows with the voice of the person, breathes while somebody speaks, and is quiet while nobody listens. */
function Orb({ t }: { t: Talk }) {
  const s = useStyles(), still = useReducedMotion();
  const loud = useSharedValue(0), breath = useSharedValue(0);
  const rests = t.muted || t.does === 'rests' || t.does === 'stopped';
  useEffect(() => { loud.value = withTiming(t.does === 'listens' && !rests ? t.level : 0, { duration: 110 }); }, [t.level, t.does, rests]);
  useEffect(() => {
    const long = t.does === 'speaks' ? 480 : 1100;
    breath.value = (t.does === 'speaks' || t.does === 'thinks') && !still ? withRepeat(withSequence(withTiming(1, { duration: long }), withTiming(0, { duration: long })), -1) : withTiming(0);
  }, [t.does, still]);
  const ring = useAnimatedStyle(() => ({ opacity: 0.18, transform: [{ scale: 1 + loud.value * 0.36 + breath.value * 0.2 }] }));
  const orb = useAnimatedStyle(() => ({ transform: [{ scale: 1 + loud.value * 0.08 + breath.value * 0.04 }] }));
  return (
    <View style={s.orbBox}>
      <Animated.View style={[s.ring, rests && s.still, ring]} />
      <Animated.View style={[s.orb, rests && s.still, orb]}><Icon name={t.does === 'speaks' ? 'stop' : t.muted ? 'mute' : 'wave'} size={64} color={rests ? s.c.text : s.c.onBlue} /></Animated.View>
    </View>
  );
}
