import { TabHead } from '../../parts/TabHead';
import { w } from '../../words';

export default function Layout() { return <TabHead title={w.menu.settings} more={{ language: w.settings.language, voice: w.settings.voice }} />; }
