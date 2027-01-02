// When to tell me: whether this phone says what is new while the app is closed, and what of all that comes into the Inbox makes a phone ring
// (docs/adr/0065). The kinds and their words are the page's (web/src/components/inbox/Tells.svelte); they hold for all devices of the person.
import { useState } from 'react';
import { ScrollView, View } from 'react-native';
import inbox from '../../../../../web/src/words/inbox.js';
import { closed } from '../../closed';
import { useLiked } from '../../liked';
import { Group } from '../../parts/Group';
import { Row, Rows } from '../../parts/Row';
import { OnOff } from '../../parts/Switch';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { useReads, wordsOf } from '../../reads';
import { ask, tellMe } from '../../store';
import { BELOW, SIZE } from '../../theme';
import { w } from '../../words';

const t = inbox.tells, KINDS = Object.entries(t.kinds) as [string, string[]][];
type Tells = Record<string, { home: boolean; bell: boolean; phone: boolean }>;
export default function Tell() {
  const is = useLiked(), { is: known, status, trouble, again } = useReads<Tells>('/inbox/tells'), [given, give] = useState<Tells | null>(null), [turns, setTurns] = useState(false), [wrong, setWrong] = useState(''), tells = given ?? known;
  async function tell(on: boolean) { setTurns(true); setWrong(''); try { await tellMe(on); } catch (e) { setWrong(wordsOf(e)); } setTurns(false); }
  // It turns at once, and turns back with a sentence when Agenity did not take it.
  async function rings(kind: string, phone: boolean) {
    setWrong(''); give({ ...tells!, [kind]: { ...tells![kind], phone } });
    try { give(await ask<Tells>('PUT', '/inbox/tells', { [kind]: { ...tells![kind], phone } })); } catch (e) { give(tells); setWrong(wordsOf(e)); }
  }
  return (
    <ScrollView contentInsetAdjustmentBehavior="automatic" contentContainerStyle={BELOW}>
      {wrong ? <View style={{ marginHorizontal: SIZE.side }}><Trouble title={wrong} /></View> : null}
      {closed.can ? (
        <Group top foot={`${is.lock ? `${w.settings.tellLocked} ` : ''}${closed.atOnce ? w.settings.tellWhy : w.settings.tellSeldom}`}>
          <Rows><Row title={w.settings.tell} tail={<OnOff label={w.settings.tell} value={!!is.tells} disabled={turns} onchange={tell} />} /></Rows>
        </Group>
      ) : null}
      {status === 404 ? null : (
        <Group title={w.settings.kinds} foot={`${t.always} ${w.settings.kindsThere}`}>
          {!tells ? trouble ? <Trouble title={t.trouble} why={trouble} onagain={again} /> : <Waiting what={t.list} rows={6} /> : (
            <Rows label={t.at.phone}>
              {KINDS.map(([kind, [title, why]]) => <Row key={kind} title={title} more={why} beside tail={<OnOff label={t.on(title, t.at.phone)} value={!!tells[kind]?.phone} onchange={(on) => rings(kind, on)} />} />)}
              <Row title={t.never[0]} more={t.never[1]} />
            </Rows>
          )}
        </Group>
      )}
    </ScrollView>
  );
}
