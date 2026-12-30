// Talk: Agenity itself, to write and to speak with. The chats with the agents are one tap away.
import { View } from 'react-native';
import { Conversation } from '../../parts/Conversation';
import { Place } from '../../parts/Place';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { itself, loadChats, useApp, wake } from '../../store';
import { SIZE } from '../../theme';
import { w } from '../../words';
import Chats from '../chats';

export default function Talk() {
  const name = useApp((a) => itself(a.chats)?.name), chats = useApp((a) => a.chats), line = useApp((a) => a.line), trouble = useApp((a) => a.trouble);
  if (name) return <Conversation name={name} tab />;
  if (chats) return <Chats tab />; // it has no model yet, so one talks with the agents
  const away = line.state === 'away' || line.state === 'out';
  return <Place title={w.tabs.talk}><View style={{ margin: SIZE.side }}>{away || trouble ? <Trouble title={w.chats.trouble} why={away ? line.why : trouble} onagain={away ? wake : loadChats} /> : <Waiting what={w.chats.what} rows={4} />}</View></Place>;
}
