// Noted: under a message of the person, which sentences of it Agenity has noted and where they hold (docs/adr/0042). One tap
// takes one back, another one lets it hold in all projects. As the page's (web/src/components/chat/Noted.svelte).
//
//   name   the chat
//   all    what was noted of this message
//   not    something of it was not noted, because it looks like a password or a key
//   body   the message: a sentence that is all of it is not said again
import { useState } from 'react';
import { View } from 'react-native';
import t from '../../../../web/src/words/mine.js';
import { alter, forget, wordsOf } from '../mine';
import { inOneLine } from '../said';
import { loadChat, type Noted as One } from '../store';
import { SPACE, styles } from '../theme';
import { Tap } from './Tap';
import { Text } from './Text';

const useStyles = styles((c) => ({
  one: { alignItems: 'flex-end' }, does: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'flex-end', columnGap: SPACE[4] }, end: { textAlign: 'right' },
  not: { maxWidth: '86%' }, wrong: { color: c.red },
}));
export function Noted({ name, all = [], not, body }: { name: string; all?: One[]; not?: boolean; body: string }) {
  const s = useStyles(), [busy, setBusy] = useState(''), [wrong, setWrong] = useState(''), [took, setTook] = useState(false);
  async function does(n: One, what: () => unknown, takes = false) {
    if (busy) return;
    setBusy(n.id); setWrong(''); setTook(false);
    try { await what(); await loadChat(name); setTook(takes); } catch (e) { setWrong(wordsOf(e)); }
    setBusy('');
  }
  return (
    <>
      {all.map((n) => (
        <View key={n.id} style={s.one} testID="noted">
          <Text of="small" soft style={s.end}>{`${t.noted(n.project ? n.team ?? '' : '')}${n.text === body.trim() ? '' : `: “${inOneLine(n.text, 120)}”`}`}</Text>
          <View style={s.does}><Tap busy={busy === n.id} onPress={() => does(n, () => forget(n.id), true)}>{t.takeBack}</Tap>{n.project ? <Tap busy={busy === n.id} onPress={() => does(n, () => alter(n.id, { team: '' }))}>{t.widen}</Tap> : null}</View>
        </View>
      ))}
      {not ? <Text of="small" soft style={[s.end, s.not]} testID="not-noted">{t.notNoted}</Text> : null}
      {took || wrong ? <Text of="small" soft={!wrong} role="status" style={[s.end, wrong ? s.wrong : null]}>{wrong || t.tookBack}</Text> : null}
    </>
  );
}
