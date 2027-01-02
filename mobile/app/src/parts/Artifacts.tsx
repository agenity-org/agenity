// Artifacts: what agents made for a person, the newest first, two beside each other (docs/adr/0068). A tap opens one (../app/artifact/[id].tsx).
//
//   got      what the place has read: ../reads.ts
//   asked    the question it answers, for the further ones
//   level    mine, project or organization
//   shown    the one project that the place is about, '' for all of them
//   some     something of it is chosen in the filter
//   onall    everything again
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { Pressable, useWindowDimensions, View } from 'react-native';
import { list, maker, type Artifact, type Level, type List } from '../artifacts';
import t from '../../../../web/src/words/artifacts.js';
import { wordsOf, type Read } from '../reads';
import { whenWas } from '../said';
import { ask, useCalled } from '../store';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import home from '../words/home.js';
import { Button } from './Button';
import { Empty } from './Empty';
import { Glance } from './Glance';
import { ProjectMark } from './ProjectMark';
import { Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';

const LARGE = 1.3; // with larger letters than this they stand one under the other
const useStyles = styles((c) => ({
  all: { marginHorizontal: SIZE.side, marginTop: SPACE[2], gap: SPACE[3] }, two: { flexDirection: 'row', gap: SPACE[3], alignItems: 'stretch' }, cell: { flex: 1, minWidth: 0 },
  tile: { flexGrow: 1, minWidth: 0, borderWidth: 1, borderColor: c.line, borderRadius: ROUND.round, overflow: 'hidden', backgroundColor: c.ground }, pressed: { borderColor: c.ink },
  words: { padding: SPACE[3], gap: 2, flexGrow: 1 }, says: { paddingVertical: SPACE[1], paddingHorizontal: SPACE[3], backgroundColor: c.sunWash }, foot: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', columnGap: SPACE[2], marginTop: 'auto', paddingTop: SPACE[2] },
}));

export function Artifacts({ got, asked, level, shown, some, onall }: { got: Read<List> & { again(): Promise<void> }; asked: Record<string, string | number>; level: Level; shown: string; some: boolean; onall(): void }) {
  const s = useStyles(), large = useWindowDimensions().fontScale > LARGE, of = JSON.stringify(asked);
  const [further, add] = useState<{ of: string; list: Artifact[]; next: string }>({ of: '', list: [], next: '' }), [adds, setAdds] = useState(false), [wrong, setWrong] = useState('');
  const { is, trouble, again } = got, more = further.of === of ? further : null;
  if (!is) return <View style={s.all}>{trouble ? <Trouble title={t.failed} why={trouble} onagain={again} /> : <Waiting what={t.looking} rows={6} />}</View>;
  const all = [...is.artifacts, ...(more?.list ?? []).filter((a) => !is.artifacts.some((b) => b.id === a.id))], next = more ? more.next : is.next;
  async function shows() {
    setAdds(true); setWrong('');
    try { const got = await ask<List>('GET', list({ ...asked, before: next! })); add({ of, list: [...(more?.list ?? []), ...got.artifacts], next: got.next ?? '' }); } catch (e) { setWrong(wordsOf(e)); }
    setAdds(false);
  }
  const each = large ? 1 : 2, rows = Array.from({ length: Math.ceil(all.length / each) }, (_, i) => all.slice(i * each, (i + 1) * each));
  return (
    <View style={s.all} testID="artifacts">
      {wrong ? <Trouble title={t.failed} why={wrong} onagain={shows} /> : null}
      {rows.map((row) => <View key={row[0].id} style={s.two}>{row.map((a) => <View key={a.id} style={s.cell}><Tile a={a} project={level !== 'organization' && shown ? '' : a.team} /></View>)}{row.length < each ? <View style={s.cell} /> : null}</View>)}
      {all.length ? next ? <Button busy={adds} onPress={shows}>{adds ? w.parts.trying : t.more}</Button> : null : some ? <Empty title={t.noneSuch} action={<Button onPress={onall}>{t.all}</Button>}>{t.noneSuchWhy}</Empty> : <Empty title={t.none}>{t.noneWhy[level]}</Empty>}
    </View>
  );
}
function Tile({ a, project = '' }: { a: Artifact; project?: string }) {
  const s = useStyles(), router = useRouter(), called = useCalled(), says = a.asked && !a.stays ? t.waits : a.wants?.by ? t.wanted(called(a.wants.by)) : '';
  return (
    <Pressable role="button" testID="artifact" onPress={() => router.push({ pathname: '/artifact/[id]', params: { id: a.id } })} style={({ pressed }) => [s.tile, pressed && s.pressed]}>
      <Glance a={a} />
      {says ? <View style={s.says}><Text of="small">{says}</Text></View> : null}
      <View style={s.words}>
        <Text of="strong" numberOfLines={3}>{a.title}</Text>
        <Text of="small" soft>{t.by(a.kind, called(maker(a)), a.version)}</Text>
        <View style={s.foot}>{project ? <><ProjectMark name={project} /><Text of="small" soft>{home.called(project)}</Text></> : null}<Text of="small" soft>{whenWas(a.changed)}</Text></View>
      </View>
    </Pressable>
  );
}
