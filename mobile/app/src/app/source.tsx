// Source: a text of the project, open at the place that was asked for, and below it what it belongs to: what it names itself,
// and what speaks of it. Each line has its word and its sentence, and leads to the other one. It is always as it is now.
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Linking, ScrollView, View } from 'react-native';
import { around, boxes, called, rows, said, server, thing } from '../../../../web/src/lib/library.js';
import t from '../../../../web/src/words/library.js';
import { Button } from '../parts/Button';
import { Group } from '../parts/Group';
import { Row, Rows } from '../parts/Row';
import { Sheet } from '../parts/Sheet';
import { Text } from '../parts/Text';
import { Trouble } from '../parts/Trouble';
import { Waiting } from '../parts/Waiting';
import { Words } from '../parts/Words';
import { open, related, type Opened, type Related, type Thing } from '../library';
import { whenWas } from '../said';
import { useApp } from '../store';
import { MONO, LETTER, SPACE, styles } from '../theme';

const FEW = 8, MANY = 50;
const useStyles = styles((c) => ({
  above: { gap: SPACE[2], alignItems: 'flex-start', marginBottom: SPACE[3] }, state: { backgroundColor: c.sunWash, paddingVertical: SPACE[2], paddingHorizontal: SPACE[3], alignSelf: 'stretch' },
  place: { backgroundColor: c.sunWash, borderStartWidth: 4, borderStartColor: c.sun, paddingVertical: SPACE[2], paddingStart: SPACE[2], paddingEnd: SPACE[2], marginVertical: SPACE[2] },
  quote: { borderStartWidth: 1, borderStartColor: c.edge, paddingStart: SPACE[3], alignSelf: 'stretch' },
  code: { fontFamily: MONO, fontSize: LETTER.small.fontSize, lineHeight: LETTER.small.lineHeight, color: c.ink }, under: { marginTop: SPACE[2] },
}));
const words = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '');
type One = Thing & { relation: string; quote: string };

export default function Source() {
  const { team, id: first, repo = '' } = useLocalSearchParams<{ team: string; id: string; repo?: string }>();
  const s = useStyles(), router = useRouter(), up = useApp((a) => a.line.state === 'up');
  const [way, setWay] = useState<{ id: string; title: string }[]>([{ id: first, title: '' }]), { id } = way.at(-1)!, before = way.at(-2);
  const [has, setHas] = useState<Opened | null>(null), [wrong, setWrong] = useState(''), [near, setNear] = useState<Related | null>(null), turn = useRef(0);
  const read = useCallback(async () => {
    const mine = ++turn.current;
    setWrong('');
    related(team, thing(id), FEW).then((got) => mine === turn.current && setNear(got), () => {}); // without it the text still stands there
    try { const got = await open(team, id); if (mine === turn.current) setHas(got); } catch (e) { if (mine === turn.current) setWrong(words(e)); }
  }, [team, id]);
  useEffect(() => { setHas(null); setNear(null); }, [team, id]);
  useEffect(() => { if (up) read(); }, [up, read]);

  const go = (to: string) => setWay((all) => [...all.slice(0, -1), { id, title: has ? called(has) : '' }, { id: to, title: '' }].slice(-20));
  const all = async () => { const mine = turn.current; try { const got = await related(team, thing(id), MANY); if (mine === turn.current) setNear(got); } catch { /* the few stay */ } };

  // The place comes into sight as soon as it is known where it lies.
  const text = useRef(-1), place = useRef(-1), [to, scroll] = useState(0);
  useEffect(() => { text.current = place.current = -1; scroll(0); }, [id]);
  const lies = (which: typeof text) => (e: { nativeEvent: { layout: { y: number } } }) => { which.current = e.nativeEvent.layout.y; if (text.current >= 0 && place.current >= 0) scroll(text.current + place.current); };

  const { up: names, down: named } = (near ? boxes(near) : { up: [], down: [] }) as { up: One[]; down: One[] };
  const line = (x: One, word: string) => <Row key={`${word} ${x.id}`} testID="belongs" title={called(x)} more={[x.quote ? t.line(word, x.quote) : word, x.there ? '' : t.notHere].filter(Boolean).join('\n')} onPress={x.there ? () => go(x.id) : undefined} />;
  const web = /^https?:\/\//.test(has?.url ?? ''), message = (has?.kind === 'message' ? has.id : has?.shown?.message)?.replace(/^message:/, ''); // in which an agent has shown it
  const toMessage = message && has?.chat ? () => { router.back(); router.push({ pathname: '/chat/[name]', params: { name: has.chat!, at: message } }); } : undefined;
  return (
    <Sheet title={has ? called(has) : t.opened} kicker={has ? [t.kind(has.kind), has.when && whenWas(has.when)].filter(Boolean).join(' · ') : undefined} scroll={to}
      actions={web || toMessage ? <>{toMessage ? <Button onPress={toMessage}>{t.toMessage}</Button> : null}{web ? <Button onPress={() => { Linking.openURL(has!.url!).catch(() => {}); }}>{t.open(server(has!.url))}</Button> : null}</> : undefined}>
      {before ? <View style={s.above}><Button onPress={() => setWay((all) => all.slice(0, -1))}>{t.back(before.title)}</Button></View> : null}
      {wrong ? <Trouble title={t.openFailed} why={wrong} onagain={read} /> : !has ? <Waiting what={t.opened} rows={5} /> : (
        <>
          <Above has={has} ongo={go} whole={() => go(id.replace(/#.*$/, ''))} />
          <View onLayout={lies(text)}><Lines has={has} repo={repo} onplace={lies(place)} /></View>
          {has.cut ? <Text of="small" soft style={s.under}>{t.cut}</Text> : null}
          {near ? (
            <Group within title={t.belongs}>
              {names.length || named.length ? <Rows>{names.map((x) => line(x, (t.says as Record<string, string>)[x.relation] ?? x.relation))}{named.map((x) => line(x, (t.isSaid as Record<string, string>)[x.relation] ?? x.relation))}</Rows> : <Text soft>{t.alone}</Text>}
              {near.more ? <View style={[s.above, s.under]}><Button onPress={all}>{t.all(near.up.length + near.down.length + near.more)}</Button></View> : null}
            </Group>
          ) : null}
        </>
      )}
    </Sheet>
  );
}

/** What one has to know before one believes it. */
function Above({ has, ongo, whole }: { has: Opened; ongo(id: string): void; whole(): void }) {
  const s = useStyles(), some = !!has.part && (!!rows(has.place) || !!has.passages);
  const says = has.newer ? t.older : has.state === 'replaced' ? has.by?.there ? t.replacedBy : t.replaced : has.state === 'source-changed' ? has.moved?.length ? t.movedLines(has.moved) : t.moved : '';
  if (!says && !some && !has.shown) return null;
  return (
    <View style={s.above}>
      {says ? <View style={s.state}><Text of="strong">{says}</Text></View> : null}
      {has.newer ? <Button onPress={() => ongo(thing(has.newer!.id))}>{t.now}</Button> : has.state === 'replaced' && has.by?.there ? <Button onPress={() => ongo(has.by!.id)}>{called(has.by)}</Button> : null}
      {has.shown ? <View style={s.quote}><Text>{has.shown.quote}</Text></View> : null}
      {some ? <><Text of="small" soft>{t.partOf}</Text><Button onPress={whole}>{t.whole}</Button></> : null}
    </View>
  );
}

function Lines({ has, repo, onplace }: { has: Opened; repo: string; onplace(e: { nativeEvent: { layout: { y: number } } }): void }) {
  const s = useStyles(), file = has.id.startsWith('file:'), written = file && !/\.(md|markdown|mdx|txt|rst|adoc)(@|#|$)/i.test(has.id); // code: each line stays a line
  if (!file || has.passages) return <View>{has.passages?.length ? has.passages.map((p) => {
    const at = said(p.place), here = p.place === has.place;
    return <View key={p.place} style={here && s.place} onLayout={here ? onplace : undefined} testID={here ? 'place' : undefined}>{at ? <Text of="small" soft>{t.comment(whenWas(at))}</Text> : null}<Words text={p.text} repo={repo} /></View>;
  }) : <Words text={has.text} repo={repo} />}</View>;
  const parts = (around(has) as string[]).map((p, i) => (!p.trim() ? null
    : <View key={i} style={i === 1 && s.place} onLayout={i === 1 ? onplace : undefined} testID={i === 1 ? 'place' : undefined}>{written ? <Text selectable style={s.code}>{p}</Text> : <Words text={p} repo={repo} />}</View>));
  return written ? <ScrollView horizontal><View>{parts}</View></ScrollView> : <View>{parts}</View>;
}
