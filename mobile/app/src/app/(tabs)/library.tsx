// Library: one asks what the project knows, and gets the places that say it, each with its source and its age. Nothing is
// summed up. Where nothing speaks of it, it says so. A tap opens the source at its place (../source.tsx). Beside what the
// project knows stands what is the person's own (../../parts/Mine.tsx); which of the two is in the address.
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Pressable, View } from 'react-native';
import { bySource, called, pieces } from '../../../../../web/src/lib/library.js';
import t from '../../../../../web/src/words/library.js';
import own from '../../../../../web/src/words/mine.js';
import { Button } from '../../parts/Button';
import { Empty } from '../../parts/Empty';
import { Group } from '../../parts/Group';
import { Mine } from '../../parts/Mine';
import { Place } from '../../parts/Place';
import { Row, Rows } from '../../parts/Row';
import { SayBox } from '../../parts/SayBox';
import { Switch } from '../../parts/Switch';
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

const FEW = 6, MANY = 20, READS = 4000, FAILS = 10_000, RESTS = 60_000; // so often it looks while something is still to come, while something could not be read, and else
const useStyles = styles((c) => ({
  whose: { marginHorizontal: SIZE.side, marginBottom: SPACE[1] },
  in: { marginHorizontal: SIZE.side, marginTop: SPACE[3], gap: SPACE[3] }, passage: { minHeight: SIZE.tap, paddingVertical: SPACE[1], justifyContent: 'center' }, pressed: { backgroundColor: c.tint }, hit: { backgroundColor: c.sunWash }, more: { marginTop: SPACE[3], alignItems: 'flex-start' },
}));
const words = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '');

export default function Library() {
  const s = useStyles(), router = useRouter(), { team } = useProject(), mine = useLocalSearchParams<{ whose?: string }>().whose === 'mine';
  const whose = <View style={s.whose}><Switch label={own.whose} value={mine ? 'mine' : 'project'} options={[{ id: 'project', label: own.ofProject }, { id: 'mine', label: own.mine }]} onchange={(id) => router.setParams({ whose: id === 'mine' ? id : undefined })} /></View>;
  return <Place title={w.tabs.library} top={whose} which={!mine} past={w.places.libraryNow}>{mine ? <Mine /> : team ? <Of key={team} team={team} /> : null}</Place>;
}
function Of({ team }: { team: string }) {
  const s = useStyles(), router = useRouter(), up = useApp((a) => a.line.state === 'up'), seen = useFocused();
  const [is, setIs] = useState<Is | null>(null), [not, setNot] = useState(false), [wrong, setWrong] = useState('');
  const [text, write] = useState(''), [asked, setAsked] = useState(''), [answer, setAnswer] = useState<Answer | null>(null), [refused, refuse] = useState('');
  const [most, setMost] = useState(FEW), [near, showNear] = useState(false), [other, isOther] = useState(false), turn = useRef(0);
  const load = useCallback(async () => {
    try { setIs(await library(team)); setNot(false); setWrong(''); } catch (e) { if (e instanceof NotYet) setNot(true); else setWrong(words(e)); }
  }, [team]);
  // Something is still to come: the Git server starts, or one of the two was never read.
  const early = !!is?.repo && (!!is.starts || !['repository', 'tickets'].every((of) => is.sources.some((x) => x.source === of && (x.read || x.said)))), some = !!is?.sources.some((x) => x.read || x.said);
  const again = early ? READS : is?.sources.some((x) => x.said) ? FAILS : RESTS;
  useEffect(() => { if (up && seen) load(); }, [up, seen, load]);
  useEffect(() => { if (!up || !seen) return; const looks = setInterval(load, again); return () => clearInterval(looks); }, [again, up, seen, load]);

  async function find(q: string, limit: number) {
    const mine = ++turn.current;
    refuse('');
    try { const got = await search(team, q, limit); if (mine === turn.current) setAnswer(got); } catch (e) { if (mine === turn.current) refuse(words(e)); }
  }
  const asks = (q: string) => { setAsked(q); setAnswer(null); setMost(FEW); showNear(false); isOther(false); find(q, FEW); };
  // An answer belongs to what had been read when it was given. When a source was read again the open question is asked again:
  // what changes nothing is not noticed, and what fails leaves the answer that is there.
  const stands = is ? JSON.stringify([early, is.sources.map((x) => [x.source, x.read, x.said])]) : '', given = useRef('');
  useEffect(() => {
    const was = given.current;
    given.current = stands;
    if (!was || !stands || was === stands || !asked) return;
    if (!answer) { find(asked, most); return; }
    const mine = ++turn.current, waited = early || !answer.results.length && !!answer.not_asked?.length;
    search(team, asked, most).then((got) => { if (mine !== turn.current) return; if (!waited && says(got) !== says(answer)) isOther(true); refuse(''); setAnswer(got); }, () => {});
  }, [stands]);
  const opens = (id: string) => router.push({ pathname: '/source', params: { team, id, repo: is?.repo ?? '' } });

  if (not) return <View style={s.in}><Empty title={w.library.notYet}>{w.places.oldLibrary}</Empty></View>;
  if (is && !is.repo) return <View style={s.in}><Empty title={t.noRepository}>{t.noRepositoryWhy}</Empty></View>;
  if (!is) return <View style={s.in}>{wrong ? <Trouble title={t.failedAll} why={wrong} onagain={load} /> : <Waiting what={t.looking} rows={4} />}</View>;
  const found = bySource(answer?.results ?? []) as Hit[][], soon = early && !!answer && !refused && !answer.results.length, // nothing yet, and not all was read
    close = bySource(answer?.near ?? []) as Hit[][];
  return (
    <>
      <View style={s.in}>
        <SayBox value={text} onwrite={write} label={t.ask} placeholder={t.placeholder} onsend={(q) => asks(q.trim())} />
        {asked ? <Text of="name" role="heading">{`“${asked}”`}</Text> : null}
        {!asked || answer || refused ? null : <Waiting what={t.looking} rows={3} />}
        {refused ? <Trouble title={t.failed} why={refused} onagain={() => find(asked, most)} /> : null}
        {soon ? <Empty title={t.soon}>{is.starts ? t.soonStarts : t.soonReads}</Empty> : answer?.read ? <Text of="small" soft>{t.asOf(whenWas(answer.read))}{other ? <B>{` ${t.other}`}</B> : null}</Text> : null}
        {answer && !found.length && !soon ? <Empty title={answer.not_asked?.length ? t.nothingInRest : t.nothing}>{answer.not_asked?.length ? t.nothingInRestWhy : answer.unknown?.length ? t.unknown(answer.unknown) : t.nothingWhy}</Empty> : null}
        {answer && !found.length && !soon && close.length && !near ? <View style={s.more}><Button onPress={() => showNear(true)}>{t.near}</Button></View> : null}
        {early ? null : answer?.not_asked?.map((x) => <Text key={x.source} of="small" soft>{t.notAsked(x.source, x.why)}</Text>)}
      </View>
      {found.length ? <Group><Rows label={t.answer}>{found.map((all) => <Found key={all[0].id} all={all} onopen={opens} />)}</Rows>{found.length >= most && most < MANY ? <View style={s.more}><Button onPress={() => { setMost(MANY); find(asked, MANY); }}>{t.more}</Button></View> : null}</Group> : null}
      {near && close.length ? <Group title={t.nearIs}><Rows>{close.map((all) => <Found key={all[0].id} all={all} onopen={opens} />)}</Rows></Group> : null}
      {soon ? null : is.starts ? <Group><Empty title={t.starts}>{some ? t.startsBefore : t.startsWhy}</Empty></Group> : !some ? <Group><Empty title={t.first}>{t.firstWhy}</Empty></Group> : null}
      {some && !asked && is.newest.length ? <Group title={t.newest}><Rows>{is.newest.map((x) => <Row key={x.id} title={x.title} more={x.when ? whenWas(x.when) : undefined} onPress={() => opens(x.id)} />)}</Rows></Group> : null}
      {some && !asked ? <Group title={t.sources}><Rows>{is.sources.map((x) => <Row key={x.source} title={(t.from as Record<string, string>)[x.source] ?? x.source} more={holds(x)} />)}</Rows></Group> : null}
    </>
  );
}
const says = (a: Answer) => JSON.stringify([a.results.map((h) => [h.id, h.state, h.text]), a.unknown, a.near?.map((h) => h.id)]);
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
