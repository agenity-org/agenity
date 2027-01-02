// Files: what a project knows. One asks, and gets the places that say it, each with its source and its age: nothing is summed up, and where
// nothing speaks of it, it says so. Without a question the files themselves stand here, by their names (docs/adr/0036, 0068). A tap opens
// the source at its place (../app/source.tsx).
//
//   team     the project
//   known    what is known of it: ../library.ts
//   shelf    the files: ../reads.ts. An Agenity that cannot list them for a phone has the last decisions instead
//   some     something of them is chosen in the filter
//   onall    all of them again
//   onmore   more of them
import { useRouter } from 'expo-router';
import { useEffect, useRef, useState } from 'react';
import { Pressable, View } from 'react-native';
import { bySource, called, helps, pathOf, pieces, signOf } from '../../../../web/src/lib/library.js';
import artifacts from '../../../../web/src/words/artifacts.js';
import t from '../../../../web/src/words/library.js';
import { search, type Answer, type Hit, type Known, type Shelf, type Thing } from '../library';
import { wordsOf, type Read } from '../reads';
import { whenWas } from '../said';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Empty } from './Empty';
import { Group } from './Group';
import { Icon, type Sign } from './Icon';
import { Row, Rows } from './Row';
import { SayBox } from './SayBox';
import { B, Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';

const FEW = 6, MANY = 20;
const useStyles = styles((c) => ({
  in: { marginHorizontal: SIZE.side, marginTop: SPACE[2], gap: SPACE[3] }, passage: { minHeight: SIZE.tap, paddingVertical: SPACE[1], justifyContent: 'center' }, pressed: { backgroundColor: c.tint }, hit: { backgroundColor: c.sunWash }, more: { marginTop: SPACE[3], alignItems: 'flex-start' },
}));
export const Nowhere = () => { const s = useStyles(); return <View style={s.in}><Empty title={t.noRepository}>{t.noRepositoryWhy}</Empty></View>; };

export function Files({ team, known, shelf, some: chosen, onall, onmore }: { team: string; known: Known; shelf: Read<Shelf> & { again(): Promise<void> }; some: boolean; onall(): void; onmore?(): void }) {
  const s = useStyles(), router = useRouter(), { is, early, some, again } = known;
  const [text, write] = useState(''), [asked, setAsked] = useState(''), [answer, setAnswer] = useState<Answer | null>(null), [refused, refuse] = useState('');
  const [most, setMost] = useState(FEW), [near, showNear] = useState(false), [other, isOther] = useState(false), turn = useRef(0);
  async function find(q: string, limit: number) {
    const mine = ++turn.current;
    refuse('');
    try { const got = await search(team, q, limit); if (mine === turn.current) setAnswer(got); } catch (e) { if (mine === turn.current) refuse(wordsOf(e)); }
  }
  const asks = (q: string) => { setAsked(q); setAnswer(null); setMost(FEW); showNear(false); isOther(false); find(q, FEW); };
  // An answer belongs to what had been read when it was given. When a source was read again the open question is asked again, and the files are
  // read again: what changes nothing is not noticed, and what fails leaves the answer that is there.
  const stands = is ? JSON.stringify([early, is.sources.map((x) => [x.source, x.read, x.said]), is.scans?.waiting]) : '', given = useRef('');
  useEffect(() => {
    const was = given.current;
    given.current = stands;
    if (!was || !stands || was === stands) return;
    if (!asked) { shelf.again(); return; }
    if (!answer) { find(asked, most); return; }
    const mine = ++turn.current, waited = early || !answer.results.length && !!answer.not_asked?.length;
    search(team, asked, most).then((got) => { if (mine !== turn.current) return; if (!waited && says(got) !== says(answer)) isOther(true); refuse(''); setAnswer(got); }, () => {});
  }, [stands]);
  const opens = (id: string) => router.push({ pathname: '/source', params: { team, id, repo: is?.repo ?? '' } });

  if (is && !is.repo && !is.starts) return <Nowhere />;
  if (!is) return <View style={s.in}>{known.status === 404 ? <Empty title={w.library.notYet}>{w.places.oldLibrary}</Empty> : known.trouble ? <Trouble title={t.failedAll} why={known.trouble} onagain={again} /> : <Waiting what={t.looking} rows={4} />}</View>;
  const found = bySource(answer?.results ?? []) as Hit[][], soon = early && !!answer && !refused && !answer.results.length, // nothing yet, and not all was read
    close = bySource(answer?.near ?? []) as Hit[][], meant = bySource(answer?.meant ?? []) as Hit[][], missing = answer?.not_asked?.filter((x) => !helps(x)) ?? [];
  const list = (all: Hit[][], label?: string) => <Rows label={label}>{all.map((one) => <Found key={one[0].id} all={one} onopen={opens} />)}</Rows>;
  return (
    <>
      <View style={s.in}>
        <SayBox value={text} onwrite={write} label={t.ask} placeholder={t.placeholder} onsend={(q) => asks(q.trim())} />
        {asked ? <Text of="name" role="heading">{`“${asked}”`}</Text> : null}
        {!asked || answer || refused ? null : <Waiting what={t.looking} rows={3} />}
        {refused ? <Trouble title={t.failed} why={refused} onagain={() => find(asked, most)} /> : null}
        {soon ? <Empty title={t.soon}>{is.starts ? t.soonStarts : t.soonReads}</Empty> : answer?.read ? <Text of="small" soft>{t.asOf(whenWas(answer.read))}{other ? <B>{` ${t.other}`}</B> : null}</Text> : null}
        {answer && !found.length && !soon ? <Empty title={missing.length ? t.nothingInRest : t.nothing}>{missing.length ? t.nothingInRestWhy : answer.unknown?.length ? t.unknown(answer.unknown) : t.nothingWhy}</Empty> : null}
        {answer && !found.length && !soon && close.length && !near ? <View style={s.more}><Button onPress={() => showNear(true)}>{t.near}</Button></View> : null}
        {early ? null : missing.map((x) => <Text key={x.source} of="small" soft>{t.notAsked(x.source, x.why)}</Text>)}
      </View>
      {found.length ? <Group>{list(found, t.answer)}{found.length >= most && most < MANY ? <View style={s.more}><Button onPress={() => { setMost(MANY); find(asked, MANY); }}>{t.more}</Button></View> : null}</Group> : null}
      {near && close.length ? <Group title={t.nearIs}>{list(close)}</Group> : null}
      {meant.length ? <Group title={t.meant}><Text of="small" soft>{t.meantHow}</Text>{list(meant)}</Group> : null}
      {soon ? null : is.starts ? <Group><Empty title={t.starts}>{some ? t.startsBefore : t.startsWhy}</Empty></Group> : !some ? <Group><Empty title={t.first}>{t.firstWhy}</Empty></Group> : null}
      {some && !asked ? shelf.status === 404 ? is.newest.length ? <Group title={t.newest} foot={w.library.oldFiles}><Lies all={is.newest} onopen={opens} /></Group> : null
        : <Group title={artifacts.filesTitle}>
            {!shelf.is ? shelf.trouble ? <Trouble title={artifacts.filesFailed} why={shelf.trouble} onagain={shelf.again} /> : <Waiting what={artifacts.filesLooking} rows={5} />
              : shelf.is.files.length ? <Lies all={shelf.is.files} onopen={opens} /> : chosen ? <Empty title={artifacts.filesNone} action={<Button onPress={onall}>{artifacts.all}</Button>} /> : <Empty title={artifacts.filesEmpty} />}
            {shelf.is && onmore && shelf.is.total > shelf.is.files.length ? <View style={s.more}><Button onPress={onmore}>{t.more}</Button></View> : null}
          </Group> : null}
    </>
  );
}
const says = (a: Answer) => JSON.stringify([a.results.map((h) => [h.id, h.state, h.text]), a.unknown, a.near?.map((h) => h.id), a.meant?.map((h) => h.id)]);
/** What lies there, each with its sign, its kind, its place and its day. */
function Lies({ all, onopen }: { all: Thing[]; onopen(id: string): void }) {
  const s = useStyles();
  return <Rows>{all.map((x) => <Row key={x.id} testID="file" title={called(x)} lead={<Icon name={signOf(x.kind) as Sign} size={20} color={s.c.soft} />} more={[t.kind(x.kind), pathOf(x.id), x.when && whenWas(x.when)].filter(Boolean).join(' · ')} onPress={() => onopen(x.id)} />)}</Rows>;
}
/** The places of one source that speak of it. */
function Found({ all, onopen }: { all: Hit[]; onopen(id: string): void }) {
  const s = useStyles(), [h] = all;
  const state = h.state === 'replaced' ? h.by?.there ? `${t.replacedBy} ${called(h.by)}` : t.replaced : h.state === 'source-changed' ? t.moved : '';
  return (
    <Row testID="hit" title={called(h)} more={[t.kind(h.kind), whenWas(h.when)].join(' · ')} onPress={() => onopen(h.id)}>
      {state ? <Text of="strong">{state}</Text> : null}
      {all.map((one) => (
        <View key={one.id}>
          {one.state === 'amended' && one.by ? <Text of="strong">{`${t.clauseChangedBy} ${called(one.by)}`}</Text> : null}
          <Pressable role="button" onPress={() => onopen(one.id)} style={({ pressed }) => [s.passage, pressed && s.pressed]}>
            {one.head ? <Text of="small" soft>{one.head}</Text> : null}
            <Text numberOfLines={6}>{(pieces(one) as { text: string; hit?: boolean }[]).map((p, i) => (p.hit ? <B key={i} style={s.hit}>{p.text}</B> : p.text))}</Text>
          </Pressable>
        </View>
      ))}
      {h.why ? <Text of="small" soft>{`${t.why} “${h.why}”`}</Text> : null}
    </Row>
  );
}
