// What the person and one agent wrote each other, and the box to write in.
import { setStringAsync } from 'expo-clipboard';
import { useLocalSearchParams, useRouter } from 'expo-router';
import { memo, useEffect, useMemo, useRef, useState, type ComponentRef } from 'react';
import { FlatList, Platform, Pressable, Text, TextInput, View } from 'react-native';
import { KeyboardAvoidingView } from 'react-native-keyboard-controller';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { feel } from '../../feel';
import { LineNote, Round } from '../../parts/basics';
import { Dots } from '../../parts/Dots';
import { Face } from '../../parts/Face';
import { Head } from '../../parts/Head';
import { Icon } from '../../parts/Icon';
import { Words } from '../../parts/Words';
import { chatOf, itself, look, send, titleOf, useApp, type Message } from '../../store';
import { styles } from '../../theme';
import { talkWith } from '../../voice/talk';
import { clock, dayOf } from '../../when';

const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.card }, list: { paddingHorizontal: 14, paddingVertical: 14 },
  day: { alignSelf: 'center', color: c.quiet, fontSize: 13, fontWeight: '600', marginTop: 18, marginBottom: 10 },
  shift: { alignSelf: 'center', color: c.quiet, fontSize: 13, lineHeight: 18, textAlign: 'center', maxWidth: 320, marginVertical: 10 },
  one: { marginTop: 5 }, first: { marginTop: 16 }, mine: { alignItems: 'flex-end' },
  bubble: { maxWidth: '86%', backgroundColor: c.mine, borderRadius: 20, borderBottomRightRadius: 6, paddingHorizontal: 15, paddingVertical: 9 },
  bubbleText: { color: c.text, fontSize: 16, lineHeight: 22 },
  under: { flexDirection: 'row', alignItems: 'center', gap: 4, marginTop: 4 }, time: { color: c.quiet, fontSize: 12 },
  kind: { color: c.warn, fontSize: 13, fontWeight: '700', marginBottom: 3 }, bad: { color: c.bad }, wrong: { color: c.bad, fontSize: 13, lineHeight: 18, marginTop: 4 }, again: { fontWeight: '700', textDecorationLine: 'underline' },
  quick: { flexDirection: 'row', gap: 10, marginTop: 12 }, quickOne: { minHeight: 44, borderRadius: 22, paddingHorizontal: 22, justifyContent: 'center', backgroundColor: c.blue }, quickNo: { backgroundColor: c.chip },
  quickText: { color: c.onBlue, fontSize: 16, fontWeight: '600' }, quickNoText: { color: c.text },
  hello: { alignItems: 'center', paddingHorizontal: 24, gap: 10 }, helloHead: { color: c.text, fontSize: 24, fontWeight: '700', letterSpacing: -0.4, marginTop: 8 }, helloText: { color: c.quiet, fontSize: 16, lineHeight: 23, textAlign: 'center' },
  idea: { alignSelf: 'stretch', minHeight: 48, borderRadius: 24, borderWidth: 1, borderColor: c.line2, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 16 }, ideaText: { color: c.text, fontSize: 16 },
  foot: { backgroundColor: c.card, paddingHorizontal: 10, paddingTop: 6 },
  note: { color: c.quiet, fontSize: 14, lineHeight: 19, paddingHorizontal: 10, paddingBottom: 6 },
  box: { flexDirection: 'row', alignItems: 'flex-end', borderWidth: 1, borderColor: c.line2, borderRadius: 26, backgroundColor: c.card2, paddingLeft: 16, paddingRight: 4, paddingVertical: 3 },
  field: { flex: 1, color: c.text, fontSize: 17, lineHeight: 22, maxHeight: 150, paddingTop: 11, paddingBottom: 11, textAlignVertical: 'center' },
  newer: { position: 'absolute', bottom: 12, alignSelf: 'center', flexDirection: 'row', alignItems: 'center', gap: 6, minHeight: 40, borderRadius: 20, paddingHorizontal: 16, backgroundColor: c.card, borderWidth: 1, borderColor: c.line2, shadowColor: '#000', shadowOpacity: 0.15, shadowRadius: 8, shadowOffset: { width: 0, height: 2 }, elevation: 4 }, newerText: { color: c.text, fontSize: 14, fontWeight: '600' },
}));

const drafts = new Map<string, string>();
const HELLO = ['How far are my projects?', 'Start a new project: ', 'I want to speak with a lead myself'];
const KINDS: Record<string, string> = { question: 'A question for you', failure: 'A problem', stuck: 'It is stuck' };
const AT_ONCE = 5 * 60 * 1000;
type Shown = Message & { day: string; first: boolean; last: boolean };
const none: Message[] = [];

export default function Conversation() {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const { name } = useLocalSearchParams<{ name: string }>();
  const chat = useApp((a) => chatOf(a.chats, name));
  const said = useApp((a) => a.said[name]), mine = useApp((a) => a.mine[name] ?? none);
  const above = useApp((a) => itself(a.chats)?.name);
  const [text, write] = useState(drafts.get(name) ?? '');
  const [away, setAway] = useState(false); // the newest message is not in sight
  const list = useRef<FlatList<Shown>>(null), field = useRef<ComponentRef<typeof TextInput>>(null);
  useEffect(() => look(name), [name]);
  useEffect(() => { if (text) drafts.set(name, text); else drafts.delete(name); }, [text]);

  const title = titleOf(chat) || name, low = Math.max(edge.bottom, 10);
  const rows = useMemo(() => {
    const all = [...(said ?? []), ...mine];
    return all.map((m, i): Shown => {
      const same = (o?: Message) => !!o && o.kind !== 'shift' && !!o.by_person === !!m.by_person && Math.abs(+new Date(o.at) - +new Date(m.at)) < AT_ONCE;
      const day = dayOf(m.at), p = all[i - 1];
      return { ...m, day: !p || dayOf(p.at) !== day ? day : '', first: !same(p), last: !same(all[i + 1]) };
    }).reverse();
  }, [said, mine]);
  const newest = rows[0];
  const asks = newest && !newest.by_person && newest.kind === 'question';

  function go(body: string, instead?: Message) {
    feel.tap();
    send(name, body, instead).catch(() => feel.wrong());
    list.current?.scrollToOffset({ offset: 0, animated: true });
  }
  const talk = (agent: string, live: boolean) => { talkWith(agent, live); router.push('/live'); };

  return (
    <View style={s.paper}>
      <Head title={title} more={chat?.itself ? 'Above all your projects' : chat?.team} face={chat ? <Face of={chat} size={38} /> : null}
        onPress={chat && !chat.itself && chat.team ? () => router.push({ pathname: '/project/[name]', params: { name: chat.team } }) : undefined}
        right={above ? <Round icon="wave" label="Talk with Agenity live" color={s.c.link} onPress={() => talk(above, true)} /> : null} />
      <LineNote />
      <KeyboardAvoidingView behavior="padding" keyboardVerticalOffset={8 - low} style={{ flex: 1 }}>
        <View style={{ flex: 1 }}>
          {rows.length || !said ? (
            <FlatList ref={list} inverted data={rows} keyExtractor={(m) => m.id} contentContainerStyle={s.list} role="log"
              keyboardDismissMode="interactive" keyboardShouldPersistTaps="handled" scrollEventThrottle={100}
              maintainVisibleContentPosition={{ minIndexForVisible: 0, autoscrollToTopThreshold: 80 }}
              onScroll={(e) => setAway(e.nativeEvent.contentOffset.y > 240)}
              ListHeaderComponent={<View>
                {asks ? <View style={s.quick}><Quick word="Yes" onPress={() => go('Yes.')} /><Quick word="No" no onPress={() => go('No.')} /></View> : null}
                {chat?.state === 'works' ? <Dots label={chat.itself ? 'Agenity writes' : 'Working on it'} words={!chat.itself} /> : null}
              </View>}
              renderItem={({ item }) => <One m={item} title={title} onagain={() => go(item.body, item)} />} />
          ) : (
            <View style={{ flex: 1, justifyContent: 'center' }}>
              {chat?.itself ? (
                <View style={s.hello}>
                  <Face of={chat} size={72} />
                  <Text style={s.helloHead} role="heading">What shall we do?</Text>
                  <Text style={s.helloText}>I know how far your projects are. What is for a lead, I pass on, and I tell you the answer.</Text>
                  {HELLO.map((words) => <Pressable key={words} role="button" style={({ pressed }) => [s.idea, pressed && { backgroundColor: s.c.chip }]} onPress={() => { write(words); field.current?.focus(); }}><Text style={s.ideaText}>{words}</Text></Pressable>)}
                </View>
              ) : <Text style={s.helloText}>Say what you need. {chat?.lead ? 'Your Tech Lead' : title} answers here.</Text>}
            </View>
          )}
          {away ? <Pressable role="button" style={s.newer} onPress={() => list.current?.scrollToOffset({ offset: 0, animated: true })}><Icon name="down" size={18} color={s.c.text} /><Text style={s.newerText}>Newest</Text></Pressable> : null}
        </View>
        <View style={[s.foot, { paddingBottom: low }]}>
          {chat?.state === 'starts' ? <Text style={s.note} role="status">Agenity is starting. You can write already.</Text> : null}
          {chat?.state === 'off' ? <Text style={s.note} role="status">Agenity cannot answer now: {chat.why}</Text> : null}
          {chat?.state === 'stopped' ? <Text style={s.note} role="status">{title} is stopped and gets no messages. Start it on the page.</Text> : null}
          <View style={s.box}>
            <TextInput ref={field} style={s.field} value={text} onChangeText={write} multiline {...(Platform.OS === 'web' ? { rows: 1 } : {})} placeholder={`Message ${chat?.lead ? 'your Tech Lead' : title}`} placeholderTextColor={s.c.quiet} aria-label={`Message to ${title}`} testID="chat-box" />
            {text.trim() ? <Round icon="up" label="Send" color={s.c.onBlue} ground={s.c.blue} onPress={() => { const body = text; write(''); go(body); }} />
              : <Round icon={name === above ? 'wave' : 'mic'} label={name === above ? 'Talk with Agenity live' : `Speak with ${chat?.lead ? 'your lead' : title}`} onPress={() => talk(name, name === above)} />}
          </View>
        </View>
      </KeyboardAvoidingView>
    </View>
  );
}

function Quick({ word, no, onPress }: { word: string; no?: boolean; onPress(): void }) {
  const s = useStyles();
  return <Pressable role="button" style={({ pressed }) => [s.quickOne, no && s.quickNo, pressed && { opacity: 0.7 }]} onPress={onPress}><Text style={[s.quickText, no && s.quickNoText]}>{word}</Text></Pressable>;
}

const One = memo(function One({ m, title, onagain }: { m: Shown; title: string; onagain(): void }) {
  const s = useStyles();
  const copy = () => { setStringAsync(m.body).then(feel.good, () => {}); };
  if (m.kind === 'shift') return <View><Day day={m.day} /><Text style={s.shift}>{m.body}</Text></View>;
  return (
    <View>
      <Day day={m.day} />
      <View style={[s.one, m.first && !m.day && s.first, m.by_person && s.mine]} testID={m.says ? 'saying' : 'message'} aria-hidden={m.says}>
        {m.kind && KINDS[m.kind] ? <Text style={[s.kind, m.kind !== 'question' && s.bad]}>{KINDS[m.kind]}</Text> : null}
        <Pressable onLongPress={copy} delayLongPress={350} aria-label={`${m.by_person ? 'You' : title}: ${m.body}`} accessibilityHint="Hold to copy" style={m.by_person ? [s.bubble, (m.waits || m.unsent || m.says) && { opacity: 0.65 }] : undefined}>
          {m.by_person ? <Text style={s.bubbleText}>{m.body}</Text> : <Words text={m.body} repo={m.repo} />}
        </Pressable>
        {m.unsent && m.waits ? <View style={s.under}><Icon name="clock" size={13} color={s.c.quiet} /><Text style={s.time}>{m.unsent}</Text></View>
          : m.unsent ? <Text style={s.wrong}>Not sent. {m.unsent} <Text style={s.again} role="button" onPress={onagain}>Send it again</Text></Text>
          : m.missed ? <Text style={s.wrong}>It did not get this message.</Text>
          : m.last && !m.says ? <View style={s.under}><Text style={s.time}>{clock(m.at)}</Text></View> : null}
      </View>
    </View>
  );
});
function Day({ day }: { day: string }) { const s = useStyles(); return day ? <Text style={s.day}>{day}</Text> : null; }
