// Home (docs/adr/0031, 0066, 0089): how the work stands, of all projects or of the one that the filter has: its progress with the
// burn-down, its quality, its speed and cost. Then who is at work, and what is new since they were here. What waits for the person
// stands in the Inbox, and one strip here leads there. An Agenity that does not count the numbers yet gives the Home from before them,
// and one from before Home the projects as it knows them.
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useState, type ReactNode } from 'react';
import { RefreshControl, ScrollView, View } from 'react-native';
import { restsTogether, whyTheyRest } from '../../../../../web/src/lib/agentHalt.js';
import { SPANS } from '../../../../../web/src/lib/numbers.js';
import frame from '../../../../../web/src/words/frame.js';
import words from '../../../../../web/src/words/home.js';
import { long } from '../../../../../web/src/words/state.js';
import waits from '../../../../../web/src/words/waits.js';
import t from '../../words/home.js';
import { AsOf } from '../../parts/AsOf';
import { Badge } from '../../parts/Badge';
import { Bar } from '../../parts/Bar';
import { Button } from '../../parts/Button';
import { Empty } from '../../parts/Empty';
import { Face } from '../../parts/Face';
import { Hero } from '../../parts/Hero';
import { Offer } from '../../parts/Offer';
import { Part } from '../../parts/Part';
import { Place } from '../../parts/Place';
import { Band, OneProject, Portfolio } from '../../parts/Progress';
import { Projects } from '../../parts/Projects';
import { Scores, Shapes } from '../../parts/Quality';
import { Question } from '../../parts/Question';
import { Questions } from '../../parts/Questions';
import { Row, Rows } from '../../parts/Row';
import { Small } from '../../parts/Small';
import { Speed } from '../../parts/Speed';
import { Tabs } from '../../parts/Tabs';
import { TakeBack } from '../../parts/TakeBack';
import { Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { WaitStrip } from '../../parts/WaitStrip';
import { Waiting } from '../../parts/Waiting';
import { useCourse } from '../../course';
import { choose, loadHome, useHome, useHomeWatched, type Home as Is, type Item } from '../../home';
import { useMoment } from '../../moment';
import { useNumbers, type Span } from '../../numbers';
import { useProject } from '../../project';
import { inOneLine, whenWas } from '../../said';
import { itself, useApp } from '../../store';
import { On, SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';

const useStyles = styles((c) => ({
  in: { flex: 1 }, all: { paddingBottom: SPACE[5] }, head: { backgroundColor: c.ground, paddingHorizontal: SIZE.side, paddingVertical: SPACE[3] }, far: { marginTop: SPACE[3] }, says: { marginHorizontal: SIZE.side },
  tail: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, old: { marginHorizontal: SIZE.side }, strip: { marginHorizontal: SIZE.side, marginTop: SPACE[3], gap: SPACE[3] }, part: { marginTop: SPACE[5], marginHorizontal: SIZE.side, gap: SPACE[3] }, comes: { opacity: 0.5 },
}));
const pointsOf = (n: number) => String(n);
const n = words.numbers, TABS = ['progress', 'quality', 'cost'] as const;
type Tab = (typeof TABS)[number];

export default function Home() {
  const { project } = useProject(), numbers = useNumbers(project);
  useHomeWatched(true);
  return numbers.old ? <Before /> : <Numbered one={project} numbers={numbers} />;
}

/** What is new and who is at work stands below the numbers; both are asked for apart, so one of them stands there without the other. */
function Numbered({ one, numbers }: { one: string; numbers: ReturnType<typeof useNumbers> }) {
  const s = useStyles(), router = useRouter(), { names } = useProject(), { home, at, then, trouble, kept } = useHome(), now = !useMoment(), fits = then === useMoment(), above = useApp((a) => itself(a.chats));
  const { part } = useLocalSearchParams<{ part?: Tab }>(), tab = part && TABS.includes(part) ? part : 'progress', [asked, setSpan] = useState<Span | ''>(''), [pulls, pull] = useState(false), gone = useApp((a) => a.line.state === 'away' || a.line.state === 'out');
  const got = numbers.is, p = one ? got?.projects.find((x) => x.name === one) ?? null : null, sum = p ?? got?.together ?? (got?.projects.length === 1 ? got.projects[0] : null), adds = sum && !sum.trouble ? sum : null;
  const bare = !!p && !got!.past && (!!p.trouble || !p.tickets?.[1]), spans = (got?.past ? SPANS.slice(1) : SPANS) as Span[], span = asked && spans.includes(asked) ? asked : spans[0]; // bare: nothing to count, so nothing to choose either
  const shows = !!got && (one ? !!p : got.projects.length > 0), chat = (name: string) => router.push({ pathname: '/chat/[name]', params: { name } }), onticket = (number: number) => router.push({ pathname: '/ticket', params: { team: one, number } });
  const again = async () => { await Promise.all([loadHome(), numbers.again()]); }, news = !!home && fits && !!home.all === !one; // news: it is of the same projects
  const failed = numbers.trouble && !gone ? <View style={s.part}><Trouble title={n.failed} why={numbers.trouble} onagain={again} /></View> : null;
  return (
    <Place title={one ? t.called(one) : n.title} says={adds && !bare && !numbers.waits ? n.left(adds.left, adds.of, adds.unit) : ''} place="home" still field
      tabs={<Tabs<Tab> label={frame.home} options={TABS.map((id) => ({ id, label: words.page.tabs[id] }))} value={tab} onchange={(id) => router.setParams({ part: id })} />}>
      <ScrollView style={s.in} contentInsetAdjustmentBehavior="never" contentContainerStyle={s.all} refreshControl={<RefreshControl refreshing={pulls} tintColor={s.c.ink} onRefresh={async () => { pull(true); await again(); pull(false); }} />}>
        {home && (trouble ? gone : kept) ? <AsOf at={at} /> : null}
        {news && now ? <WaitStrip project={one} count={home.questions.length + (home.approvals?.length ?? 0) + home.look.length} items={waitsOf(home)} /> : null}
        {failed ?? (!got ? <View style={s.part}>{gone ? <Trouble title={n.failed} why="" onagain={again} /> : <Waiting what={n.what} rows={5} />}</View> : null)}
        {got && !shows ? <View style={s.part}><Empty title={t.none} action={above && !got.past ? <Button full onPress={() => chat(above.name)}>{t.begin}</Button> : undefined}>{t.noneWhy}</Empty></View> : null}
        {got && shows ? (
          <View style={numbers.waits && s.comes} aria-busy={numbers.waits} testID="numbers">
            {tab === 'progress' ? (
              <>
                {bare ? null : <Band got={got} sum={adds} span={span} spans={spans} onspan={setSpan} />}
                {news ? <Halts home={home} /> : null}
                {p ? <OneProject key={one} got={got} p={p} span={span} bare={bare} waits={numbers.waits} onticket={onticket} /> : <Portfolio got={got} span={span} />}
                {got.waits ? <Part title={waits.title}><Rows><Row title={waits.home(got.waits)} more={got.waits.since ? waits.longest(long(Math.max(0, Date.parse(got.now) - Date.parse(got.waits.since))), t.called(got.waits.for)) : ''} testID="home-waits" /></Rows></Part> : null}
              </>
            ) : tab === 'cost' ? <Speed got={got} p={p} onticket={onticket} /> : p ? <><Scores team={one} /><Questions team={one} part="quality" /></> : <Shapes projects={got.projects} />}
          </View>
        ) : null}
        {tab === 'progress' && news ? <Rest home={home} onchat={chat} within /> : null}
        {p && names.includes(one) && tab !== 'quality' ? <Part><Rows><Row testID="more-of-it" title={tab === 'cost' ? n.allCost : n.all} more={tab === 'cost' ? n.allCostSays : n.allSays} onPress={() => router.push({ pathname: '/state', params: { part: tab } })} /></Rows></Part> : null}
      </ScrollView>
    </Place>
  );
}

/** Home of an Agenity that does not count the numbers yet. */
function Before() {
  const s = useStyles(), router = useRouter();
  const { home, at, then, trouble, old, kept } = useHome(), fits = then === useMoment(), // another moment is on its way
    line = useApp((a) => a.line), above = useApp((a) => itself(a.chats));
  const [pulls, pull] = useState(false);
  const chat = (name: string) => router.push({ pathname: '/chat/[name]', params: { name } });
  const away = line.state === 'away' || line.state === 'out', past = !!home?.past;
  if (old) return <Place title={t.title} place="home" still field><Text of="small" soft style={s.old}>{w.places.old}</Text><Projects /></Place>;
  return (
    <Place title={!home || home.all ? t.title : t.called(home.name)} place="home" still field>
      <ScrollView style={s.in} contentInsetAdjustmentBehavior="never" contentContainerStyle={s.all} refreshControl={<RefreshControl refreshing={pulls} tintColor={s.c.ink} onRefresh={async () => { pull(true); await loadHome(); pull(false); }} />}>
        {home?.all && home.projects.length ? <Text of="name" style={s.says} testID="home-says">{home.says}</Text> : null}
        {home && fits && !past ? <WaitStrip project={home.all ? '' : home.name} count={home.questions.length + (home.approvals?.length ?? 0) + home.look.length} items={waitsOf(home)} /> : null}
        {home && !home.all ? <Project home={home} onopen={() => router.push('/state')} onticket={(number) => router.push({ pathname: '/ticket', params: { team: home.name, number } })} /> : null}
        {home && (trouble ? away : kept) ? <AsOf at={at} /> : null}
        {home && fits ? <>{trouble && !away ? <View style={s.part}><Trouble title={t.notNew(whenWas(new Date(at).toISOString()))} why={trouble} onagain={loadHome} /></View> : null}<Rest home={home} onchat={chat} /></>
          : <View style={s.part}>{trouble || away ? <Trouble title={t.notShown} why={trouble} onagain={loadHome} /> : <Waiting what={t.the} rows={5} />}</View>}
        {home?.all && !home.projects.length && above ? <View style={s.part}><Button full onPress={() => chat(above.name)}>{t.begin}</Button></View> : null}
      </ScrollView>
    </Place>
  );
}
/** What waits for them, as Home knows it: an Agenity without an Inbox says it with this. */
const waitsOf = (home: Is) => [...(home.approvals ?? []).map((a) => ({ id: a.id, kind: 'approval', title: inOneLine(a.title, 120) })), ...home.questions.map((q) => ({ id: q.id, kind: 'question', title: inOneLine(q.text, 120) })), ...home.look.map((l) => ({ id: l.id, kind: 'look', title: inOneLine(l.text, 120) }))];

/** How far this project is: with its burn-down, or in one sentence where there is no course of it. */
function Project({ home, onticket, onopen }: { home: Is; onticket(n: number): void; onopen(): void }) {
  const s = useStyles(), known = useCourse(home.name);
  if (known?.course?.many) return <Hero team={home.name} onticket={onticket} onopen={onopen} />;
  return (
    <On surface="sun">
      <Sunny>
        {home.past ? <Text>{t.wasSo(whenWas(home.now))}</Text> : null}
        <Text of="title" testID="home-says">{home.says}</Text>
        {home.of > 0 ? <View style={s.far}><Bar label={home.unit === 'tickets' ? t.tickets : t.points} part={home.proven / home.of} says={t.pointsOf(pointsOf(home.proven), pointsOf(home.of))} more={home.guessed ? t.guessed(home.guessed) : ''} /></View> : null}
        {home.tickets === 'old' ? <Text>{home.tickets_read ? t.oldTickets(whenWas(home.tickets_read)) : t.noServer}</Text> : null}
        <View style={s.far}><Button onPress={onopen}>{frame.toState}</Button></View>
      </Sunny>
    </On>
  );
}
function Sunny({ children }: { children: ReactNode }) { const s = useStyles(); return <View style={s.head}>{children}</View>; }

function useNames(home: Is) {
  const leads = new Set([home.lead, ...home.projects.map((p) => p.lead)].filter(Boolean));
  return (name: string, team: string) => { const is = t.agent(name, leads.has(name)); return home.all && team ? t.of(is, team) : is; };
}
/** Who cannot go on, and why; and what Agenity offers to do about the whole. */
function Halts({ home }: { home: Is }) {
  const s = useStyles(), whoIs = useNames(home), rest = home.past ? [] : restsTogether(home.rest ?? []);
  return (
    <>
      {rest.length ? <View style={s.strip}>{rest.map((all) => <Text key={all[0].who} testID="rests">{whyTheyRest(all, whoIs)}</Text>)}</View> : null}
      {home.past ? null : <View style={s.strip}><Offer /></View>}
    </>
  );
}
/** within: the numbers stand above it, with the projects. */
function Rest({ home, onchat, within }: { home: Is; onchat(name: string): void; within?: boolean }) {
  const s = useStyles(), router = useRouter(), past = !!home.past, now = past ? Date.parse(home.now) : undefined, whoIs = useNames(home);
  const when = (at: string) => whenWas(at, now), line = (...parts: (string | false | undefined)[]) => parts.filter(Boolean).join(' · ');
  const older = home.decided.filter((d) => !home.news.some((n) => n.id === d.id));
  const [all, showAll] = useState(false);
  if (home.all && !home.projects.length) return within ? null : <View style={{ margin: SIZE.side }}><Empty title={t.none}>{t.noneWhy}</Empty></View>;
  return (
    <>
      {within ? null : <Halts home={home} />}
      {past && home.questions.length ? <Part title={t.forYouThen} count={home.questions.length}>{home.questions.map((q) => <Question key={q.id} q={q} who={whoIs(q.from, q.team)} when={when(q.at)} past />)}</Part> : null}
      {home.all && !within ? (
        <Part title={t.projects} count={home.projects.length}><Rows>
          {home.projects.map((p) => <Row key={p.name} testID="project-row" title={t.called(p.name)} more={p.says} tail={<View style={s.tail}>{p.left ? <Small left={p.left} /> : null}<Badge count={past ? 0 : p.for_you} /></View>} onPress={() => { choose(p.name); }} />)}
        </Rows></Part>
      ) : null}
      <Part title={past ? t.workThen : t.work} count={home.work.length}>
        {home.work.length ? <Rows>
          {home.work.map((one) => (
            <Row key={one.name} testID="home-works" title={whoIs(one.name, one.team)} lead={<Face of={one} />} onPress={() => onchat(one.name)}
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
      {home.kept && !past ? <Part><Button onPress={() => router.navigate({ pathname: '/library', params: { part: 'memory' } })}>{t.mineCount(home.kept)}</Button></Part> : null}
    </>
  );
}
