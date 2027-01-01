// How much work something is for the page. A limit in milliseconds says more about the computer than about the page: one that does something else as well takes
// twice as long for the same. So the page does a fixed piece of work right before and right after, and a limit says how many such pieces something may be: it is the
// same limit on every computer. Counted is the time that the processor gave to the page, not what a clock says: that one counts the other tests too. Only a clock
// sees that the page waits for something, or leaves out pictures. It is compared with what the same clock says of the piece.
import type { Locator, Page } from '@playwright/test';

// The limits are for the build hosts. The machines of GitHub are of more kinds, and the same page was there up to 1.18 times as many pieces as here.
export const WORK = process.env.CI ? 1.15 : 1;
/** A piece that is four times as large, in one picture. On a full computer much at once is slowed more than a little: what lays out hundreds of cards is weighed with this one. */
export const LARGE = 1 / 4;
export const middle = (all: number[]) => [...all].sort((a, b) => a - b)[all.length >> 1];
/** What a clock says of these pictures: how long one takes, how many come in a second, and how long the slowest of twenty takes. */
export function paceOf(gaps: number[]) {
  const all = [...gaps].sort((a, b) => a - b), a_picture = all.reduce((a, b) => a + b, 0) / all.length;
  return { a_picture: +a_picture.toFixed(1), a_second: Math.round(1000 / a_picture), slowest_of_20: Math.round(all[Math.floor(all.length * 0.95)]) };
}

/** To be called before the page is opened. */
export async function speedOf(page: Page) {
  const cdp = await page.context().newCDPSession(page);
  await page.addInitScript(() => {
    if (window !== top) return;
    // With `still` the page begins no other picture until it goes on: so what is counted ends at the same moment each time.
    const w = window as any, next = w.requestAnimationFrame.bind(w), held: FrameRequestCallback[] = [];
    w.still = false;
    w.requestAnimationFrame = (draws: FrameRequestCallback) => next((t: number) => { if (w.still) held.push(draws); else draws(t); });
    w.goesOn = () => { w.still = false; for (const draws of held.splice(0)) w.requestAnimationFrame(draws); };
    w.picture = () => new Promise((goes) => next(() => setTimeout(goes))); // after the next one
    // As the page does it: an answer is read and sorted, and cards are drawn from it. In one go, or a little of it in each of so many pictures.
    w.piece = async (pictures: number) => {
      const said = JSON.stringify(Array.from({ length: Math.ceil(500 / pictures) }, (_, i) => ({ number: i, title: `Piece ${i} of what the bakery wants to have`, labels: ['bread', `day ${i % 7}`], points: i % 8 })));
      for (let n = 0; n < pictures; n++) {
        let things: any[] = [];
        for (let i = 0; i < 12; i++) things = JSON.parse(said).map((one: any) => new Proxy(one, { get: (of, name) => Reflect.get(of, name) })).sort((a: any, b: any) => b.points - a.points || (a.title < b.title ? -1 : 1));
        const all = document.body.appendChild(document.createElement('ul'));
        all.style.cssText = 'position: fixed; inset: 0 auto auto 0; width: 300px; visibility: hidden';
        for (const thing of things.slice(0, Math.ceil(200 / pictures))) {
          const card = document.createElement('li'), name = document.createElement('b'), line = document.createElement('span');
          card.style.cssText = 'display: block; padding: 11px 12px';
          name.textContent = thing.title;
          line.textContent = `Story #${thing.number}, ${thing.points} points`;
          card.append(name, line);
          all.append(card);
          card.getBoundingClientRect();
        }
        await w.picture();
        all.remove();
      }
      await w.picture();
    };
  });
  await cdp.send('Performance.enable', { timeDomain: 'threadTicks' });
  const spent = async () => (await cdp.send('Performance.getMetrics')).metrics.find((m) => m.name === 'TaskDuration')!.value * 1000;
  async function takes<T>(does: () => Promise<T>) {
    await cdp.send('HeapProfiler.collectGarbage'); // what others left behind is not its work
    const before = await spent(), is = await does();
    return { is, ms: (await spent()) - before };
  }
  const piece = async (pictures: number) => {
    const { is, ms } = await takes(() => page.evaluate(async (n) => { const from = performance.now(); await (window as any).piece(n); return performance.now() - from; }, pictures));
    return { ms, clock: is / Math.max(1, pictures) };
  };
  const between = (all: number[]) => { const four = all.sort((a, b) => a - b); return (four[1] + four[2]) / 2; };
  let before: { ms: number; clock: number }[] = [], like = 0;
  /** How many pieces it is, and what a clock says of one (of a picture of it). What moves for a while is compared with a piece that does so too, over so many pictures. */
  async function weighs<T>(does: () => Promise<T>, pictures = 1) {
    if (like !== pictures) {
      for (let i = 0; i < 5; i++) await piece(pictures); // until it takes the same each time
      before = [await piece(pictures), await piece(pictures)];
      like = pictures;
    }
    const { is, ms } = await takes(does);
    await page.evaluate(() => (window as any).goesOn());
    await page.waitForTimeout(400);
    const after = [await piece(pictures), await piece(pictures)], all = [...before, ...after];
    before = after;
    return { is, pieces: +(ms / between(all.map((a) => a.ms))).toFixed(2), one: between(all.map((a) => a.clock)) };
  }
  /** How long a picture takes while somebody does this, and what one of a piece takes. */
  const pace = (does: () => Promise<unknown>) => weighs(async () => {
    const gaps = page.evaluate(() => new Promise<number[]>((done) => {
      const w = window as any, all: number[] = []; let before = performance.now();
      const tick = (t: number) => { all.push(t - before); before = t; if (w.stops) done(all.slice(3)); else requestAnimationFrame(tick); };
      w.stops = false;
      requestAnimationFrame(tick);
    }));
    await does();
    await page.evaluate(() => { (window as any).stops = true; });
    return paceOf(await gaps);
  }, 40);
  return {
    cdp,
    weighs,
    pace,
    /** To be called when the page has been opened again: it has forgotten how a piece goes fast. */
    anew: () => { like = 0; },
    /** From the tap on the name of a place, or of a tab of the page, until so many of what it shows stand there. */
    tap: (name: string, shows: string, many = 1) => page.evaluate(async ([name, shows, many]) => {
      const w = window as any, from = performance.now(), all = () => document.querySelectorAll(shows), there = () => all().length >= many && [...all()].some((e) => e.checkVisibility());
      ['nav.bar a, nav.rail a', 'nav.tabs a'].flatMap((navs) => [...document.querySelectorAll<HTMLElement>(navs)]).filter((a) => a.checkVisibility()).find((a) => a.textContent!.trim().startsWith(name))!.click();
      do await w.picture(); while (!there() && performance.now() - from < 10_000);
      w.still = true;
      return { stands: there(), count: all().length, clock: Math.round(performance.now() - from) };
    }, [name, shows, many] as [string, string, number]),
    /** A finger goes to and fro on it, and is lifted at the left: how much work the steps are, and how much longer a picture takes then. The best of three, as what else happens only adds to it. */
    async finger(on: Locator) {
      await on.scrollIntoViewIfNeeded();
      const box = (await on.boundingBox())!, WAY = 200, at = (step: number) => 150 + 110 * Math.cos(step / 50);
      const touch = (type: string, x: number) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x: box.x + x, y: box.y + box.height / 2 }] } as any);
      const longer: number[] = [], steps: number[] = [], a_second: number[] = [];
      await touch('touchStart', 260);
      for (let n = 0; n < 3; n++) {
        // How many steps a picture gets depends on the computer. So here the page only has to follow.
        const { is, one } = await pace(async () => { for (let step = 1; step <= WAY; step += 2) await touch('touchMove', at(step)); });
        longer.push(+(is.a_picture / one).toFixed(2));
        a_second.push(is.a_second);
        // And here each of 40 pictures gets five.
        steps.push((await weighs(() => on.evaluate(async (e, way) => {
          for (const [n, x] of way.entries()) {
            e.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, pointerId: 1, pointerType: 'touch', clientX: x, clientY: e.getBoundingClientRect().y + 20 }));
            await null; // the page has worked it off
            document.body.getBoundingClientRect();
            if (n % 5 === 4) await (window as any).picture();
          }
        }, Array.from({ length: WAY }, (_, n) => box.x + at(n + 1))), 40)).pieces);
      }
      await touch('touchMove', at(WAY));
      await touch('touchEnd', 0);
      return { pieces: Math.min(...steps), longer: Math.min(...longer), all: { steps, longer, a_second } };
    },
  };
}
