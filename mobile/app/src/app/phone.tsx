// A phone comes in with the code that Agenity shows on the computer: with the camera, or by the
// link behind it.
import { CameraView, useCameraPermissions } from 'expo-camera';
import { getStringAsync, hasStringAsync } from 'expo-clipboard';
import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { ActivityIndicator, BackHandler, Platform, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { come, giveUp, leaves, NO_CODE, say, useComing } from '../coming';
import { line } from '../line/line';
import { Button } from '../parts/Button';
import { Icon } from '../parts/Icon';
import { Text } from '../parts/Text';
import { state } from '../store';
import { On, SIZE, SPACE, styles } from '../theme';
import { w } from '../words';

const useStyles = styles((c) => ({
  all: { flexGrow: 1, paddingHorizontal: SPACE[5], gap: SPACE[5], backgroundColor: c.ground }, top: { flex: 1, justifyContent: 'center', gap: SPACE[3], paddingTop: SPACE[6] }, shutFirst: { alignItems: 'flex-start', marginStart: -SPACE[3], marginTop: SPACE[2] },
  mark: { width: 72, height: 72, borderRadius: 36, alignItems: 'center', justifyContent: 'center', backgroundColor: c.sun },
  steps: { gap: SPACE[3], marginTop: SPACE[3] }, step: { flexDirection: 'row', gap: SPACE[3], alignItems: 'flex-start' }, number: { minWidth: 28, minHeight: 28, borderRadius: 14, borderWidth: SIZE.stroke, borderColor: c.ink, alignItems: 'center', justifyContent: 'center' }, words: { flex: 1, paddingTop: 2 },
  foot: { gap: SPACE[2] }, center: { textAlign: 'center' }, goes: { flex: 1, backgroundColor: c.ground, paddingHorizontal: SPACE[5] }, waits: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: SPACE[4] },
}));

export default function Phone() {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const { goes, again, wrong } = useComing();
  const [scans, setScans] = useState(false);
  const [may, ask] = useCameraPermissions();

  useEffect(() => { leaves(); return leaves; }, []);
  useEffect(() => { if (goes) setScans(false); }, [goes]);
  const shut = () => { setScans(false); say(''); };
  // The way back of Android leads out of what goes on here, and not out of the app.
  useEffect(() => {
    if (Platform.OS !== 'android' || !(goes || scans)) return;
    const end = BackHandler.addEventListener('hardwareBackPress', () => { if (goes) giveUp(); else shut(); return true; });
    return () => end.remove();
  }, [goes, scans]);

  async function scan() {
    say('');
    if (may?.granted || (await ask()).granted) setScans(true);
    else say(w.phone.noCamera);
  }
  async function paste() {
    const text = await getStringAsync().catch(() => '');
    if (text) return come(text);
    // An iPhone gives nothing when the person says no. Whether there is a text it says without asking them.
    const there = await hasStringAsync().catch(() => true);
    say(there ? w.phone.noPaste : w.phone.noLink);
  }

  if (goes) return (
    <View style={[s.goes, { paddingTop: edge.top, paddingBottom: edge.bottom + SPACE[4] }]}>
      <View style={s.waits} role="status"><ActivityIndicator size="large" color={s.c.ink} /><Text of="name" style={s.center}>{again ? w.phone.again : w.phone.goes}</Text></View>
      <Button wide onPress={giveUp}>{w.phone.cancel}</Button>
    </View>
  );
  if (scans) return <On surface="night"><Camera wrong={wrong} onshut={shut} /></On>;
  return (
    <ScrollView contentContainerStyle={[s.all, { paddingTop: edge.top, paddingBottom: edge.bottom + SPACE[4] }]}>
      {state().phase === 'ready' ? <View style={s.shutFirst}><Button sign="close" label={w.phone.close} onPress={() => (router.canGoBack() ? router.back() : router.replace('/chats'))} /></View> : null}
      <View style={s.top}>
        <View style={s.mark}><Icon name="wave" size={42} color={s.c.onSun} /></View>
        <Text of="display" role="heading">{w.phone.title}</Text>
        <Text soft>{w.phone.why}</Text>
        <View style={s.steps}>{w.phone.steps.map((words, i) => <View key={i} style={s.step}><View style={s.number}><Text of="small" allowFontScaling={false}>{i + 1}</Text></View><Text style={s.words}>{words}</Text></View>)}</View>
      </View>
      <View style={s.foot}>
        {wrong ? <Text role="alert" style={{ color: s.c.red }}>{wrong}</Text> : null}
        <Button full wide sign="scan" onPress={scan}>{w.phone.scan}</Button>
        <Button wide onPress={paste}>{w.phone.paste}</Button>
      </View>
    </ScrollView>
  );
}

// Over the picture of the camera nothing stands without a ground of its own: nobody knows how light that picture is.
const useCamera = styles((c) => ({
  all: { flex: 1, backgroundColor: c.ground }, frame: { position: 'absolute', alignSelf: 'center', top: '28%', width: 250, height: 250, borderWidth: SIZE.ring, borderColor: c.sun },
  shut: { position: 'absolute', start: SPACE[3], borderRadius: SIZE.tap / 2, backgroundColor: c.ground }, below: { position: 'absolute', start: SPACE[4], end: SPACE[4], padding: SPACE[3], backgroundColor: c.ground }, center: { textAlign: 'center' },
}));
function Camera({ wrong, onshut }: { wrong: string; onshut(): void }) {
  const s = useCamera(), edge = useSafeAreaInsets();
  return (
    <View style={s.all}>
      <CameraView style={StyleSheet.absoluteFill} facing="back" barcodeScannerSettings={{ barcodeTypes: ['qr'] }} onBarcodeScanned={({ data }) => { if (line.isCode(data)) come(data); else say(NO_CODE); }} />
      <View style={s.frame} pointerEvents="none" />
      <View style={[s.shut, { top: edge.top + SPACE[2] }]}><Button sign="close" label={w.phone.closeCamera} onPress={onshut} /></View>
      <View style={[s.below, { bottom: edge.bottom + SPACE[5] }]}><Text of="strong" role="status" style={s.center}>{wrong || w.phone.point}</Text></View>
    </View>
  );
}
