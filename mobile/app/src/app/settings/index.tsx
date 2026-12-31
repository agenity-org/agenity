import Constants from 'expo-constants';
import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { Alert, Linking, Platform, ScrollView } from 'react-native';
import { closed } from '../../closed';
import { liked, useLiked } from '../../liked';
import { languageName } from '../../names';
import { Group } from '../../parts/Group';
import { canLock, itsMe } from '../../parts/Locked';
import { Row, Rows } from '../../parts/Row';
import { OnOff, Switch } from '../../parts/Switch';
import { ask, leave, lockApp, tellMe, useApp } from '../../store';
import { phoneVoice } from '../../voice/phone';
import { askService, useService, voiceName, who } from '../../voice/service';
import { w } from '../../words';

const SOURCE = 'https://github.com/agenity-org/agenity';

export default function Settings() {
  const router = useRouter(), is = useLiked();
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
    Alert.alert(w.settings.sure, w.settings.sureWhy, [{ text: w.settings.keep, style: 'cancel' }, { text: w.settings.disconnect, style: 'destructive', onPress: go }]);
  }
  return (
    <ScrollView contentInsetAdjustmentBehavior="automatic" contentContainerStyle={{ paddingBottom: 110 }}>
      <Group title={w.settings.yours} foot={line.state === 'away' ? line.why : w.settings.line}>
        <Rows>
          <Row title={w.settings.states[line.state]} tail={about?.version ? w.settings.version(about.version.replace(/^v/, '')) : undefined} />
          {about?.name ? <Row title={w.settings.thisPhone} tail={about.name} /> : null}
          <Row title={w.settings.leave} danger onPress={disconnect} />
        </Rows>
      </Group>

      {closed.can ? (
        <Group title={w.settings.messages} foot={wrong || `${is.lock ? `${w.settings.tellLocked} ` : ''}${closed.atOnce ? w.settings.tellWhy : w.settings.tellSeldom}`}>
          <Rows><Row title={w.settings.tell} tail={<OnOff label={w.settings.tell} value={!!is.tells} disabled={turns} onchange={tell} />} /></Rows>
        </Group>
      ) : null}

      <Group title={w.settings.voice} foot={[listens.why, speaks.why].filter(Boolean).join(' ') || undefined}>
        <Rows>
          <Row title={w.settings.listens} more={listens.name} />
          <Row title={w.settings.speaks} more={speaks.name} />
          <Row title={w.settings.language} tail={is.language ? languageName(is.language) : w.settings.asPhone} onPress={() => router.push('/settings/language')} />
          <Row title={w.settings.voice} tail={(its ?? voice) || (speaks.voices ? w.settings.usual : w.settings.asPhone)} onPress={() => router.push('/settings/voice')} />
          <Row title={w.settings.speed}><Switch label={w.settings.speed} options={w.settings.speeds} value={is.rate} onchange={(rate) => liked.set({ rate })} /></Row>
        </Rows>
      </Group>

      {locks ? (
        <Group title={w.settings.lock} foot={w.settings.lockWhy}>
          <Rows><Row title={Platform.OS === 'ios' ? w.settings.lockFace : w.settings.lockFinger} tail={<OnOff label={w.settings.lockLabel} value={is.lock} onchange={lock} />} /></Rows>
        </Group>
      ) : null}

      <Group title={w.settings.about}>
        <Rows><Row title={w.settings.app} tail={Constants.expoConfig?.version ?? ''} /><Row title={w.settings.source} role="link" onPress={() => { Linking.openURL(SOURCE).catch(() => {}); }} /></Rows>
      </Group>
    </ScrollView>
  );
}
