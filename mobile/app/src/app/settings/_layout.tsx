import me from '../../../../../web/src/words/me.js';
import { TabHead } from '../../parts/TabHead';
import { w } from '../../words';

export default function Layout() { return <TabHead title={w.more.phone} also={{ speech: me.tabs.voice, tell: me.tabs.tell, look: me.tabs.appearance }} more={{ language: w.settings.language, voice: w.settings.voice }} />; }
