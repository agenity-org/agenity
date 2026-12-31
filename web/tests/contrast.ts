// Measures text contrast in the page (WCAG 2.2, 1.4.3): every piece of text under
// `root` against the colours that lie behind it, with transparency.
import type { Page } from '@playwright/test';

export async function paleTexts(page: Page, root: string, least = 4.5): Promise<string[]> {
  // What changes its colour with a short transition is measured when it is over.
  await page.evaluate(() => Promise.all(document.getAnimations().filter((a) => a.effect?.getComputedTiming().iterations !== Infinity).map((a) => a.finished.catch(() => {}))));
  return page.evaluate(([root, least]) => {
    type C = [number, number, number, number];
    const spot = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!;
    const parse = (v: string): C => {
      const n = (v.match(/-?[\d.]+(e-?\d+)?/g) || []).map(Number);
      if (/^rgba?\(/.test(v)) return [n[0], n[1], n[2], n[3] ?? 1];
      if (v.startsWith('color(srgb ')) return [n[0] * 255, n[1] * 255, n[2] * 255, n[3] ?? 1];
      // Every other way to write a colour: the browser itself paints it.
      if (!CSS.supports('color', v)) throw new Error('no colour: ' + v);
      spot.clearRect(0, 0, 1, 1);
      spot.fillStyle = v;
      spot.fillRect(0, 0, 1, 1);
      const [r, g, b, a] = spot.getImageData(0, 0, 1, 1).data;
      return [r, g, b, a / 255];
    };
    const over = (top: C, back: C, a = top[3]): C => [0, 1, 2].map((i) => top[i] * a + back[i] * (1 - a)).concat(1) as C;
    const light = (c: C) => [0, 1, 2].map((i) => { const x = c[i] / 255; return x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4; })
      .reduce((sum, x, i) => sum + x * [0.2126, 0.7152, 0.0722][i], 0);
    // The colour of a spot in `el`: every ancestor paints its background, and its
    // opacity mixes what is in it with what is behind it.
    const paint = (chain: Element[], text: C | null, back: C): C => {
      if (!chain.length) return text ? over(text, back) : back;
      const css = getComputedStyle(chain[0]);
      return over(paint(chain.slice(1), text, over(parse(css.backgroundColor), back)), back, Number(css.opacity));
    };
    const top = document.querySelector(root)!;
    const hidden = (el: Element) => {
      for (let e = el; e !== top; e = e.parentElement!) {
        if (getComputedStyle(e).display === 'contents') continue; // it has no box, and what is in it can be seen
        const box = e.getBoundingClientRect();
        if (box.width < 2 || box.height < 2) return true; // also what a box of one pixel clips away
      }
      return getComputedStyle(el).visibility !== 'visible';
    };

    const found: string[] = [];
    let measured = 0;
    for (const el of top.querySelectorAll('*')) {
      if (el.closest('svg') || el.tagName === 'OPTION' || hidden(el)) continue;
      const own = [...el.childNodes].filter((n) => n.nodeType === 3).map((n) => n.textContent!.trim()).join(' ').trim();
      const field = el as HTMLInputElement;
      let text = own, css = getComputedStyle(el);
      if (el.matches('input:not([type=checkbox], [type=radio], [type=range]), select')) {
        text = field.value || field.placeholder || '';
        if (!field.value && field.placeholder) css = getComputedStyle(el, '::placeholder');
      }
      if (!text) continue;
      const chain: Element[] = [];
      for (let e: Element | null = el; e; e = e.parentElement) chain.unshift(e);
      const white: C = [255, 255, 255, 1];
      const a = light(paint(chain, parse(css.color), white)), b = light(paint(chain, null, white));
      measured += 1;
      const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
      if (ratio < least) found.push(`${ratio.toFixed(2)} <${el.tagName.toLowerCase()} class="${el.className}"> ${text.slice(0, 50)}`);
    }
    if (!measured) throw new Error('no text found under ' + root);
    return [...new Set(found)];
  }, [root, least] as const);
}

/** #rrggbb as the browser says it. */
export const rgb = (hex: string) => `rgb(${[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).join(', ')})`;
