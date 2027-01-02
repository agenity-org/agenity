// Own: one of what is the person's own: a sentence of theirs, or something they kept. They change its words and where it holds,
// go to the message in which it was said, and forget it. What is forgotten cannot come back, so that takes a second tap, and
// then it says what Agenity could not reach. As the page's (web/src/components/library/Own.svelte).
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useRef, useState } from 'react';
import { View } from 'react-native';
import library from '../../../../web/src/words/library.js';
import t from '../../../../web/src/words/mine.js';
import { Button } from '../parts/Button';
import { Empty } from '../parts/Empty';
import { Holds } from '../parts/Holds';
import { cameFrom } from '../parts/Mine';
import { Sheet } from '../parts/Sheet';
import { Text } from '../parts/Text';
import { Trouble } from '../parts/Trouble';
import { Waiting } from '../parts/Waiting';
import { Words } from '../parts/Words';
import { alter, forget, loadMine, useMine, useMineWatched, wordsOf, type Receipt, type Thing } from '../mine';
import { useApp } from '../store';
import { SPACE, styles } from '../theme';
import { w } from '../words';

const useStyles = styles((c) => ({ said: { borderStartWidth: 6, borderStartColor: c.sun, paddingStart: SPACE[3], marginBottom: SPACE[3] }, under: { marginTop: SPACE[3] }, stays: { marginTop: SPACE[2] } }));
const number = (n: number) => n.toLocaleString();

export default function Own() {
  const { id } = useLocalSearchParams<{ id: string }>(), s = useStyles(), router = useRouter(), { has, trouble } = useMine(), chats = useApp((a) => a.chats);
  useMineWatched();
  // It stays here as it was while Agenity does not have it any more: the receipt speaks of it.
  const last = useRef<Thing | null>(null), is = (last.current = has?.things.find((x) => x.id === id) ?? last.current), kept = is?.kind === 'kept';
  const [busy, setBusy] = useState(''), [wrong, setWrong] = useState(''), [saved, setSaved] = useState(false), [sure, asks] = useState(false), [receipt, setReceipt] = useState<Receipt | null>(null);

  const [place, setPlace] = useState<string | null>(null); // what they choose stands there at once, until it is refused
  async function holds(team: string) {
    setBusy('change'); setWrong(''); setSaved(false); setPlace(team);
    try { await alter(id, { team }); setSaved(true); } catch (e) { setWrong(wordsOf(e)); }
    setPlace(null); setBusy('');
  }
  async function gone() {
    setBusy('forget'); setWrong('');
    try { setReceipt(await forget(id)); } catch (e) { setWrong(wordsOf(e)); }
    setBusy('');
  }
  const leaves = (to: () => void) => () => { router.back(); to(); };
  const close = () => (router.canGoBack() ? router.back() : router.replace('/library?part=memory'));

  if (!is && !has) return <Sheet title={t.one}>{trouble ? <Trouble title={t.failed} why={trouble} onagain={loadMine} /> : <Waiting what={t.looking} />}</Sheet>;
  if (!is) return <Sheet title={t.notThere} actions={<Button full onPress={close}>{t.good}</Button>}><Empty title={t.notThere}>{t.notThereWhy}</Empty></Sheet>;
  if (receipt) return (
    <Sheet title={t.forgotten} actions={<Button full onPress={close}>{t.good}</Button>}>
      <View role="status" testID="receipt">
        <Text>{t.gone(receipt.things, receipt.files, number)}</Text>
        {receipt.stays?.length ? <><Text of="name" role="heading" style={s.under}>{t.stays}</Text>{receipt.stays.map((one) => <Text key={one} style={s.stays}>{(t.stay as Record<string, string>)[one] ?? one}</Text>)}</> : null}
      </View>
    </Sheet>
  );
  return (
    <Sheet title={sure ? t.forgetSure : kept ? t.kept : t.one} kicker={cameFrom(is, chats)} actions={sure
      ? <><Button full busy={busy === 'forget'} onPress={gone}>{busy === 'forget' ? t.forgetting : t.forgetYes}</Button><Button onPress={() => { asks(false); setWrong(''); }}>{t.keepIt}</Button></>
      : <>
        {kept ? null : <Button onPress={leaves(() => router.push({ pathname: '/sentence', params: { id } }))}>{t.change}</Button>}
        {is.chat && is.message ? <Button onPress={leaves(() => router.push({ pathname: '/chat/[name]', params: { name: is.chat!, at: is.message! } }))}>{library.toMessage}</Button> : null}
        <Button onPress={() => { asks(true); setWrong(''); setSaved(false); }}>{t.forget}</Button>
      </>}>
      {kept ? <Words text={is.text} /> : <View style={s.said}><Text of="name">{is.text}</Text></View>}
      {sure ? <Text soft style={s.under}>{t.forgetHow}</Text> : (
        <>
          {is.files?.length ? <Text of="small" soft style={s.under}>{`${is.files.map((f) => f.name).join(', ')}. ${w.places.onlyComputer(is.files.length)}`}</Text> : null}
          {kept ? null : <Holds value={place ?? (is.project ? is.team ?? '' : '')} name={is.team} busy={busy === 'change'} onchange={holds} />}
          {saved ? <Text soft role="status" style={s.under}>{t.saved}</Text> : null}
        </>
      )}
      {wrong ? <Trouble title={sure ? t.notForgotten : t.notSaved} why={wrong} /> : null}
    </Sheet>
  );
}
