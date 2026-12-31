// Library: one asks what the project knows, and gets the places that say it, each with its source and its age. Nothing is
// summed up. Where nothing speaks of it, it says so. A tap opens the source at its place (../source.tsx).
import { useRouter } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Pressable, View } from 'react-native';
import { bySource, called, pieces } from '../../../../../web/src/lib/library.js';
import t from '../../../../../web/src/words/library.js';
import { Button } from '../../parts/Button';
import { Empty } from '../../parts/Empty';
import { Group } from '../../parts/Group';
import { Place } from '../../parts/Place';
import { Row, Rows } from '../../parts/Row';
import { SayBox } from '../../parts/SayBox';
import { B, Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { useProject } from '../../parts/Which';
import { useFocused } from '../../focus';
import { library, NotYet, search, type Answer, type From, type Hit, type Library as Is } from '../../library';
import { whenWas } from '../../said';
import { useApp } from '../../store';
import { SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';

const FEW = 6, MANY = 20, READS = 4000; // so often it looks while Agenity reads the repository for the first time
const useStyles = styles((c) => ({
  in: { marginHorizontal: SIZE.side, marginTop: SPACE[3], gap: SPACE[3] }, passage: { minHeight: SIZE.tap, paddingVertical: SPACE[1], justifyContent: 'center' }, pressed: { backgroundColor: c.tint }, hit: { backgroundColor: c.sunWash }, more: { marginTop: SPACE[3], alignItems: 'flex-start' },
}));
const words = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '');

export default function Library() {
  const { team } = useProject();
  return <Place title={w.tabs.library} which past={w.places.libraryNow}>{team ? <Of key={team} team={team} /> : null}</Place>;
}
function Of({ team }: { team: string }) {
  const s = useStyles(), router = useRouter(), up = useApp((a) => a.line.state === 'up'), seen = useFocused();
  const [is, setIs] = useState<Is | null>(null), [not, setNot] = useState(false), [wrong, setWrong] = useState('');
  const [text, write] = useState(''), [asked, setAsked] = useState(''), [answer, setAnswer] = useState<Answer | null>(null), [refused, refuse] = useState('');
  const [most, setMost] = useState(FEW), [near, showNear] = useState(false), turn = useRef(0);
  const load = useCallback(async () => {
    try { setIs(await library(team)); setNot(false); setWrong(''); } catch (e) { if (e instanceof NotYet) setNot(true); else setWrong(words(e)); }
  }, [team]);
  const reads = !!is?.repo && !is.sources.some((x) => x.read || x.said);
  useEffect(() => { if (up && seen) load(); }, [up, seen, load]);
  useEffect(() => { if (!reads || !up || !seen) return; const again = setInterval(load, READS); return () => clearInterval(again); }, [reads, up, seen, load]);

  async function find(q: string, limit: number) {
    const mine = ++turn.current;
    refuse('');
    try { const got = await search(team, q, limit); if (mine === turn.current) setAnswer(got); } catch (e) { if (mine === turn.current) refuse(words(e)); }
  }
  const asks = (q: string) => { setAsked(q); setAnswer(null); setMost(FEW); showNear(false); find(q, FEW); };
  const opens = (id: string) => router.push({ pathname: '/source', params: { team, id, repo: is?.repo ?? '' } });

  if (not) return <View style={s.in}><Empty title={w.library.notYet}>{w.places.oldLibrary}</Empty></View>;
  if (is && !is.repo) return <View style={s.in}><Empty title={t.noRepository}>{t.noRepositoryWhy}</Empty></View>;
  if (!is) return <View style={s.in}>{wrong ? <Trouble title={t.failedAll} why={wrong} onagain={load} /> : <Waiting what={t.looking} rows={4} />}</View>;
  const found = bySource(answer?.results ?? []) as Hit[][], close = bySource(answer?.near ?? []) as Hit[][];
  return (
    <>
      <View style={s.in}>
        <SayBox value={text} onwrite={write} label={t.ask} placeholder={t.placeholder} onsend={(q) => asks(q.trim())} />
        {asked ? <Text of="name" role="heading">{`“${asked}”`}</Text> : null}
        {!asked || answer || refused ? null : <Waiting what={t.looking} rows={3} />}
        {refused ? <Trouble title={t.failed} why={refused} onagain={() => find(asked, most)} /> : null}
        {answer && !found.length ? <Empty title={answer.not_asked?.length ? t.nothingInRest : t.nothing}>{answer.not_asked?.length ? t.nothingInRestWhy : answer.unknown?.length ? t.unknown(answer.unknown) : t.nothingWhy}</Empty> : null}
        {answer && !found.length && close.length && !near ? <View style={s.more}><Button onPress={() => showNear(true)}>{t.near}</Button></View> : null}
        {answer?.not_asked?.map((x) => <Text key={x.source} of="small" soft>{t.notAsked(x.source, x.why)}</Text>)}
      </View>
      {found.length ? <Group><Rows label={t.answer}>{found.map((all) => <Found key={all[0].id} all={all} onopen={opens} />)}</Rows>{found.length >= most && most < MANY ? <View style={s.more}><Button onPress={() => { setMost(MANY); find(asked, MANY); }}>{t.more}</Button></View> : null}</Group> : null}
      {near && close.length ? <Group title={t.nearIs}><Rows>{close.map((all) => <Found key={all[0].id} all={all} onopen={opens} />)}</Rows></Group> : null}
      {reads ? <Group><Empty title={t.first}>{t.firstWhy}</Empty></Group> : null}
      {!reads && !asked && is.newest.length ? <Group title={t.newest}><Rows>{is.newest.map((x) => <Row key={x.id} title={x.title} more={x.when ? whenWas(x.when) : undefined} onPress={() => opens(x.id)} />)}</Rows></Group> : null}
      {!reads && !asked ? <Group title={t.sources}><Rows>{is.sources.map((x) => <Row key={x.source} title={(t.from as Record<string, string>)[x.source] ?? x.source} more={holds(x)} />)}</Rows></Group> : null}
    </>
  );
}
const KINDS = ['decision', 'lesson', 'rule', 'text', 'ticket', 'change', 'commit', 'code'];
function holds(x: From) {
  const all = KINDS.filter((k) => x.count[k]).map((k) => t.counted(k, x.count[k], x.count[k].toLocaleString())).join(', ');
  return [all || t.empty, x.read ? t.read(whenWas(x.read)) : x.said ? '' : t.notRead, x.said].filter(Boolean).join('\n');
}
/** The places of one source that speak of it. */
function Found({ all, onopen }: { all: Hit[]; onopen(id: string): void }) {
  const s = useStyles(), [h] = all;
  const state = h.state === 'replaced' ? h.by?.there ? `${t.replacedBy} ${called(h.by)}` : t.replaced : h.state === 'source-changed' ? t.moved : '';
  return (
    <Row testID="hit" title={called(h)} more={[t.kind(h.kind), whenWas(h.when)].join(' · ')} onPress={() => onopen(h.id)}>
      {state ? <Text of="strong">{state}</Text> : null}
      {all.map((one) => (
        <Pressable key={one.id} role="button" onPress={() => onopen(one.id)} style={({ pressed }) => [s.passage, pressed && s.pressed]}>
          {one.head ? <Text of="small" soft>{one.head}</Text> : null}
          <Text numberOfLines={6}>{(pieces(one) as { text: string; hit?: boolean }[]).map((p, i) => (p.hit ? <B key={i} style={s.hit}>{p.text}</B> : p.text))}</Text>
        </Pressable>
      ))}
      {h.why ? <Text of="small" soft>{`${t.why} “${h.why}”`}</Text> : null}
    </Row>
  );
}
