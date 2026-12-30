// Library: one asks what the project knows, and gets the passages that say it, each with its source and its age. Nothing is
// summed up. Where nothing speaks of it, it says so.
import { useCallback, useEffect, useRef, useState } from 'react';
import { Linking, View } from 'react-native';
import { Empty } from '../../parts/Empty';
import { Group } from '../../parts/Group';
import { Place } from '../../parts/Place';
import { Row, Rows } from '../../parts/Row';
import { SayBox } from '../../parts/SayBox';
import { B, Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { useProject } from '../../parts/Which';
import { library, NotYet, search, type Answer, type Hit, type Library as Is } from '../../library';
import { whenWas } from '../../said';
import { useApp } from '../../store';
import { SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';

const useStyles = styles(() => ({ in: { marginHorizontal: SIZE.side, marginTop: SPACE[3], gap: SPACE[3] } }));
const web = (to?: string) => (/^https?:\/\//.test(to ?? '') ? { role: 'link' as const, onPress: () => { Linking.openURL(to!).catch(() => {}); } } : {});
const words = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '');

export default function Library() {
  const { team } = useProject();
  return <Place title={w.tabs.library} which past={w.places.libraryNow}>{team ? <Of key={team} team={team} /> : null}</Place>;
}
function Of({ team }: { team: string }) {
  const s = useStyles(), up = useApp((a) => a.line.state === 'up'), t = w.library;
  const [is, setIs] = useState<Is | null>(null), [not, setNot] = useState(false), [wrong, setWrong] = useState('');
  const [text, write] = useState(''), [asked, setAsked] = useState(''), [answer, setAnswer] = useState<Answer | null>(null), turn = useRef(0);
  const load = useCallback(async () => {
    setWrong('');
    try { setIs(await library(team)); setNot(false); } catch (e) { if (e instanceof NotYet) setNot(true); else setWrong(words(e)); }
  }, [team]);
  useEffect(() => { if (up) load(); }, [up, load]);
  async function look(q: string) {
    const mine = ++turn.current;
    setAsked(q); setAnswer(null); setWrong('');
    try { const got = await search(team, q); if (mine === turn.current) setAnswer(got); } catch (e) { if (mine === turn.current) { setWrong(words(e)); } }
  }
  if (not) return <View style={s.in}><Empty title={t.notYet}>{w.places.oldLibrary}</Empty></View>;
  if (is && !is.repo) return <View style={s.in}><Empty title={t.noRepo}>{t.noRepoWhy}</Empty></View>;
  if (!is) return <View style={s.in}>{wrong ? <Trouble title={t.trouble} why={wrong} onagain={load} /> : <Waiting what={t.what} rows={4} />}</View>;
  return (
    <>
      <View style={s.in}>
        <SayBox value={text} onwrite={write} label={t.ask} placeholder={t.ask} onsend={look} />
        {asked ? <Text of="strong" role="heading">{asked}</Text> : null}
        {asked && !answer ? wrong ? <Trouble title={t.trouble} why={wrong} onagain={() => look(asked)} /> : <Waiting what={t.answer} rows={3} /> : null}
        {answer && !answer.results.length ? <Empty title={t.nothing}>{answer.unknown?.length ? t.unknown(answer.unknown) : t.nothingWhy}</Empty> : null}
        {answer?.not_asked?.map((x) => <Text key={x.source} of="small" soft>{x.why}</Text>)}
      </View>
      {answer?.results.length ? <Group><Rows>{answer.results.map((h) => <Found key={h.id} h={h} />)}</Rows></Group> : null}
      {answer && !answer.results.length && answer.near?.length ? <Group title={t.near}><Rows>{answer.near.map((h) => <Found key={h.id} h={h} />)}</Rows></Group> : null}
      {!asked && is.newest.length ? <Group title={t.newest}><Rows>{is.newest.map((x) => <Row key={x.id} title={x.title} more={x.when ? whenWas(x.when) : undefined} {...web(x.url)} />)}</Rows></Group> : null}
      {!asked ? <Group title={t.sources}><Rows>{is.sources.map((x) => <Row key={x.source} title={t.source(x.source)} more={[t.count(x.count), x.said || (x.read ? t.read(whenWas(x.read)) : t.unread)].filter(Boolean).join('\n')} />)}</Rows></Group> : null}
    </>
  );
}
function Found({ h }: { h: Hit }) {
  const t = w.library;
  return (
    <Row testID="hit" title={h.title} more={[h.head, whenWas(h.when), h.state !== 'current' ? h.by ? t.replaced(h.by.title) : t.old : ''].filter(Boolean).join(' · ')} {...web(h.url)}>
      <Text>{h.parts?.length ? h.parts.map((p, i) => (p.hit ? <B key={i}>{p.text}</B> : p.text)) : h.text}</Text>
    </Row>
  );
}
