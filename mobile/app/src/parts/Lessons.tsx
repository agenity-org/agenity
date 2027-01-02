// Lessons: what the agents of a project have learned, whoever they were (docs/adr/0068): what an agent has written down and nobody has
// confirmed yet, and what holds. One reads them here. Whether one is right a person says on the page.
//
//   team    the project
//   known   what is known of it: ../library.ts
import { useRouter } from 'expo-router';
import { View } from 'react-native';
import words from '../../../../web/src/words/artifacts.js';
import { type Known, type Lesson } from '../library';
import { whenWas } from '../said';
import { useCalled } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Empty } from './Empty';
import { Group } from './Group';
import { Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';
import { Words } from './Words';

const t = words.lessons;
const useStyles = styles((c) => ({
  in: { marginHorizontal: SIZE.side, marginTop: SPACE[2] }, one: { gap: SPACE[2], paddingVertical: SPACE[3], borderTopWidth: 1, borderTopColor: c.line }, by: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: SPACE[2] },
  quote: { borderStartWidth: SIZE.stroke, borderStartColor: c.edge, paddingStart: SPACE[3] },
}));
export function Lessons({ team, known }: { team: string; known: Known }) {
  const s = useStyles(), router = useRouter(), called = useCalled(), { is, trouble, again } = known;
  if (!is) return <View style={s.in}>{known.status === 404 ? <Empty title={w.library.notYet}>{w.places.oldLibrary}</Empty> : trouble ? <Trouble title={t.failed} why={trouble} onagain={again} /> : <Waiting what={t.looking} rows={4} />}</View>;
  const all = is.lessons ?? [], drafts = all.filter((l) => l.state === 'draft'), holds = all.filter((l) => ['confirmed', 'holds', 'leaves'].includes(l.state));
  const one = (l: Lesson) => (
    <View key={l.id} style={s.one} testID="lesson" role="listitem">
      <Text of="name" role="heading">{l.title}</Text>
      <Words text={l.text} repo={is.repo} />
      <View style={s.by}><Text of="small" soft>{t.by(l.by && called(l.by), whenWas(l.when))}</Text>{l.ticket ? <Button label={words.ticket(l.ticket)} onPress={() => router.push({ pathname: '/ticket', params: { team, number: l.ticket! } })}>{`#${l.ticket}`}</Button> : null}</View>
      {[l.rests_on?.length ? t.rests(l.rests_on) : '', l.given ? t.helped(l.given, l.helped ?? 0) : '', l.strange ? t.strange : ''].filter(Boolean).map((says) => <Text key={says} of="small" soft>{says}</Text>)}
      {l.moved?.length ? <Text of="strong">{t.moved}</Text> : null}
      {l.doubt?.filter((d) => d.why).map((d, i) => <Text key={i} soft style={s.quote}>{d.why}</Text>)}
      {(t.state as Record<string, string>)[l.state] ? <Text of="strong">{(t.state as Record<string, string>)[l.state]}</Text> : null}
    </View>
  );
  if (!drafts.length && !holds.length) return <View style={s.in}><Empty title={t.none}>{t.noneWhy}</Empty></View>;
  return (
    <>
      {drafts.length ? <Group title={t.draft} foot={w.places.atComputer}><Text of="small" soft>{t.draftWhy}</Text><View role="list">{drafts.map(one)}</View></Group> : null}
      {holds.length ? <Group title={t.holds}><Text of="small" soft>{t.why}</Text><View role="list">{holds.map(one)}</View></Group> : null}
    </>
  );
}
