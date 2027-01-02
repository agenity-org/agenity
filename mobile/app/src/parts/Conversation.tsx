// What the person and one agent wrote each other, and the box to write in; and behind it what this agent did, made and used, and
// what is known of it (One.tsx). What is written in the box goes to the agent from every part. As the page Agents (docs/adr/0078).
import { setStringAsync } from 'expo-clipboard';
import { useRouter } from 'expo-router';
import { memo, useEffect, useMemo, useRef, useState } from 'react';
import { FlatList, Platform, Pressable, View } from 'react-native';
import { KeyboardAvoidingView } from 'react-native-keyboard-controller';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { feel } from '../feel';
import c from '../../../../web/src/words/chat.js';
import own from '../../../../web/src/words/mine.js';
import parts from '../../../../web/src/words/agents.js';
import { nowOf } from '../agents';
import { Button } from './Button';
import { Dots } from './Dots';
import { Face } from './Face';
import { Head } from './Head';
import { Icon } from './Icon';
import { LineNote } from './LineNote';
import { keptAs, Look } from './Look';
import { Noted } from './Noted';
import { Itself, One as OneAgent, type Part } from './One';
import { Question } from './Question';
import { SayBox, type Field } from './SayBox';
import { Tabs } from './Tabs';
import { TakeBack } from './TakeBack';
import { Tap } from './Tap';
import { B, Text } from './Text';
import { Waiting } from './Waiting';
import { Words } from './Words';
import { offTheRecord, wordsOf } from '../mine';
import { useDid } from '../past';
import { inOneLine } from '../said';
import { chatOf, itself, loadChat, look, send, titleOf, useApp, type Message } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { talkWith } from '../voice/talk';
import { clock, dayOf } from '../when';
import { w } from '../words';
import { useDraft } from '../written';

const useStyles = styles((c) => ({
  sought: { backgroundColor: c.sunWash },
  paper: { flex: 1, backgroundColor: c.ground }, list: { paddingHorizontal: SIZE.side, paddingVertical: SPACE[3] },
  day: { alignSelf: 'center', marginTop: SPACE[4], marginBottom: SPACE[2] }, shift: { alignSelf: 'center', textAlign: 'center', maxWidth: 320, marginVertical: SPACE[2] },
  item: { alignSelf: 'stretch', marginTop: SPACE[2], gap: SPACE[1] }, one: { marginTop: 6 }, first: { marginTop: SPACE[4] }, mine: { alignItems: 'flex-end' },
  bubble: { maxWidth: '86%', backgroundColor: c.tint, borderRadius: 18, borderEndEndRadius: 4, paddingHorizontal: 14, paddingVertical: 10 }, pale: { opacity: 0.65 },
  under: { flexDirection: 'row', alignItems: 'center', gap: SPACE[1], marginTop: SPACE[1] }, red: { color: c.red }, again: { textDecorationLine: 'underline' },
  quick: { flexDirection: 'row', gap: SPACE[2], marginTop: SPACE[3] },
  empty: { flex: 1, justifyContent: 'center', gap: SPACE[3], paddingHorizontal: SIZE.side }, middle: { alignSelf: 'center' }, center: { textAlign: 'center' },
  tabs: { paddingVertical: SPACE[2] }, foot: { backgroundColor: c.ground, paddingHorizontal: SPACE[2], paddingTop: SPACE[2] }, note: { paddingHorizontal: SPACE[2], paddingBottom: SPACE[2] },
  newer: { position: 'absolute', bottom: SPACE[3], alignSelf: 'center', backgroundColor: c.ground },
}));

const AT_ONCE = 5 * 60 * 1000;
type Shown = Message & { day: string; first: boolean; last: boolean; about: string; waited: boolean };
const none: Message[] = [], ITS = ['chat', 'steps', 'results', 'record'] as const, ITSELF = ['chat', 'record'] as const;
type View4 = (typeof ITS)[number];

/** at: the message to begin at. view: the part that is open, the conversation itself when it is none of them. */
export function Conversation({ name, at = '', view: asked, onview }: { name: string; at?: string; view?: string; onview(to: View4): void }) {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const chat = useApp((a) => chatOf(a.chats, name));
  const id = useRef(''), views = chat?.itself ? ITSELF : ITS; // one that ends while somebody looks at it stays there
  if (chat?.id) id.current = chat.id;
  const view: View4 = chat?.itself || id.current ? views.find((one) => one === asked) ?? 'chat' : 'chat', did = useDid(view === 'chat' || chat?.itself ? '' : id.current);
  const all = useApp((a) => a.said[name]), inbox = useApp((a) => a.inbox), mine = useApp((a) => a.mine[name] ?? none), up = useApp((a) => a.line.state === 'up');
  const above = useApp((a) => itself(a.chats)?.name);
  // What came by itself, and what was said to it, stands in the Inbox alone (docs/adr/0065).
  const said = useMemo(() => (inbox ? all?.filter((m) => !m.apart || m.id === at || m.id === `alert:${at}`) : all), [all, inbox, at]);
  const [text, write] = useDraft(name);
  const [away, setAway] = useState(false); // the newest message is not in sight
  const list = useRef<FlatList<Shown>>(null), field = useRef<Field>(null), unnoted = useUnnoted(name);
  useEffect(() => look(name), [name]);

  const title = titleOf(chat) || name, low = Math.max(edge.bottom, 10);
  const rows = useMemo(() => {
    const all = [...(said ?? []), ...mine];
    return all.map((m, i): Shown => {
      const same = (o?: Message) => !!o && o.kind !== 'shift' && !!o.by_person === !!m.by_person && Math.abs(+new Date(o.at) - +new Date(m.at)) < AT_ONCE;
      const day = dayOf(m.at), p = all[i - 1];
      const to = m.answers ? all.findIndex((o) => o.id === m.answers) : -1; // what stands right above it needs no word
      return {
        ...m, day: !p || dayOf(p.at) !== day ? day : '', first: !same(p), last: !same(all[i + 1]),
        about: to >= 0 && to < i - 1 ? inOneLine(all[to].body, 90) : '', waited: !!m.at_once?.by && !all.some((o) => o.answers === m.id),
      };
    }).reverse();
  }, [said, mine]);
  const newest = rows[0], sought = at ? rows.findIndex((m) => m.id === at || m.id === `alert:${at}`) : -1, went = useRef('');
  useEffect(() => {
    if (sought < 0 || went.current === at) return;
    went.current = at;
    requestAnimationFrame(() => list.current?.scrollToIndex({ index: sought, viewPosition: 0.5, animated: false }));
  }, [sought, at]);
  const asks = newest && !newest.by_person && newest.kind === 'question' && !newest.item; // of an Agenity that does not know who it is for

  function go(body: string, instead?: Message) {
    feel.tap();
    if (view !== 'chat') onview('chat');
    send(name, body, instead).catch(() => feel.wrong());
    list.current?.scrollToOffset({ offset: 0, animated: true });
  }
  const talk = (agent: string, live: boolean) => { talkWith(agent, live); router.push('/live'); };
  const note = chat?.state === 'starts' ? w.chat.starts : chat?.state === 'off' ? w.chat.off(chat.why) : chat?.state === 'stopped' ? w.chat.stopped(title) : '';

  return (
    <View style={s.paper}>
      <Head title={title} more={chat?.itself ? w.chat.above : chat?.team} face={chat ? <Face of={chat} size={40} /> : null}
        onPress={chat && !chat.itself && chat.team ? () => router.push({ pathname: '/project/[name]', params: { name: chat.team } }) : undefined}
        right={above && above !== name ? <Button full sign="wave" label={w.head.talk} onPress={() => talk(above, true)} /> : null} />
      {chat?.itself || id.current ? <View style={s.tabs}><Tabs label={title} options={views.map((one) => ({ id: one, label: parts.tabs[one] }))} value={view} onchange={onview} /></View> : null}
      <LineNote />
      <KeyboardAvoidingView behavior="padding" keyboardVerticalOffset={8 - low} style={{ flex: 1 }}>
        <View style={{ flex: 1 }}>
          {view !== 'chat' ? chat?.itself ? <Itself c={chat} /> : <OneAgent got={did} part={view as Part} now={chat ? nowOf(chat) : undefined} /> : rows.length ? (
            <FlatList ref={list} inverted data={rows} keyExtractor={(m) => m.id} contentContainerStyle={s.list} role="log"
              keyboardDismissMode="interactive" keyboardShouldPersistTaps="handled" scrollEventThrottle={100}
              maintainVisibleContentPosition={{ minIndexForVisible: 0, autoscrollToTopThreshold: 80 }}
              onScrollToIndexFailed={({ index, averageItemLength }) => { list.current?.scrollToOffset({ offset: index * averageItemLength, animated: false }); setTimeout(() => list.current?.scrollToIndex({ index, viewPosition: 0.5, animated: false }), 100); }} // it has not been drawn yet
              onScroll={(e) => setAway(e.nativeEvent.contentOffset.y > 240)}
              ListHeaderComponent={<View>
                {asks ? <View style={s.quick}><Button full onPress={() => go(w.chat.saysYes)}>{w.chat.yes}</Button><Button onPress={() => go(w.chat.saysNo)}>{w.chat.no}</Button></View> : null}
                {chat?.state === 'works' ? <Dots label={chat.itself ? w.chat.writes : w.chat.works} /> : null}
              </View>}
              renderItem={({ item, index }) => <One m={item} chat={name} title={title} sought={index === sought} onagain={() => go(item.body, item)} />} />
          ) : !said ? <View style={s.empty}>{up ? <Waiting what={w.chat.what} /> : null}</View> : (
            <View style={s.empty}>
              {chat?.itself ? (
                <>
                  <View style={s.middle}><Face of={chat} size={72} /></View>
                  <Text of="title" role="heading" style={s.center}>{w.chat.hello}</Text>
                  <Text soft style={s.center}>{w.chat.helloWhy}</Text>
                  {w.chat.ideas.map((words) => <Button key={words} wide onPress={() => { write(words); field.current?.focus(); }}>{words.trim()}</Button>)}
                </>
              ) : <Text soft style={s.center}>{w.chat.begin(title === w.head.lead ? w.chat.yourLead : title)}</Text>}
            </View>
          )}
          {away && view === 'chat' ? <View style={s.newer}><Button sign="down" onPress={() => list.current?.scrollToOffset({ offset: 0, animated: true })}>{w.chat.newest}</Button></View> : null}
        </View>
        <View style={[s.foot, { paddingBottom: low }]}>
          {at && said && sought < 0 ? <Text of="small" role="alert" style={s.note}>{c.notThere}</Text> : null}
          {note ? <Text of="small" soft role="status" style={s.note}>{note}</Text> : null}
          <Unnoted {...unnoted} />
          <SayBox element={field} value={text} onwrite={write} onsend={go} label={w.chat.to(title)} placeholder={title === w.head.lead ? w.chat.messageLead : w.chat.message(title)}
            voice={<><Button sign="unseen" label={own.off} on={unnoted.off} busy={unnoted.busy} onPress={() => unnoted.turn(!unnoted.off)} />{name === above ? <Button full sign="wave" label={w.head.talk} onPress={() => talk(name, true)} /> : <Button sign="mic" label={chat?.lead ? w.chat.speakLead : w.chat.speak(title)} onPress={() => talk(name, false)} />}</>} />
        </View>
      </KeyboardAvoidingView>
    </View>
  );
}

/** They speak off the record, here and everywhere. The sign in the field begins and ends it, and while it is on a line above the field says so. */
function useUnnoted(name: string) {
  const off = useApp((a) => a.off), [busy, setBusy] = useState(false), [wrong, setWrong] = useState('');
  async function turn(to: boolean) {
    if (busy) return;
    setBusy(true); setWrong('');
    try { await offTheRecord(to); await loadChat(name); } catch (e) { setWrong(wordsOf(e)); }
    setBusy(false);
  }
  return { off, busy, wrong, turn };
}
function Unnoted({ off, busy, wrong, turn }: ReturnType<typeof useUnnoted>) {
  const s = useStyles();
  if (!off && !wrong) return null;
  return (
    <View style={s.note} testID="off-the-record">
      {off ? <><Text of="small" soft role="status">{own.offHere}</Text><Tap busy={busy} onPress={() => turn(false)}>{own.offEnds}</Tap></> : null}
      {wrong ? <Text of="small" role="alert" style={s.red}>{wrong}</Text> : null}
    </View>
  );
}

const One = memo(function One({ m, chat, title, sought, onagain }: { m: Shown; chat: string; title: string; sought?: boolean; onagain(): void }) {
  const s = useStyles();
  const copy = () => { setStringAsync(m.body).then(feel.good, () => {}); };
  if (m.kind === 'shift') return <View><Day day={m.day} /><Text of="tiny" soft style={s.shift}>{m.body}</Text></View>;
  const kind = m.kind && (c.kinds as Record<string, string>)[m.kind], red = !!kind && !['decision', 'look', 'finished'].includes(m.kind!);
  return (
    <View>
      <Day day={m.day} />
      <View style={[s.one, m.first && !m.day && s.first, m.by_person && s.mine, sought && s.sought]} testID={m.says ? 'saying' : 'message'} aria-hidden={m.says}>
        {m.about ? <Text of="small" soft>{c.answers(m.about)}</Text> : null}
        {kind ? <Text of="small" style={red && s.red}><B>{kind}</B></Text> : m.first && !m.by_person ? <Text of="small" aria-hidden><B>{title}</B></Text> : null}
        <Pressable onLongPress={copy} delayLongPress={350} aria-label={w.chat.said(m.by_person ? w.chat.you : title, m.body)} accessibilityHint={w.chat.copy} style={m.by_person ? [s.bubble, (m.waits || m.unsent || m.says) && s.pale] : undefined}>
          {m.by_person ? <Text>{m.body}</Text> : <Words text={m.body} repo={m.repo} />}
        </Pressable>
        {m.unsent && m.waits ? <View style={s.under}><Icon name="clock" size={14} color={s.c.soft} /><Text of="tiny" soft>{m.unsent}</Text></View>
          : m.unsent ? <View style={[s.under, { flexWrap: 'wrap' }]}><Text of="small" style={s.red}>{w.chat.unsent(m.unsent)}</Text><Button onPress={onagain}>{w.chat.again}</Button></View>
          : m.missed ? <Text of="small" style={m.later ? undefined : s.red}>{m.later ? w.chat.later : w.chat.missed}</Text>
          : m.last && !m.says ? <View style={s.under}><Text of="tiny" soft>{clock(m.at)}</Text></View> : null}
        {m.by_person && !m.says && !m.waits ? <Noted name={chat} all={m.noted} not={m.not_noted} body={m.body} /> : null}
        {m.item ? <View style={s.item}><About m={m} /></View> : null}
        {m.at_once ? <View style={s.item} testID="at-once"><Text of="small"><B>{c.atOnce}</B></Text><Text>{m.at_once.text}</Text>{m.waited ? <Text of="small" soft>{c.later(title)}</Text> : null}</View> : null}
      </View>
    </View>
  );
});
/** What can be done with it, or how it ended. */
function About({ m }: { m: Shown }) {
  const item = m.item!;
  if (item.kind === 'question') return !item.ended ? <Question q={item} /> : ['answered', 'in the chat'].includes(item.how ?? '') ? null : <Text of="small" soft>{item.said || c.over}</Text>;
  if (item.kind === 'look') return item.ended ? <Text of="small" soft>{keptAs(item)}</Text> : <Look l={item} />;
  if (item.kind === 'decision') return item.ended ? <Text of="small" soft>{c.tookBack}</Text> : <TakeBack id={item.id} />;
  return null;
}
function Day({ day }: { day: string }) { const s = useStyles(); return day ? <Text of="tiny" soft style={s.day}><B>{day}</B></Text> : null; }
