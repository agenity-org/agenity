// Sentence: the person writes down what every agent should know, or puts a sentence of theirs into other words. The field stands
// at the top of a page of its own, so that the keyboard covers nothing of it.
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { ScrollView, TextInput, View } from 'react-native';
import { KeyboardAvoidingView } from 'react-native-keyboard-controller';
import t from '../../../../web/src/words/mine.js';
import { Button } from '../parts/Button';
import { Head } from '../parts/Head';
import { Holds } from '../parts/Holds';
import { LineNote } from '../parts/LineNote';
import { Text } from '../parts/Text';
import { Trouble } from '../parts/Trouble';
import { alter, note, says, useMine, useMineWatched, wordsOf } from '../mine';
import { LETTER, SIZE, SPACE, styles } from '../theme';

const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.ground }, in: { padding: SIZE.side, gap: SPACE[3] }, does: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2] },
  field: { ...LETTER.text, minHeight: 96, borderWidth: SIZE.stroke, borderColor: c.ink, paddingHorizontal: SPACE[3], paddingVertical: SPACE[2], color: c.ink, textAlignVertical: 'top' },
}));
const MOST = 4000;

export default function Sentence() {
  const { id = '' } = useLocalSearchParams<{ id?: string }>(), s = useStyles(), router = useRouter(), was = useMine().has?.things.find((x) => x.id === id)?.text ?? '';
  useMineWatched();
  const [text, write] = useState(was), [team, holds] = useState(''), [busy, setBusy] = useState(false), [wrong, setWrong] = useState('');
  useEffect(() => { if (was) write((now) => now || was); }, [was]); // it came after the page
  const back = () => (router.canGoBack() ? router.back() : router.replace('/library?part=memory'));
  async function save() {
    const words = text.trim();
    if (!words || busy) return;
    if (id && words === was) return back();
    setBusy(true); setWrong('');
    try { await (id ? alter(id, { text: words }) : note(words, team)); says(true); back(); }
    catch (e) { setWrong(wordsOf(e)); setBusy(false); }
  }
  return (
    <View style={s.paper}>
      <Head title={id ? t.change : t.addTitle} />
      <LineNote />
      <KeyboardAvoidingView behavior="padding" style={{ flex: 1 }}>
        <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={s.in}>
          <Text of="small" soft>{t.sentence}</Text>
          <TextInput autoFocus multiline style={s.field} value={text} onChangeText={write} maxLength={MOST} placeholder={t.example} placeholderTextColor={s.c.soft} cursorColor={s.c.ink} selectionColor={s.c.sea} aria-label={t.sentence} />
          {id ? null : <Holds value={team} onchange={holds} />}
          {wrong ? <Trouble title={t.notSaved} why={wrong} /> : null}
          <View style={s.does}><Button full busy={busy} disabled={!text.trim()} onPress={save}>{busy ? t.saving : t.save}</Button><Button onPress={back}>{t.cancel}</Button></View>
        </ScrollView>
      </KeyboardAvoidingView>
    </View>
  );
}
