// Noted: under a message of the person, which sentences of it Agenity has noted and where they hold (docs/adr/0042). One tap
// takes one back, another one lets it hold in all projects. As the page's (web/src/components/chat/Noted.svelte).
//
//   name   the chat
//   all    what was noted of this message
//   body   the message: a sentence that is all of it is not said again
import { useState } from 'react';
import { Pressable, View } from 'react-native';
import t from '../../../../web/src/words/mine.js';
import { alter, forget, wordsOf } from '../mine';
import { inOneLine } from '../said';
import { loadChat, type Noted as One } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { Text } from './Text';

const useStyles = styles((c) => ({
  one: { alignItems: 'flex-end' }, does: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'flex-end', columnGap: SPACE[4] }, end: { textAlign: 'right' },
  tap: { minHeight: SIZE.tap, justifyContent: 'center' }, words: { textDecorationLine: 'underline' }, pressed: { opacity: 0.6 }, wrong: { color: c.red },
}));
export function Noted({ name, all = [], body }: { name: string; all?: One[]; body: string }) {
  const s = useStyles(), [busy, setBusy] = useState(''), [wrong, setWrong] = useState(''), [took, setTook] = useState(false);
  async function does(n: One, what: () => unknown, takes = false) {
    if (busy) return;
    setBusy(n.id); setWrong(''); setTook(false);
    try { await what(); await loadChat(name); setTook(takes); } catch (e) { setWrong(wordsOf(e)); }
    setBusy('');
  }
  const tap = (n: One, words: string, onPress: () => void) => <Pressable role="button" aria-busy={busy === n.id || undefined} onPress={onPress} style={({ pressed }) => [s.tap, (pressed || busy === n.id) && s.pressed]}><Text of="small" style={s.words}>{words}</Text></Pressable>;
  return (
    <>
      {all.map((n) => (
        <View key={n.id} style={s.one} testID="noted">
          <Text of="small" soft style={s.end}>{`${t.noted(n.project ? n.team ?? '' : '')}${n.text === body.trim() ? '' : `: “${inOneLine(n.text, 120)}”`}`}</Text>
          <View style={s.does}>{tap(n, t.takeBack, () => does(n, () => forget(n.id), true))}{n.project ? tap(n, t.widen, () => does(n, () => alter(n.id, { team: '' }))) : null}</View>
        </View>
      ))}
      {took || wrong ? <Text of="small" soft={!wrong} role="status" style={[s.end, wrong ? s.wrong : null]}>{wrong || t.tookBack}</Text> : null}
    </>
  );
}
