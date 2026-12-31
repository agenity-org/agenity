// Mine: what Agenity knows of the person who holds the phone (docs/adr/0042): their own sentences, where each holds, and what
// they kept for themselves. They write one, look for one, open one (../app/own.tsx), and read where all of it lies. It is about
// no project. As the page's (web/src/components/library/Mine.svelte), with its words.
import { useFocusEffect, useRouter } from 'expo-router';
import { useCallback, useRef, useState } from 'react';
import { View } from 'react-native';
import { pieces } from '../../../../web/src/lib/library.js';
import { byPlace, foundOf, whoOf } from '../../../../web/src/lib/mine.js';
import home from '../../../../web/src/words/home.js';
import t from '../../../../web/src/words/mine.js';
import { find, loadMine, offTheRecord, says, useMine, useMineWatched, wordsOf, type Found, type Thing } from '../mine';
import { inOneLine, whenWas } from '../said';
import { chatOf, useApp, type Chat } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Empty } from './Empty';
import { Group } from './Group';
import { Row, Rows } from './Row';
import { SayBox } from './SayBox';
import { B, Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';

const FEW = 6;
const useStyles = styles((c) => ({
  in: { marginHorizontal: SIZE.side, marginTop: SPACE[3], gap: SPACE[3] }, does: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2] },
  on: { backgroundColor: c.sunWash, paddingVertical: SPACE[2], paddingHorizontal: SPACE[3] }, shared: { borderStartWidth: SIZE.stroke, borderStartColor: c.edge, paddingStart: SPACE[3] },
  hit: { backgroundColor: c.sunWash }, open: { borderWidth: SIZE.stroke, borderColor: c.red, paddingVertical: SPACE[2], paddingHorizontal: SPACE[3] }, lies: { gap: SPACE[2] },
}));
type Hit = { thing: Thing; hit: Found['results'][number] };
/** To whom it was said, or who has shown it, and when. */
export const cameFrom = (x: Thing, chats: Chat[] | null) => (x.kind === 'kept' ? t.shownBy : t.saidTo)(whoOf(x, x.chat ? chatOf(chats, x.chat) : undefined), whenWas(x.at));

export function Mine() {
  const s = useStyles(), router = useRouter(), { has, trouble, old, saved } = useMine(), chats = useApp((a) => a.chats);
  useMineWatched();
  useFocusEffect(useCallback(() => () => says(false), []));
  const [text, write] = useState(''), [asked, setAsked] = useState(''), [answer, setAnswer] = useState<Found | null>(null), [refused, refuse] = useState(''), [near, showNear] = useState(false), turn = useRef(0);
  const [busy, setBusy] = useState(false), [wrong, setWrong] = useState('');

  async function look(q: string) {
    const mine = ++turn.current;
    setAsked(q); setAnswer(null); refuse(''); showNear(false);
    if (!q) return;
    try { const got = await find(q); if (mine === turn.current) setAnswer(got); } catch (e) { if (mine === turn.current) refuse(wordsOf(e)); }
  }
  async function off() {
    setBusy(true); setWrong('');
    try { await offTheRecord(!has?.off); } catch (e) { setWrong(wordsOf(e)); }
    setBusy(false);
  }

  if (old) return <View style={s.in}><Empty title={w.library.notYet}>{w.places.oldMine}</Empty></View>;
  if (!has) return <View style={s.in}>{trouble ? <Trouble title={t.failed} why={trouble} onagain={loadMine} /> : <Waiting what={t.looking} rows={4} />}</View>;
  const things = has.things ?? [], groups = byPlace(things) as { project: string; team: string; of: Thing[] }[], kept = things.filter((x) => x.kind === 'kept'), shared = has.shared ?? [];
  const found = foundOf(answer?.results ?? [], things) as Hit[], comes = foundOf(answer?.near ?? [], things) as Hit[];
  const about = (x: Thing) => [cameFrom(x, chats), x.changed && t.changed, x.files?.length && home.files(x.files.length)].filter(Boolean).join(' · ');
  const one = (x: Thing, hit?: Hit['hit']) => (
    <Row key={x.id} testID="mine-row" title={inOneLine(x.text, 400)} onPress={() => router.push({ pathname: '/own', params: { id: x.id } })}
      more={hit ? [x.kind === 'kept' ? t.kept : x.project ? t.only(x.team ?? '') : t.everywhere, about(x)].join(' · ') : about(x)}>
      {hit && x.kind === 'kept' ? <Text numberOfLines={6}>{(pieces(hit) as { text: string; hit?: boolean }[]).map((p, i) => (p.hit ? <B key={i} style={s.hit}>{p.text}</B> : p.text))}</Text> : null}
    </Row>
  );
  return (
    <View testID="mine">
      <View style={s.in}>
        {trouble ? <Trouble title={t.failed} why={trouble} onagain={loadMine} /> : null}
        {saved ? <Text of="strong" role="status" style={s.on}>{t.saved}</Text> : null}
        <Text of="title" role="heading">{t.title}</Text>
        <Text soft>{t.how}</Text>
        {shared.length ? <Text style={s.shared}>{t.shared(new Intl.ListFormat(undefined, { type: 'conjunction' }).format(shared), shared.length)}</Text> : null}
        <View style={s.does}><Button full onPress={() => router.push('/sentence')}>{t.add}</Button><Button on={!!has.off} busy={busy} onPress={off}>{t.off}</Button></View>
        <Text of={has.off ? 'strong' : 'small'} soft={!has.off} role="status" style={has.off ? s.on : undefined}>{has.off ? t.isOff : t.offHow}</Text>
        {wrong ? <Trouble title={t.notSaved} why={wrong} /> : null}
        {things.length > FEW || asked ? <SayBox value={text} onwrite={write} label={t.ask} placeholder={t.placeholder} onsend={(q) => look(q.trim())} /> : null}
        {asked ? <Text of="name" role="heading">{`“${asked}”`}</Text> : null}
        {!asked || answer || refused ? null : <Waiting what={t.looking} rows={2} />}
        {refused ? <Trouble title={t.failed} why={refused} onagain={() => look(asked)} /> : null}
        {answer && !found.length ? <Empty title={t.nothing} action={comes.length && !near ? <Button onPress={() => showNear(true)}>{t.near}</Button> : undefined}>{t.nothingWhy}</Empty> : null}
        {things.length ? null : <Empty title={t.none}>{t.noneWhy}</Empty>}
      </View>
      {found.length ? <Group><Rows label={t.found}>{found.map((f) => one(f.thing, f.hit))}</Rows></Group> : near && comes.length ? <Group><Rows label={t.near}>{comes.map((f) => one(f.thing, f.hit))}</Rows></Group> : null}
      {groups.map((g) => <Group key={g.project} title={g.project ? t.only(g.team) : t.everywhere}><Rows>{g.of.map((x) => one(x))}</Rows></Group>)}
      {kept.length ? <Group title={t.kept}><Rows>{kept.map((x) => one(x))}</Rows></Group> : null}
      <Group title={t.where}>
        <View style={s.lies}>
          <Text style={has.place === 'beside' ? s.open : undefined}>{(t.lies as Record<string, string>)[has.place ?? ''] ?? ''}</Text>
          <Text soft>{[t.limits, has.several && t.others].filter(Boolean).join(' ')}</Text>
          {things.length ? <Text soft>{w.places.mineOnPage}</Text> : null}
        </View>
      </Group>
    </View>
  );
}
