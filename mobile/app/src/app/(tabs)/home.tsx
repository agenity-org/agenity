// Home (docs/adr/0031): how the project stands, what waits for the person before everything else, who is at work, and what is
// new since they were here. With several projects there is one such page above them. An Agenity from before that shows the
// projects as it knows them.
import { useRouter } from 'expo-router';
import { useEffect, useState, type ReactNode } from 'react';
import { RefreshControl, ScrollView, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { restsTogether, whyTheyRest } from '../../../../../web/src/lib/agentHalt.js';
import frame from '../../../../../web/src/words/frame.js';
import t from '../../words/home.js';
import { Approval } from '../../parts/Approval';
import { AsOf } from '../../parts/AsOf';
import { Badge } from '../../parts/Badge';
import { Bar } from '../../parts/Bar';
import { Button } from '../../parts/Button';
import { Empty } from '../../parts/Empty';
import { Face } from '../../parts/Face';
import { Hero } from '../../parts/Hero';
import { LineNote, Under } from '../../parts/LineNote';
import { Look } from '../../parts/Look';
import { Offer } from '../../parts/Offer';
import { PastBar } from '../../parts/PastBar';
import { Projects } from '../../parts/Projects';
import { Question } from '../../parts/Question';
import { Row, Rows } from '../../parts/Row';
import { Small } from '../../parts/Small';
import { TakeBack } from '../../parts/TakeBack';
import { Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { useCourse } from '../../course';
import { useFocused } from '../../focus';
import { choose, loadHome, useHome, useHomeWatched, type Home as Is, type Item, type Waits } from '../../home';
import { useMoment } from '../../moment';
import { inOneLine, whenWas } from '../../said';
import { itself, useApp } from '../../store';
import { On, SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';

const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.ground }, all: { paddingBottom: SPACE[6] },
  head: { backgroundColor: c.ground, paddingHorizontal: SIZE.side, paddingBottom: SPACE[3] }, top: { flexDirection: 'row', alignItems: 'center', minHeight: SIZE.tap }, name: { flex: 1 }, says: { marginTop: SPACE[1] }, far: { marginTop: SPACE[3] },
  tail: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, old: { marginHorizontal: SIZE.side, marginTop: SPACE[3] }, part: { marginTop: SPACE[5], marginHorizontal: SIZE.side, gap: SPACE[3] }, title: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] },
}));
const pointsOf = (n: number) => String(n);

export default function Home() {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  useHomeWatched(true);
  const { home, at, then, trouble, old, kept } = useHome(), fits = then === useMoment(), // another moment is on its way
    line = useApp((a) => a.line), above = useApp((a) => itself(a.chats));
  const [pulls, pull] = useState(false);
  const chat = (name: string) => router.push({ pathname: '/chat/[name]', params: { name } });
  const away = line.state === 'away' || line.state === 'out';
  if (old) return <View style={s.paper}><On surface="sun"><Above edge={edge.top} home={null} /></On><Text of="small" soft style={s.old}>{w.places.old}</Text><Projects /></View>;
  return (
    <View style={s.paper}>
      <PastBar over={s.c.sun} />
      <On surface="sun"><Above home={home} /></On>
      <ScrollView contentInsetAdjustmentBehavior="never" contentContainerStyle={[s.all, { paddingBottom: edge.bottom + SPACE[6] }]} refreshControl={<RefreshControl refreshing={pulls} tintColor={s.c.ink} onRefresh={async () => { pull(true); await loadHome(); pull(false); }} />}>
        {home && !home.all ? <Project home={home} onopen={() => router.push('/state')} onticket={(number) => router.push({ pathname: '/ticket', params: { team: home.name, number } })} /> : null}
        <LineNote />
        {home && (trouble ? away : kept) ? <AsOf at={at} /> : null}
        <Under>{home && fits ? <>{trouble && !away ? <View style={s.part}><Trouble title={t.notNew(whenWas(new Date(at).toISOString()))} why={trouble} onagain={loadHome} /></View> : null}<Rest home={home} onchat={chat} /></>
          : <View style={s.part}>{trouble || away ? <Trouble title={t.notShown} why={trouble} onagain={loadHome} /> : <Waiting what={t.the} rows={5} />}</View>}</Under>
        {home?.all && !home.projects.length && above ? <View style={s.part}><Button full onPress={() => chat(above.name)}>{t.begin}</Button></View> : null}
      </ScrollView>
    </View>
  );
}

/** The head on the sun: which project, and the way to all that has no place of its own. */
function Above({ edge = 0, home }: { edge?: number; home: Is | null }) {
  const s = useStyles();
  return (
    <View style={[s.head, { paddingTop: edge }]}>
      <Top title={!home || (home.all && !home.projects.length) ? t.title : home.all ? t.all : t.called(home.name)} back={!!home && !home.all && home.names.length > 1} />
      {home?.all && home.projects.length ? <Text of="title" style={s.says} testID="home-says">{home.says}</Text> : null}
    </View>
  );
}
function Top({ title, back }: { title: string; back?: boolean }) {
  const s = useStyles(), router = useRouter();
  return (
    <View style={s.top}>
      {back ? <Button sign="back" label={t.all} onPress={() => { choose(null); }} /> : null}
      <Text of="name" role="heading" numberOfLines={1} style={s.name}>{title}</Text>
      <Button sign="menu" label={w.places.menu} onPress={() => router.push('/menu')} />
    </View>
  );
}
/** How far this project is: with its burn-down, or in one sentence where there is no course of it. */
function Project({ home, onticket, onopen }: { home: Is; onticket(n: number): void; onopen(): void }) {
  const s = useStyles('sun'), known = useCourse(home.name);
  if (known?.course?.many) return <Hero team={home.name} onticket={onticket} onopen={onopen} />;
  return (
    <On surface="sun">
      <View style={s.head}>
        {home.past ? <Text>{t.wasSo(whenWas(home.now))}</Text> : null}
        <Text of="title" testID="home-says">{home.says}</Text>
        {home.of > 0 ? <View style={s.far}><Bar label={home.unit === 'tickets' ? t.tickets : t.points} part={home.proven / home.of} says={t.pointsOf(pointsOf(home.proven), pointsOf(home.of))} more={home.guessed ? t.guessed(home.guessed) : ''} /></View> : null}
        {home.tickets === 'old' ? <Text>{home.tickets_read ? t.oldTickets(whenWas(home.tickets_read)) : t.noServer}</Text> : null}
        <View style={s.far}><Button onPress={onopen}>{frame.toState}</Button></View>
      </View>
    </On>
  );
}

function Part({ title, count, badge, children }: { title?: string; count?: number; badge?: number; children: ReactNode }) {
  const s = useStyles();
  return <View style={s.part}>{title ? <View style={s.title}><Text of="title" role="heading">{title}</Text>{count ? <Text of="name" soft>{count}</Text> : null}<Badge count={badge} /></View> : null}{children}</View>;
}

function Rest({ home, onchat }: { home: Is; onchat(name: string): void }) {
  const s = useStyles(), router = useRouter(), past = !!home.past, now = past ? Date.parse(home.now) : undefined;
  const leads = new Set([home.lead, ...home.projects.map((p) => p.lead)].filter(Boolean));
  const whoIs = (name: string, team: string) => { const is = t.agent(name, leads.has(name)); return home.all && team ? t.of(is, team) : is; };
  const when = (at: string) => whenWas(at, now), line = (...parts: (string | false | undefined)[]) => parts.filter(Boolean).join(' · ');
  const older = home.decided.filter((d) => !home.news.some((n) => n.id === d.id));
  const [all, showAll] = useState(false);
  // What they have just kept stays here until they go, so that they can read what became of it.
  const [kept, setKept] = useState<Item[]>([]), here = useFocused();
  useEffect(() => { if (!here) setKept([]); }, [here]);
  // An approval that they have answered here stays too, with what they said, until they go.
  const [gave, setGave] = useState<Waits[]>([]), waits = past ? [] : home.approvals ?? [], open = home.questions.length + waits.length;
  useEffect(() => { if (!here) setGave([]); }, [here]);
  const asks = [...waits, ...gave.filter((g) => !past && !waits.some((a) => a.id === g.id) && (home.all || g.team === home.name))].sort((a, b) => (a.at < b.at ? -1 : 1));
  const look = [...home.look, ...(past ? [] : kept.filter((k) => !home.look.some((l) => l.id === k.id) && (home.all || k.team === home.name)))].sort((a, b) => (a.at < b.at ? -1 : 1));
  if (home.all && !home.projects.length) return <View style={{ margin: SIZE.side }}><Empty title={t.none}>{t.noneWhy}</Empty></View>;
  return (
    <>
      <Part title={past ? t.forYouThen : t.forYou} badge={past ? 0 : open} count={past ? open : 0}>
        {open ? <Text of="small" soft>{t.only}</Text> : past || t.quiet(home) ? <Text of="small" soft>{past ? t.nothingThen : t.quiet(home)}</Text> : null}
        {past ? null : restsTogether(home.rest ?? []).map((all) => <Text key={all[0].who} testID="rests">{whyTheyRest(all, whoIs)}</Text>)}
        {asks.map((a) => <Approval key={a.id} id={a.id} who={whoIs(a.from, a.team)} when={when(a.at)} onsaid={() => setGave((was) => [...was, a])} />)}
        {home.questions.map((q) => <Question key={q.id} q={q} who={whoIs(q.from, q.team)} when={when(q.at)} past={past} />)}
        {past ? null : <Offer />}
      </Part>
      {look.length ? <Part title={t.look} count={home.look.length}>{look.map((l) => <Look key={l.id} l={l} who={whoIs(l.from, l.team)} when={when(l.at)} past={past} onkept={(k) => setKept((was) => [...was, k])} />)}</Part> : null}
      {home.kept && !past ? <Part><Button onPress={() => router.navigate({ pathname: '/library', params: { whose: 'mine' } })}>{t.mineCount(home.kept)}</Button></Part> : null}
      {home.all ? (
        <Part title={t.projects}><Rows>
          {home.projects.map((p) => <Row key={p.name} testID="project-row" title={t.called(p.name)} more={p.says} tail={<View style={s.tail}>{p.left ? <Small left={p.left} /> : null}<Badge count={past ? 0 : p.for_you} /></View>} onPress={() => { choose(p.name); }} />)}
        </Rows></Part>
      ) : null}
      <Part title={past ? t.workThen : t.work} count={home.work.length}>
        {home.work.length ? <Rows>
          {home.work.map((one) => (
            <Row key={one.name} testID="home-works" title={whoIs(one.name, one.team)} lead={<Face of={{ name: one.name, team: one.team, lead: one.lead }} />} onPress={() => onchat(one.name)}
              more={[one.ticket && `${t.ticket(one.ticket.number)} ${one.ticket.title}`.trim(), past ? one.since && t.since(when(one.since)) : one.step && line(inOneLine(one.step, 160), one.at && when(one.at)), one.model].filter(Boolean).join('\n')} />
          ))}
        </Rows> : <Text of="small" soft>{past ? t.nothingThen : t.nobody}</Text>}
      </Part>
      <Part title={!home.news.length ? undefined : past ? t.newThen : home.first ? t.newFirst : t.newSince(when(home.since))}>
        {home.news.length ? <Rows>
          {home.news.map((n) => (
            <Row key={n.id} testID="home-news" title={t.itWas((t.what as Record<string, string>)[n.kind] ?? n.kind, inOneLine(n.text))} more={line(n.said, n.by ? whoIs(n.by, n.team) : home.all && n.team, when(n.at), n.ticket && t.ticket(n.ticket.number))}
              onPress={n.by ? () => onchat(n.by!) : n.ticket ? () => router.push({ pathname: '/ticket', params: { team: n.team, number: n.ticket!.number } }) : undefined}>
              {n.kind === 'decision' && !past ? <TakeBack id={n.id} /> : null}
            </Row>
          ))}
        </Rows> : <Text soft>{past ? t.sameThen : home.first ? t.sameFirst : t.same(when(home.since))}</Text>}
        {home.more_news ? <Text of="small" soft>{t.more(home.more_news)}</Text> : null}
        {older.length ? <Button aria-expanded={all} onPress={() => showAll(!all)}>{t.decided(older.length)}</Button> : null}
        {all ? <Rows>{older.map((d: Item) => <Row key={d.id} title={inOneLine(d.text)} more={line(whoIs(d.from, d.team), when(d.at))} onPress={() => onchat(d.from)}><TakeBack id={d.id} /></Row>)}</Rows> : null}
      </Part>
    </>
  );
}
