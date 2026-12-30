// A phone comes in with the code that Agenity shows on the computer: with the camera, or by the
// link behind it.
import { CameraView, useCameraPermissions } from 'expo-camera';
import { getStringAsync, hasStringAsync } from 'expo-clipboard';
import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { ActivityIndicator, BackHandler, Platform, ScrollView, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { come, giveUp, leaves, NO_CODE, say, useComing } from '../coming';
import { line } from '../line/line';
import { Button, Round } from '../parts/basics';
import { Icon } from '../parts/Icon';
import { state } from '../store';
import { styles } from '../theme';

const useStyles = styles((c) => ({
  all: { flexGrow: 1, paddingHorizontal: 28, gap: 28, backgroundColor: c.ground }, top: { flex: 1, justifyContent: 'center', gap: 14, paddingTop: 40 },
  mark: { width: 76, height: 76, borderRadius: 24, alignItems: 'center', justifyContent: 'center', backgroundColor: c.blue },
  head: { color: c.text, fontSize: 34, lineHeight: 40, fontWeight: '700', letterSpacing: -1 }, says: { color: c.quiet, fontSize: 17, lineHeight: 25 },
  step: { flexDirection: 'row', gap: 14, alignItems: 'flex-start' }, number: { width: 28, height: 28, borderRadius: 14, backgroundColor: c.chip, alignItems: 'center', justifyContent: 'center' }, numberText: { color: c.text, fontWeight: '700', fontSize: 14 }, stepText: { flex: 1, color: c.text, fontSize: 16, lineHeight: 24, paddingTop: 2 },
  foot: { gap: 10 }, wrong: { color: c.bad, fontSize: 15, lineHeight: 21, textAlign: 'center' },
  goes: { flex: 1, backgroundColor: c.ground, paddingHorizontal: 28 }, waits: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 18 }, goesText: { color: c.text, fontSize: 18, fontWeight: '600', textAlign: 'center' },
  camera: { flex: 1, backgroundColor: '#000000' }, frame: { position: 'absolute', alignSelf: 'center', top: '28%', width: 250, height: 250, borderRadius: 32, borderWidth: 3, borderColor: '#ffffffcc' },
  below: { position: 'absolute', left: 0, right: 0, paddingHorizontal: 28, gap: 14 }, hint: { color: '#ffffff', fontSize: 17, lineHeight: 24, textAlign: 'center', fontWeight: '600' }, shut: { position: 'absolute', left: 14 },
}));
const STEPS = ['Open Agenity on your computer.', 'Go to Settings, then Phones, and choose “Connect a phone”.', 'Scan the code that you see there.'];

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
    else say('The app may not use the camera. Allow it in the settings of the phone, or paste the link.');
  }
  async function paste() {
    const text = await getStringAsync().catch(() => '');
    if (text) return come(text);
    // An iPhone gives nothing when the person says no. Whether there is a text it says without asking them.
    const there = await hasStringAsync().catch(() => true);
    say(there ? 'The phone did not let the app read what you copied. Tap “Paste the link” again and allow it, or scan the code.' : 'No link is copied. Copy the one below the code first.');
  }

  if (goes) return (
    <View style={[s.goes, { paddingTop: edge.top, paddingBottom: edge.bottom + 20 }]}>
      <View style={s.waits} role="status"><ActivityIndicator size="large" color={s.c.blue} /><Text style={s.goesText}>{again ? 'Trying it again…' : 'Connecting with your Agenity…'}</Text></View>
      <Button title="Cancel" kind="second" onPress={giveUp} />
    </View>
  );
  if (scans) return (
    <View style={s.camera}>
      <CameraView style={StyleSheet.absoluteFill} facing="back" barcodeScannerSettings={{ barcodeTypes: ['qr'] }} onBarcodeScanned={({ data }) => { if (line.isCode(data)) come(data); else say(NO_CODE); }} />
      <View style={s.frame} pointerEvents="none" />
      <View style={[s.shut, { top: edge.top + 8 }]}><Round icon="close" label="Close the camera" color="#ffffff" ground="#00000080" onPress={shut} /></View>
      <View style={[s.below, { bottom: edge.bottom + 32 }]}><Text style={s.hint}>{wrong || 'Point it at the code on your computer'}</Text></View>
    </View>
  );
  return (
    <ScrollView contentContainerStyle={[s.all, { paddingTop: edge.top, paddingBottom: edge.bottom + 20 }]}>
      {state().phase === 'ready' ? <View style={{ alignItems: 'flex-start', marginLeft: -14, marginTop: 8 }}><Round icon="close" label="Close" onPress={() => (router.canGoBack() ? router.back() : router.replace('/chats'))} /></View> : null}
      <View style={s.top}>
        <View style={s.mark}><Icon name="wave" size={44} color={s.c.onBlue} /></View>
        <Text style={s.head} role="heading">Your agents, wherever you are</Text>
        <Text style={s.says}>Connect this phone with your Agenity once. After that you write and speak with your agents from here.</Text>
        <View style={{ gap: 12, marginTop: 14 }}>{STEPS.map((words, i) => <View key={i} style={s.step}><View style={s.number}><Text style={s.numberText} allowFontScaling={false}>{i + 1}</Text></View><Text style={s.stepText}>{words}</Text></View>)}</View>
      </View>
      <View style={s.foot}>
        {wrong ? <Text style={s.wrong} role="alert">{wrong}</Text> : null}
        <Button title="Scan the code" icon="scan" onPress={scan} />
        <Button title="Paste the link" kind="plain" onPress={paste} />
      </View>
    </ScrollView>
  );
}
