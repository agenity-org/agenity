// One thing of the Inbox (docs/adr/0065, 0089): what is asked, what it means, the form for the answer, what waits for it, what was
// said about it, and how it got here. The person can always ask back: whoever wrote it hears it, and it stays open. As the page's
// (web/src/components/inbox/Item.svelte). What an agent wrote runs nothing here, and its files are looked at on the computer.
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useEffect, useRef, useState } from 'react';
import { Linking, Pressable, useWindowDimensions, View } from 'react-native';
import { KeyboardAwareScrollView } from 'react-native-keyboard-controller';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { itemAt, tomorrowMorning, whenIs } from '../../../../../web/src/lib/inbox.js';
import frame from '../../../../../web/src/words/frame.js';
import h from '../../../../../web/src/words/home.js';
import t from '../../../../../web/src/words/inbox.js';
import steps from '../../../../../web/src/words/steps.js';
import { feel } from '../../feel';
import { answers, asksBack, does, drop, sendsAgain, useOut, type Given, type Item } from '../../inbox';
import { Answers } from '../../parts/Answers';
import { Button } from '../../parts/Button';
import { Empty } from '../../parts/Empty';
import { Head } from '../../parts/Head';
import { Icon } from '../../parts/Icon';
import { useWho } from '../../parts/InRow';
import { LineNote, Under } from '../../parts/LineNote';
import { Look } from '../../parts/Look';
import { MessageSign } from '../../parts/MessageSign';
import { ProjectMark } from '../../parts/ProjectMark';
import { SayBox } from '../../parts/SayBox';
import { B, Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { Words } from '../../parts/Words';
import { useReads, wordsOf } from '../../reads';
import { inOneLine, whenWas } from '../../said';
import { MONO, ROUND, SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';
import home from '../../words/home.js';
import { useDraft } from '../../written';

const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.ground }, in: { paddingHorizontal: SIZE.side, paddingTop: SPACE[2], gap: SPACE[3] }, of: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', columnGap: SPACE[2] }, link: { minHeight: SIZE.tap, minWidth: SIZE.tap, justifyContent: 'center', flexShrink: 1 }, under: { textDecorationLine: 'underline' },
  row: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2] }, asked: { paddingStart: SPACE[3], borderStartWidth: 4, borderStartColor: c.line, gap: 2 }, facts: { borderTopWidth: 1, borderTopColor: c.line }, fact: { paddingVertical: SPACE[2], borderBottomWidth: 1, borderBottomColor: c.line, gap: 2 }, red: { color: c.red }, pair: { flexDirection: 'row', flexWrap: 'wrap', columnGap: SPACE[3] }, value: { flexGrow: 1, flexShrink: 1, flexBasis: 170 },
  panel: { gap: SPACE[1], padding: SPACE[3], borderRadius: ROUND.round, backgroundColor: c.tint }, program: { fontFamily: MONO, fontSize: 13, lineHeight: 18, padding: SPACE[3], borderWidth: 1, borderColor: c.edge, borderRadius: ROUND['round-s'] },
  step: { flexDirection: 'row', gap: SPACE[3] }, dot: { width: 10, height: 10, marginTop: 7, borderRadius: 5, borderWidth: 2, borderColor: c.edge }, past: { borderColor: c.good, backgroundColor: c.good }, grow: { flex: 1 }, list: { gap: SPACE[2] },
}));
type Step = { step: { program?: { text: string } }; same: boolean };
type Styles = ReturnType<typeof useStyles>;
const DOTS = /^https?:\/\//;

export default function OneThing() {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets(), { id } = useLocalSearchParams<{ id: string }>(), { is: got, trouble, status, again } = useReads<Item>(itemAt(id)), who = useWho();
  const [put, setPut] = useState<Item | null>(null), is = put?.id === id ? { ...got, ...put } as Item : got; // put: what they have just put off
  const run = useReads<Step>(is?.run ? `/steps/runs/${encodeURIComponent(is.run)}` : '').is;
  const out = useOut().filter((o) => o.of === id), last = out.findLast((o) => o.what === 'answer'), sent = is && !is.ended && last && !last.why ? last : null, under = out.filter((o) => o.what === 'say' && !is?.thread?.some((l) => l.id === o.id));
  const [text, write] = useDraft(`inbox ${id}`), [wrong, setWrong] = useState(''), [busy, setBusy] = useState(false), [opens, setOpens] = useState('');
  const seen = useRef('');
  // Whoever has it open has seen it.
  useEffect(() => { if (is?.unread && seen.current !== id) { seen.current = id; does(id, 'read').catch(() => { seen.current = ''; }); } }, [is?.unread, id]);
  useEffect(() => { if (last?.arrived) { feel.good(); again(); } }, [last?.arrived]);
  // It was not taken: they read why, and can say it again. What stands there now can be another thing.
  useEffect(() => { if (!last?.why) return; feel.wrong(); setWrong(last.why); if (last.typed && !text) write(last.typed); drop(last.id); again(); }, [last?.why]);
  useEffect(() => { if (got) setPut(null); }, [got]);

  const back = () => (router.canGoBack() ? router.back() : router.replace('/inbox'));
  const kind = is?.kind ?? '', form = is?.form ?? '', acts = !!is?.acts && !is.ended, stale = !!run && !run.same, from = is?.to || is?.from || '', called = who(from), mine = !!is?.to, name = (w.parts.messages as Record<string, string>)[kind] ?? t.title;
  const gives = (given: Given, says: string, typed = '') => { setWrong(''); write(''); feel.tap(); answers(is!, says, given, typed); };
  const words = acts && ['question', 'task'].includes(kind) && !['text', 'proof', 'yes'].includes(form), talks = !!is && !sent && (words || !!is.back) && !(acts && ['text', 'proof'].includes(form)) && !(mine && !is.answer);
  async function later(until: string) {
    if (busy) return;
    setBusy(true); setWrong('');
    try { const now = await does(id, 'later', { until }); if (now) setPut(now); again(); } catch (e) { setWrong(wordsOf(e)); }
    setBusy(false);
  }
  const say = (said: string) => { const body = said.trim(); if (words && !body.endsWith('?')) gives({ text: body }, body, said); else { setWrong(''); asksBack(id, body); } };

  return (
    <View style={s.paper}>
      <Head title={name} more={is ? [mine && !is.answer ? t.asked : called, whenWas(is.at)].filter(Boolean).join(', ') : undefined} face={is ? <MessageSign kind={kind} /> : undefined} />
      <LineNote />
      <Under>
        <KeyboardAwareScrollView bottomOffset={SPACE[5]} style={s.grow} keyboardShouldPersistTaps="handled" contentContainerStyle={[s.in, { paddingBottom: edge.bottom + SPACE[6] }]} testID="in-item">
          {!is ? status === 404 ? <Empty title={t.gone} action={<Button onPress={back}>{t.toList}</Button>}>{t.goneWhy}</Empty> : trouble ? <Trouble title={t.troubleOne} why={trouble} onagain={again} /> : <Waiting what={t.thing} rows={3} /> : (
            <>
              <Text of="title" role="heading">{is.title}</Text>
              {is.project || is.ticket ? (
                <View style={s.of}>
                  {is.project ? <><ProjectMark name={is.project} /><Text of="small" soft>{home.called(is.project)}</Text></> : null}
                  {is.ticket ? <Pressable role="link" style={s.link} onPress={() => router.push({ pathname: '/ticket', params: { team: is.project, number: is.ticket! } })}><Text of="small" style={s.under}>{`${t.ticket(is.ticket)} ${inOneLine(is.ticket_title ?? '', 80)}`.trim()}</Text></Pressable> : null}
                </View>
              ) : null}
              {is.question ? <>{inOneLine(is.question, 1e6) !== is.title ? <View style={s.asked}><Text of="small" soft>{t.youAsked(whenWas(is.asked ?? is.at))}</Text><Text>{is.question}</Text></View> : null}<Text of="name" role="heading">{t.theAnswer}</Text></> : null}
              {inOneLine(is.text, 1e6) !== is.title ? <Words text={is.text} /> : null}
              {is.why ? <Text><B>{t.why4}</B> {is.why}</Text> : null}
              {is.meanwhile && acts ? <Text><B>{t.untilThen}</B> {is.meanwhile}</Text> : null}
              {is.facts?.length ? <View style={s.facts} role="group" aria-label={t.facts}>{is.facts.map((f, i) => <View key={i} style={s.fact} testID={f.warns ? 'warns' : 'fact'}><Text of="small" soft={!f.warns} style={f.warns && s.red}>{f.name}</Text>{f.rows ? <Pairs s={s} rows={f.rows} /> : <Text of={f.warns ? 'strong' : 'text'} style={f.warns && s.red}>{f.text}</Text>}</View>)}</View> : null}
              {run ? <View style={s.list}><Button aria-expanded={opens === 'program'} onPress={() => setOpens(opens === 'program' ? '' : 'program')}>{steps.program}</Button>{opens === 'program' ? <Text style={s.program} testID="program">{run.step.program?.text || steps.noProgram}</Text> : null}</View> : null}
              {is.artifact?.id ? <View style={s.row}><Button onPress={() => router.push({ pathname: '/artifact/[id]', params: { id: is.artifact!.id } })}>{t.inLibrary}</Button></View> : null}
              {is.opens?.some((at) => DOTS.test(at)) ? <View style={s.row}>{is.opens.filter((at) => DOTS.test(at)).map((at) => <Button key={at} onPress={() => { Linking.openURL(at).catch(() => {}); }}>{h.open(at)}</Button>)}</View> : null}
              {is.files?.length && form !== 'keep' ? <Text of="small" soft>{`${is.files.map((f) => f.name).join(', ')}. ${w.places.onlyComputer(is.files.length)}`}</Text> : null}

              {form === 'keep' ? <Look l={{ id: is.id, kind, team: is.project, from: is.from, at: is.at, text: is.text, files: is.files, how: is.how, where: is.kept }} past={!!is.ended} onkept={() => { again(); }} />
                : mine && !is.answer && is.state !== 'answered' ? <Way s={s} is={is} who={called} />
                : sent ? <View style={s.panel} role="status"><Text of="strong">{t.youSaid(sent.says)}</Text>{sent.noLine ? <><Text>{t.noLine}</Text><Button onPress={() => drop(sent.id)}>{t.notSent}</Button></> : <Text soft>{sent.arrived ? (sent.missed ? t.toldLater : t.told)(called || frame.agenity) : t.sends}</Text>}</View>
                : acts ? stale ? <Text of="strong" role="status" style={s.red}>{steps.changed}</Text> : <Answers is={is} typed={text} onwrite={write} ongive={gives} />
                : kind === 'news' && form === 'yes' && !is.ended ? <Answers is={is} typed={text} onwrite={write} ongive={gives} />
                : is.ended && kind !== 'answer' ? <Over s={s} is={is} who={called || frame.agenity} mine={mine} missed={!!last?.missed} /> : null}
              {wrong ? <Text of="strong" role="alert" style={s.red}>{wrong}</Text> : null}

              {acts && !sent ? (
                <>
                  <Text of="small" soft>{[is.holds ? t.waits(is.holds.tickets, is.holds.points) : is.over === 'acp' ? t.standsStill(called) : t.waitsNot, is.due && t.needed(whenIs(is.due))].filter(Boolean).join(' ')}</Text>
                  {is.later ? <View style={s.list}><Text of="small" soft>{t.putOff(whenIs(is.later))}</Text><Button busy={busy} onPress={() => later('')}>{t.now}</Button></View>
                    : <Button sign="calendar" busy={busy} label={t.laterUntil(t.tomorrow8)} onPress={() => later(tomorrowMorning())}>{t.tomorrow8}</Button>}
                </>
              ) : null}

              {is.thread?.length || under.length ? (
                <View role="list" aria-label={t.thread} style={s.list} testID="in-thread">
                  {is.thread?.map((l) => <View key={l.id} role="listitem" style={l.me ? s.panel : undefined}><Text of="small" soft>{`${l.me ? t.yours : who(l.from)}, ${whenWas(l.at)}`}</Text>{l.me ? <Text>{l.text}</Text> : <Words text={l.text} />}</View>)}
                  {under.map((o) => <View key={o.id} role="listitem" style={s.panel}><Text of="small" soft>{`${t.yours}, ${whenWas(o.at)}`}</Text><Text>{o.says}</Text>{o.why ? <><Text of="small" style={s.red}>{w.chat.unsent(o.why)}</Text><Button onPress={() => sendsAgain(o.id)}>{w.chat.again}</Button></> : o.noLine ? <><Text of="small" soft>{t.noLine}</Text><Button onPress={() => drop(o.id)}>{t.notSent}</Button></> : null}</View>)}
                </View>
              ) : null}
              {talks ? <SayBox value={text} onwrite={write} label={words ? t.mineHere : t.back} placeholder={words ? t.mineHere : t.backHere} onsend={say} testID="in-say" />
                : acts && !sent && !is.back && ['yes', 'keep'].includes(form) && is.over !== 'rule' ? <Text of="small" soft>{t.nobodyBack}</Text> : null}

              {is.path?.length ? (
                <View style={s.list}>
                  <Pressable role="button" aria-expanded={opens === 'path'} onPress={() => setOpens(opens === 'path' ? '' : 'path')} style={[s.of, { minHeight: SIZE.tap }]}><Icon name={opens === 'path' ? 'down' : 'next'} size={18} color={s.c.soft} /><Text of="strong">{t.path}</Text></Pressable>
                  {opens === 'path' ? <>{is.path.map((p, i) => <View key={i}><Text of="small" soft>{whenWas(p.at)}</Text><Text>{pathOf(p, who)}</Text></View>)}<Text of="small" soft>{`${(t.because as Record<string, string>)[kind] ?? ''} ${t.rule}`.trim()}</Text></> : null}
                </View>
              ) : null}
            </>
          )}
        </KeyboardAwareScrollView>
      </Under>
    </View>
  );
}

function pathOf(p: { what: string; who?: string }, who: (name?: string) => string) {
  const over = t.over as Record<string, string>;
  return p.what === 'over' ? over[p.who ?? ''] ?? over[''] : (t.steps as Record<string, (who: string) => string>)[p.what]?.(who(p.who) || t.yours) ?? p.what;
}

/** What a program would be given, one by one, each space and each line as it is sent. With large letters the value goes below its name. */
function Pairs({ s, rows }: { s: Styles; rows: { name: string; text: string }[] }) {
  const wide = 112 * Math.max(1, useWindowDimensions().fontScale);
  return <View style={s.list}>{rows.map((r, i) => <View key={i} style={s.pair} testID="in-pair"><Text of="small" soft style={{ width: wide, maxWidth: '100%' }}>{r.name}</Text><Text style={s.value}>{r.text}</Text></View>)}</View>;
}

/** What they have asked themselves and nobody has answered yet: where the question is now. */
function Way({ s, is, who }: { s: Styles; is: Item; who: string }) {
  const gone = is.state === 'gone', line = (says: string, past = false) => <View key={says} role="listitem" style={s.step}><View style={[s.dot, past && s.past]} /><Text style={s.grow}>{says}</Text></View>;
  return (
    <View style={s.list}>
      <View role="list" style={s.list}>
        {line(`${t.steps.you()}, ${whenWas(is.at)}`, true)}
        {line(is.got ? t.got(who, whenWas(is.got)) : t.notGot(who), !!is.got)}
        {gone ? line(t.noAnswer) : <>{is.on ? line(t.worksOn(t.ticket(is.on.ticket), is.on.title ?? '')) : is.step ? line(inOneLine(is.step, 200)) : null}{line(is.about ? t.aboutThen(whenIs(is.about)) : t.notMeasured)}</>}
      </View>
      {gone ? null : <Text of="small" soft>{t.comesHere}</Text>}
    </View>
  );
}

/** How it ended: what they have said and what came of it, or why nobody needs it any more. */
function Over({ s, is, who, mine, missed }: { s: Styles; is: Item; who: string; mine: boolean; missed: boolean }) {
  const theirs = is.how === 'answered' || is.how === 'in the chat', over = t.over as Record<string, string>;
  const yes = ['approval', 'news'].includes(is.kind) && theirs && !!is.chose?.length && (is.kind === 'news' ? true : is.over === 'rule' ? is.chose[0] !== is.choices?.at(-1) : is.chose[0] === is.choices?.[0]); // what Agenity does by itself it does for each answer but the last, which is the no
  const became = is.run ? (yes ? steps.saidYes : steps.saidNo) : is.came ? is.came : is.did ? t.isDone : yes && is.over === 'rule' ? t.isBeingDone : is.how === 'answered' && !mine ? (missed ? t.toldLater : t.told)(who) : '';
  return (
    <View style={s.panel} role="status" testID="in-said">
      <Text of="strong">{theirs ? t.youSaid(is.said ?? '') : over[is.how ?? ''] ?? over['']}</Text>
      {theirs ? is.trouble ? <Text of="strong" style={s.red}>{is.trouble}</Text> : became ? <Text>{became}</Text> : null : is.said ? <Text>{is.said}</Text> : null}
    </View>
  );
}
