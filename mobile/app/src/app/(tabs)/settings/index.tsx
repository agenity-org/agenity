import Constants from 'expo-constants';
import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { Alert, Linking, Platform, Pressable, ScrollView, Switch, Text, View } from 'react-native';
import { closed } from '../../../closed';
import { liked, useLiked } from '../../../liked';
import { languageName } from '../../../names';
import { Card, Foot, Row, Title } from '../../../parts/basics';
import { canLock, itsMe } from '../../../parts/Locked';
import { ask, leave, lockApp, tellMe, useApp } from '../../../store';
import { styles } from '../../../theme';
import { phoneVoice } from '../../../voice/phone';
import { askService, useService, voiceName, who } from '../../../voice/service';

const useStyles = styles((c) => ({
  all: { paddingHorizontal: 16, paddingBottom: 110 },
  speeds: { flexDirection: 'row', gap: 6 }, speed: { minHeight: 36, minWidth: 48, borderRadius: 18, alignItems: 'center', justifyContent: 'center', backgroundColor: c.chip }, speedOn: { backgroundColor: c.text }, speedText: { color: c.text, fontSize: 14, fontWeight: '600' }, speedTextOn: { color: c.ground },
}));
const SPEEDS: [number, string][] = [[0.85, 'Slow'], [1, 'Usual'], [1.2, 'Fast']];
const STATES = { up: 'Connected', calling: 'Looking for it…', away: 'Not reachable', out: 'Removed there' };

export default function Settings() {
  const s = useStyles(), router = useRouter(), is = useLiked();
  const line = useApp((a) => a.line);
  const [about, setAbout] = useState<{ name: string; version: string } | null>(null), [locks, setLocks] = useState(false), [voice, setVoice] = useState('');
  useEffect(() => { canLock().then(setLocks, () => {}); }, []);
  useEffect(() => { if (line.state === 'up') { ask<{ name: string; version: string }>('GET', '/phone').then(setAbout, () => {}); askService(); } }, [line.state]);
  useEffect(() => { phoneVoice.voices().then((all) => setVoice(all.find((v) => v.id === is.voice)?.name ?? '')); }, [is.voice]);
  const service = useService(), speaks = who('speak', service), listens = who('listen', service);
  const its = speaks.voices && voiceName(speaks.voices.includes(is.natural) ? is.natural : speaks.voices[0]);

  async function lock(on: boolean) { if (await itsMe().catch(() => false)) lockApp(on); }
  const [turns, setTurns] = useState(false), [wrong, setWrong] = useState('');
  async function tell(on: boolean) { setTurns(true); setWrong(''); try { await tellMe(on); } catch (e) { setWrong(e instanceof Error ? e.message : String(e)); } setTurns(false); }
  function disconnect() {
    const go = async () => { await leave(); };
    if (Platform.OS === 'web') return void go();
    Alert.alert('Disconnect this phone?', 'What it knows of your chats is deleted here. At your Agenity nothing changes. You need a new code to come back.', [{ text: 'Keep it', style: 'cancel' }, { text: 'Disconnect', style: 'destructive', onPress: go }]);
  }
  return (
    <ScrollView contentInsetAdjustmentBehavior="automatic" contentContainerStyle={s.all}>
      <Title>Your Agenity</Title>
      <Card>
        <Row first title={STATES[line.state]} more={about?.version ? `Version ${about.version.replace(/^v/, '')}` : ''} />
        {about?.name ? <Row title="This phone is" more={about.name} /> : null}
        <Row title="Disconnect this phone" bad onPress={disconnect} />
      </Card>
      <Foot>{line.state === 'away' ? line.why : 'The line goes from this phone to your Agenity, and nobody between can read it. You can remove this phone at any time on the page, in the settings.'}</Foot>

      {closed.can ? (
        <>
          <Title>Messages</Title>
          <Card><Row first title="Tell me while the app is closed"><Switch value={!!is.tells} disabled={turns} onValueChange={tell} aria-label="Tell me while the app is closed" trackColor={{ true: s.c.blue }} /></Row></Card>
          <Foot>{wrong || (is.lock ? 'The app is locked, so a note says who has written and not what.' : 'You can answer right in the note. The phone gets the message from your Agenity itself, and no push service hears of it.')}</Foot>
        </>
      ) : null}

      <Title>Voice</Title>
      <Card>
        <Row first title="Who listens" more={listens.name} />
        <Row title="Who speaks" more={speaks.name} />
        <Row title="Language" more={is.language ? languageName(is.language) : 'As this phone'} onPress={() => router.push('/settings/language')} />
        <Row title="Voice" more={(its ?? voice) || (speaks.voices ? 'Its usual one' : 'As this phone')} onPress={() => router.push('/settings/voice')} />
        <Row title="Speed"><View style={s.speeds} role="radiogroup" aria-label="Speed">{SPEEDS.map(([rate, name]) => <Pressable key={rate} role="radio" aria-checked={is.rate === rate} style={[s.speed, { paddingHorizontal: 12 }, is.rate === rate && s.speedOn]} onPress={() => liked.set({ rate })}><Text style={[s.speedText, is.rate === rate && s.speedTextOn]}>{name}</Text></Pressable>)}</View></Row>
      </Card>
      {speaks.why || listens.why ? <Foot>{[listens.why, speaks.why].filter(Boolean).join(' ')}</Foot> : null}

      {locks ? (
        <>
          <Title>Lock</Title>
          <Card><Row first title={Platform.OS === 'ios' ? 'Open with Face ID or the code' : 'Open with the finger or the code'}><Switch value={is.lock} onValueChange={lock} aria-label="Lock the app" trackColor={{ true: s.c.blue }} /></Row></Card>
          <Foot>After one minute away the app asks who you are.</Foot>
        </>
      ) : null}

      <Title>About</Title>
      <Card>
        <Row first title="This app" more={Constants.expoConfig?.version ?? ''} />
        <Row title="Source code" onPress={() => Linking.openURL('https://github.com/agenity-org/agenity').catch(() => {})} />
      </Card>
    </ScrollView>
  );
}
