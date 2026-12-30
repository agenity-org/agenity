// Question: what only the person can answer (docs/adr/0031). It says why, and what goes on until the answer is there, and it
// has answers to tap. "You decide" is always one of them. As the page's (web/src/components/home/Question.svelte).
//
//   q       of GET /api/v1/home
//   who     who asks, for the person. "" in the chat, which shows that and the question itself
//   when    when that was
//   past    it waited at a moment that is over: it can only be read
import { useState } from 'react';
import { View } from 'react-native';
import t from '../../../../web/src/words/home.js';
import { answerIt, type Item } from '../home';
import { On, SPACE, styles } from '../theme';
import { Button } from './Button';
import { Card } from './Card';
import { SayBox } from './SayBox';
import { B, Text } from './Text';
import { Words } from './Words';

const useStyles = styles((c) => ({ all: { gap: SPACE[1] }, answers: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2], marginTop: SPACE[2] }, own: { marginTop: SPACE[2] }, wrong: { color: c.red, marginTop: SPACE[2] } }));

export function Question({ q, who = '', when = '', past }: { q: Item; who?: string; when?: string; past?: boolean }) {
  const s = useStyles('ink'), [sent, setSent] = useState(''), [wrong, setWrong] = useState(''), [writes, setWrites] = useState(false), [own, setOwn] = useState('');
  const choices = (q.choices ?? []).filter((c) => c.toLowerCase() !== t.youDecide.toLowerCase());
  async function answer(text: string) {
    if (sent || !text.trim()) return;
    setSent(text.trim()); setWrong('');
    const no = await answerIt(q.id, text.trim());
    if (no) { setWrong(no); setSent(''); }
  }
  return (
    <Card ask testID="question">
      <View style={s.all}>
        {who ? <><Text of="small" soft>{t.of(who, when)}</Text><Words big text={q.text} repo={q.repo} /></> : null}
        {q.why ? <Text soft>{q.why}</Text> : null}
        {q.meanwhile ? <Text soft><B>{t.untilThen}</B> {q.meanwhile}</Text> : null}
        {past ? null : sent ? <Text of="strong" role="status">{t.answered(sent)}</Text> : (
          <>
            <View style={s.answers}>
              {choices.map((c, i) => <Button key={c} full={!i} sun={!i} onPress={() => answer(c)}>{c}</Button>)}
              <Button full={!choices.length} sun={!choices.length} aria-expanded={writes} onPress={() => setWrites(!writes)}>{choices.length ? t.somethingElse : t.answer}</Button>
              <Button onPress={() => answer(t.youDecide)}>{t.youDecide}</Button>
            </View>
            {writes ? <View style={s.own}><On surface="ground"><SayBox value={own} onwrite={setOwn} label={t.yourAnswer} placeholder={t.yourAnswer} onsend={answer} /></On></View> : null}
          </>
        )}
        {wrong ? <Text of="strong" role="alert" style={s.wrong}>{wrong}</Text> : null}
      </View>
    </Card>
  );
}
