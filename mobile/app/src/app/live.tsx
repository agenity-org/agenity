// The conversation aloud, over the whole screen: who one speaks with, what is heard and said. It is dark in both looks.
import { activateKeepAwakeAsync, deactivateKeepAwake } from 'expo-keep-awake';
import { useRouter, type Href } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import { useEffect, useRef } from 'react';
import { Pressable, ScrollView, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { feel } from '../feel';
import { Button } from '../parts/Button';
import { Missing } from '../parts/Missing';
import { Text } from '../parts/Text';
import { Wave } from '../parts/Wave';
import { itself, useApp } from '../store';
import { On, SIZE, SPACE, styles } from '../theme';
import { backToAgenity, mute, partner, stopTalk, tap, useTalk } from '../voice/talk';
import { w } from '../words';

const useStyles = styles((c) => ({
  all: { flex: 1, backgroundColor: c.ground, gap: SPACE[4] }, side: { paddingHorizontal: SIZE.side },
  words: { flexGrow: 1, justifyContent: 'center', gap: SPACE[5], paddingHorizontal: SIZE.side }, one: { gap: SPACE[2] }, open: { opacity: 0.65 },
  wave: { minHeight: 96, justifyContent: 'center' }, middle: { alignItems: 'center' },
  foot: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'center', gap: SPACE[3], paddingHorizontal: SIZE.side }, half: { flexGrow: 1, flexBasis: 130, maxWidth: 220 },
}));

export default function Live() { return <On surface="night"><StatusBar style="light" /><Screen /></On>; }
function Screen() {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const t = useTalk();
  const above = useApp((a) => itself(a.chats)?.name);
  const gone = useRef(false);
  const close = () => { if (gone.current) return; gone.current = true; if (router.canGoBack()) router.back(); else router.replace('/chats'); };
  /** Ends it, and goes on at another place. */
  const goTo = (where: Href) => { close(); stopTalk(); router.navigate(where); };
  useEffect(() => { if (!t.agent) close(); }, [t.agent]);
  useEffect(() => {
    const on = activateKeepAwakeAsync('live').catch(() => {}); // the screen stays on while one talks
    return () => { stopTalk(); on.then(() => deactivateKeepAwake('live')).catch(() => {}); };
  }, []);
  const does: keyof typeof w.live.does = t.muted && t.does !== 'speaks' ? 'muted' : t.lack && t.does === 'rests' ? 'lacks' : t.does;
  return (
    <View style={[s.all, { paddingTop: edge.top + SPACE[4], paddingBottom: edge.bottom + SPACE[4] }]}>
      <View style={s.side}><Text of="name" role="heading">{partner(t)}</Text><Text soft role="status" testID="live-does">{w.live.does[does]}</Text></View>
      <ScrollView contentContainerStyle={s.words}>
        {t.heard ? <View style={s.one}><Text of="small" soft>{w.live.you}</Text><Text of="aloud" testID="live-heard" style={t.open && s.open}>{t.heard}</Text></View> : null}
        {t.says ? <View style={s.one}><Text of="small" soft>{partner(t)}</Text><Text of="aloud">{t.says}</Text></View> : null}
        {t.lack ? <Missing what={t.lack} onagain={tap} onwrite={() => goTo({ pathname: '/chat/[name]', params: { name: t.agent } })} onlanguage={() => goTo('/settings/language')} /> : null}
        {t.note ? <Text of="small" soft testID="live-note">{t.note}</Text> : null}
        {t.trouble ? <Text role="alert">{t.trouble}</Text> : null}
      </ScrollView>
      {t.live && above && t.agent !== above ? <View style={s.middle}><Button onPress={backToAgenity}>{w.live.back}</Button></View> : null}
      <Pressable role="button" aria-label={t.does === 'speaks' ? w.live.interrupt : w.live.listen} style={s.wave} onPress={() => { feel.tap(); tap(); }} testID="live-wave"><Wave t={t} /></Pressable>
      <View style={s.foot}>
        <View style={s.half}><Button wide sign={t.muted ? 'muted' : 'mic'} label={t.muted ? w.live.unmuteLong : w.live.muteLong} onPress={() => mute(!t.muted)}>{t.muted ? w.live.unmute : w.live.mute}</Button></View>
        <View style={s.half}><Button wide label={w.live.endLong} onPress={() => stopTalk()}>{w.live.end}</Button></View>
      </View>
    </View>
  );
}
