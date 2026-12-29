// A phone comes in with the code that Agenity shows on the computer: with the camera, or by the
// link behind it.
import { CameraView, useCameraPermissions } from 'expo-camera';
import { getStringAsync } from 'expo-clipboard';
import * as Device from 'expo-device';
import { useLinkingURL } from 'expo-linking';
import { useRouter } from 'expo-router';
import { useEffect, useRef, useState } from 'react';
import { ActivityIndicator, ScrollView, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { feel } from '../feel';
import { line } from '../line/line';
import { Button, Round } from '../parts/basics';
import { Icon } from '../parts/Icon';
import { connect, state } from '../store';
import { styles } from '../theme';

const useStyles = styles((c) => ({
  all: { flexGrow: 1, paddingHorizontal: 28, gap: 28, backgroundColor: c.ground }, top: { flex: 1, justifyContent: 'center', gap: 14, paddingTop: 40 },
  mark: { width: 76, height: 76, borderRadius: 24, alignItems: 'center', justifyContent: 'center', backgroundColor: c.blue },
  head: { color: c.text, fontSize: 34, lineHeight: 40, fontWeight: '700', letterSpacing: -1 }, says: { color: c.quiet, fontSize: 17, lineHeight: 25 },
  step: { flexDirection: 'row', gap: 14, alignItems: 'flex-start' }, number: { width: 28, height: 28, borderRadius: 14, backgroundColor: c.chip, alignItems: 'center', justifyContent: 'center' }, numberText: { color: c.text, fontWeight: '700', fontSize: 14 }, stepText: { flex: 1, color: c.text, fontSize: 16, lineHeight: 24, paddingTop: 2 },
  foot: { gap: 10 }, wrong: { color: c.bad, fontSize: 15, lineHeight: 21, textAlign: 'center' },
  goes: { flex: 1, backgroundColor: c.ground, alignItems: 'center', justifyContent: 'center', gap: 18, padding: 32 }, goesText: { color: c.text, fontSize: 18, fontWeight: '600', textAlign: 'center' },
  camera: { flex: 1, backgroundColor: '#000000' }, frame: { position: 'absolute', alignSelf: 'center', top: '28%', width: 250, height: 250, borderRadius: 32, borderWidth: 3, borderColor: '#ffffffcc' },
  below: { position: 'absolute', left: 0, right: 0, paddingHorizontal: 28, gap: 14 }, hint: { color: '#ffffff', fontSize: 17, lineHeight: 24, textAlign: 'center', fontWeight: '600' }, shut: { position: 'absolute', left: 14 },
}));
const STEPS = ['Open Agenity on your computer.', 'Go to Settings, then Phones, and choose “Connect a phone”.', 'Scan the code that you see there.'];
const used = new Set<string>(); // the system tells the last link again and again
const NO_CODE = 'This is not a code of Agenity.';

export default function Phone() {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const link = useLinkingURL();
  const [goes, setGoes] = useState(false), [scans, setScans] = useState(false), [wrong, setWrong] = useState('');
  const [may, ask] = useCameraPermissions();
  const busy = useRef(false);

  async function use(link: string) {
    if (busy.current) return;
    if (!line.isCode(link)) { setWrong(NO_CODE); setScans(false); return; }
    busy.current = true;
    feel.tap(); setScans(false); setWrong(''); setGoes(true);
    try { await connect(link.trim(), Device.deviceName || Device.modelName || 'My phone'); feel.good(); router.replace('/chats'); }
    catch (e) { feel.wrong(); setWrong(e instanceof Error ? e.message : String(e)); setGoes(false); }
    finally { busy.current = false; }
  }
  // Somebody has tapped the link on this phone.
  useEffect(() => { if (link && line.isCode(link) && !used.has(link)) { used.add(link); use(link); } }, [link]);

  async function scan() {
    setWrong('');
    if (may?.granted || (await ask()).granted) setScans(true);
    else setWrong('The app may not use the camera. Allow it in the settings of the phone, or paste the link.');
  }
  async function paste() {
    const link = (await getStringAsync().catch(() => '')).trim();
    if (link) use(link); else setWrong('Nothing is copied. Copy the link below the code first.');
  }

  if (goes) return <View style={s.goes} role="status"><ActivityIndicator size="large" color={s.c.blue} /><Text style={s.goesText}>Connecting with your Agenity…</Text></View>;
  if (scans) return (
    <View style={s.camera}>
      <CameraView style={StyleSheet.absoluteFill} facing="back" barcodeScannerSettings={{ barcodeTypes: ['qr'] }} onBarcodeScanned={({ data }) => { if (line.isCode(data)) use(data); else setWrong(NO_CODE); }} />
      <View style={s.frame} pointerEvents="none" />
      <View style={[s.shut, { top: edge.top + 8 }]}><Round icon="close" label="Close the camera" color="#ffffff" ground="#00000080" onPress={() => { setScans(false); setWrong(''); }} /></View>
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
