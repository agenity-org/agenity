// The browser listens in place of the chosen voice, which goes on reading out: the row "Listening"
// under your picture, Voice, and a live conversation with that mix. The microphone of the page is made of
// what the test lets somebody say, and of what is left there of the sound that the page plays.
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { withVoice } from "./browser-voice";
import { paleTexts } from "./contrast";
import { wav } from "../src/lib/speech.js";
import { show, tells } from "./page";

const IOGRID = { voice: "better", place: "iogrid" }, BROWSER = { voice: "browser", place: "browser" }, SMALL = { voice: "small", place: "here" };
const NATURAL = "Natural voice", MINE = "This browser", GOES = "What you say goes to ioGrid";
const MAKER = "Some browsers send what you say to their maker. Chrome, for example, sends it to Google.";
const LISTENS = "Listening", SPEAKS = "Agenity speaks", OFF = "Your microphone is off";
const SECONDS = 2.5; // so long each sentence of the natural voice is

let api: StandIn;
let pageErrors: string[], sent: string[], said: string[], written: number;

test.use({ locale: "en-GB", launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"] } });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.itself = {};
  pageErrors = []; sent = []; said = []; written = 0;
  page.on("pageerror", (e) => pageErrors.push(e.message));
  await page.route("**/api/v1/chats/*/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    sent.push(route.request().postDataJSON().body);
    return route.fulfill({ status: 201, json: { id: route.request().postDataJSON().id } });
  });
  await page.route("**/api/v1/speech/listen*", (route) => { written++; return route.fulfill({ json: { text: "Wrong words." } }); });
  await page.route("**/api/v1/speech/say", async (route) => {
    said.push(route.request().postDataJSON().text);
    await new Promise((done) => setTimeout(done, 1200)); // it has to be made first
    await route.fulfill({ contentType: "audio/wav", body: Buffer.from(wav(Float32Array.from({ length: SECONDS * 16000 }, (_, i) => 0.3 * Math.sin((2 * Math.PI * 220 * i) / 16000)))) }).catch(() => {});
  });
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, "errors on the page").toEqual([]);
});

/** The natural voice is chosen, and its account is there. */
function natural(listen: object = IOGRID) {
  const v = api.voice.voices.find((x: any) => x.id === "better");
  for (const f of ["needs_key", "connect"]) delete v.at[0][f];
  const does = (half: any) => ({ ...IOGRID, name: NATURAL, languages: half.languages, state: "ready" });
  api.voice = { ...api.voice, chosen: true, listen: listen === IOGRID ? does(v.listens) : { ...listen, name: "", languages: [], state: "ready" }, speak: { ...does(v.speaks), voices: v.speaks.voices } };
}
async function opens(page: Page, can = {}) {
  await withVoice(page, can);
  await page.addInitScript(() => {
    const w = window as any, room = new AudioContext(), air = room.createGain(), connect = AudioNode.prototype.connect as any;
    w.leak = 0.15; w.microphones = [];
    navigator.mediaDevices.getUserMedia = async () => {
      await room.resume();
      const to = room.createMediaStreamDestination();
      connect.call(air, to);
      w.microphones.push(to.stream.getAudioTracks()[0]);
      return to.stream;
    };
    // What the page plays comes back into its microphone, more quietly.
    (AudioNode.prototype as any).connect = function (to: any, ...more: any[]) {
      if (to instanceof AudioDestinationNode) {
        const out = this.context.createMediaStreamDestination(), left = room.createGain();
        left.gain.value = w.leak;
        connect.call(this, out);
        connect.call(connect.call(room.createMediaStreamSource(out.stream), left), air);
      }
      return connect.call(this, to, ...more);
    };
    w.somebodySpeaks = (seconds: number) => {
      const tone = room.createOscillator(), loud = room.createGain();
      loud.gain.value = 0.4;
      connect.call(connect.call(tone, loud), air);
      tone.start(); tone.stop(room.currentTime + seconds);
    };
  });
  await page.goto(api.url + "/app/#chat");
}
const rows = (page: Page) => page.getByTestId("voice-rows");
const row = (page: Page) => rows(page).getByLabel("Listening", { exact: true });
const box = (page: Page) => page.getByTestId("setup-voice");
const card = (page: Page, name: string) => box(page).locator(".card").filter({ has: page.locator("b", { hasText: new RegExp(`^${name}$`) }) });
const chosen = (page: Page, name: string) => card(page, name).getByRole("radio");
async function settings(page: Page) {
  await tells(page, "Voice");
  await expect(chosen(page, "No voice")).toBeVisible();
}
const state = (page: Page) => page.getByTestId("talk-state");
const mute = (page: Page) => page.getByTestId("chat-mute");
const comes = (body: string) => { api.messages.push({ id: "a" + body, author: "Agenity", body, created_at: new Date().toISOString() } as any); api.news(); };
const hears = (page: Page, words: string) => page.evaluate((w) => (window as any).ears.at(-1).hears(w), words);
/** How many of the browser's own listeners are on, and how many microphones the page holds. */
const browserEars = (page: Page) => page.evaluate(() => (window as any).ears.filter((e: any) => e.on).length);
const microphones = (page: Page) => page.evaluate(() => (window as any).microphones.filter((t: any) => t.readyState === "live").length);
const somebodySpeaks = (page: Page, seconds: number) => page.evaluate((s) => (window as any).somebodySpeaks(s), seconds);
async function live(page: Page) {
  await show(page, 'Chat');
  await page.getByTestId("talk-live").click();
  await expect(state(page)).toHaveText(LISTENS);
}

for (const [width, theme] of [[1280, "light"], [1280, "dark"], [390, "light"], [390, "dark"]] as const) {
  test(`whom the natural voice does not understand lets the browser listen, ${width} wide, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height: 800 });
    await page.addInitScript((t) => localStorage.setItem("chepherd-theme", t), theme);
    natural();
    await opens(page);
    await settings(page);
    await expect(rows(page).locator(".row > label > span:first-child, .row > .label > span:first-child")).toHaveText(["Microphone", "Speakers", "Spoken language", "Listening", /^Hold to record/, "Style", "Speed"]);
    await expect(row(page).locator("option")).toHaveText([NATURAL, MINE]);
    await expect(row(page).locator("option:checked")).toHaveText(NATURAL);
    await expect(rows(page)).not.toContainText(MAKER);
    await expect(card(page, NATURAL)).toContainText(GOES);
    await page.screenshot({ path: info.outputPath("voice-listens.png") });

    // Whether a switch is on is seen by its knob, on the light page and on the dark one.
    const hold = rows(page).getByRole("switch");
    const apart = () => hold.evaluate((e) => { const n = (v: string) => v.match(/[\d.]+/g)!.slice(0, 3).map(Number), a = n(getComputedStyle(e, "::after").backgroundColor), b = n(getComputedStyle(e).backgroundColor); return a.reduce((sum, x, i) => sum + Math.abs(x - b[i]), 0); });
    for (const on of [true, false]) { await hold.setChecked(on); await expect.poll(apart).toBeGreaterThan(250); }

    await row(page).selectOption(MINE);
    await expect.poll(() => api.voices, "it counts at once").toEqual([{ listen: BROWSER, speak: IOGRID }]);
    await expect(rows(page)).toContainText(MAKER);
    await expect(chosen(page, NATURAL), "it is the chosen voice as before").toBeChecked();
    await expect(page.getByTestId("voice-mix")).toHaveCount(0);
    await expect(page.getByTestId("voice-state")).toHaveText(/^\s*Listening: Your browser does it\.\s*Reading out: It is ready\.\s*$/);
    await expect(card(page, NATURAL), "nothing that is said goes there now").not.toContainText(GOES);
    expect(await paleTexts(page, '[data-testid="voice-rows"]')).toEqual([]);
    expect(await paleTexts(page, '[data-testid="setup-voice"]')).toEqual([]);
    expect(await rows(page).evaluate((e) => e.scrollWidth - e.clientWidth), "nothing sticks out").toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath("browser-listens.png") });
    await card(page, NATURAL).scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath("browser-listens-card.png") });

    await page.reload();
    await settings(page);
    await expect(row(page).locator("option:checked"), "it is kept").toHaveText(MINE);
    await row(page).selectOption(NATURAL);
    await expect.poll(() => api.voices.at(-1)).toEqual({ listen: IOGRID, speak: IOGRID });
    await expect(rows(page)).not.toContainText(MAKER);
    await expect(card(page, NATURAL)).toContainText(GOES);
  });
}

test("where there is nothing to choose there is no such row", async ({ page }) => {
  await opens(page);
  await settings(page);
  await expect(row(page), "the browser does it all").toHaveCount(0);
  await card(page, "No voice").locator("b").click();
  await expect(chosen(page, "No voice")).toBeChecked();
  await expect(row(page), "nobody listens").toHaveCount(0);
  natural();
  await page.reload();
  await settings(page);
  await expect(row(page)).toBeVisible();
  await rows(page).getByLabel("Spoken language").selectOption("Turkish");
  await expect(row(page), "the voice does not know the language, so the browser listens anyway").toHaveCount(0);
});

test("a browser that cannot listen offers it to nobody, and only lets go of it", async ({ page }) => {
  natural();
  await opens(page, { hears: false });
  await settings(page);
  await expect(rows(page).getByLabel("Spoken language")).toBeVisible();
  await expect(chosen(page, NATURAL)).toBeChecked();
  await expect(row(page)).toHaveCount(0);
  natural(BROWSER); // chosen in another browser
  await page.reload();
  await settings(page);
  await expect(row(page).locator("option:checked")).toHaveText(MINE);
  await expect(rows(page)).toContainText("This browser cannot listen. Chrome, Edge and Safari can.");
  await row(page).selectOption(NATURAL);
  await expect.poll(() => api.voices).toEqual([{ listen: IOGRID, speak: IOGRID }]);
  await expect(row(page)).toHaveCount(0);
});

test("another voice listens itself, the same one switched on again does not", async ({ page }) => {
  natural(BROWSER);
  api.voice.speak = { ...api.voice.speak, state: "failed", reason: "It does not answer." };
  await opens(page);
  await settings(page);
  await box(page).getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => api.voices).toEqual([{ listen: BROWSER, speak: IOGRID }]);
  await expect(page.getByTestId("voice-state")).toContainText("Reading out: It is ready.");
  await box(page).getByText("More voices").click();
  await card(page, "Private voice").locator("b").click();
  await box(page).getByRole("button", { name: "Switch it on" }).click();
  await expect.poll(() => api.voices.at(-1), "its card says that what you say stays on the machine").toEqual({ listen: SMALL, speak: SMALL });
  await expect(row(page).locator("option")).toHaveText(["Private voice", MINE]);
  await expect(row(page).locator("option:checked")).toHaveText("Private voice");
});

test("a voice that only listens gives way, and who reads out stays", async ({ page }) => {
  natural();
  api.voice.listen = { voice: "device", place: "device", name: "This device", languages: ["en"], state: "ready" };
  await opens(page);
  await settings(page);
  await expect(row(page).locator("option")).toHaveText(["This device", MINE]);
  await row(page).selectOption(MINE);
  await expect.poll(() => api.voices).toEqual([{ listen: BROWSER, speak: IOGRID }]);
  await expect(chosen(page, NATURAL)).toBeChecked();
  await expect(row(page).locator("option:checked")).toHaveText(MINE);
});

test("a choice that is refused says why, and all stays as it was", async ({ page }) => {
  natural();
  await opens(page);
  await settings(page);
  let refuses = true;
  await page.route("**/api/v1/voice", (route) => (refuses && route.request().method() === "PUT" ? route.fulfill({ status: 400, json: { error: "Natural voice cannot be used yet: ioGrid does not answer." } }) : route.fallback()));
  await row(page).selectOption(MINE);
  await expect(rows(page).getByRole("alert")).toHaveText("Natural voice cannot be used yet: ioGrid does not answer.");
  await expect(row(page).locator("option:checked")).toHaveText(NATURAL);
  await expect(card(page, NATURAL)).toContainText(GOES);
  refuses = false;
  await row(page).selectOption(MINE);
  await expect.poll(() => api.voices).toEqual([{ listen: BROWSER, speak: IOGRID }]);
  await expect(rows(page).getByRole("alert")).toHaveCount(0);
});

test("the last of several quick choices counts, and a card in between", async ({ page }) => {
  natural();
  await opens(page);
  await settings(page);
  let release = () => {}, puts = 0;
  const held = new Promise<void>((done) => { release = done; });
  await page.route("**/api/v1/voice", async (route) => { if (route.request().method() === "PUT" && !puts++) await held; return route.fallback(); });
  await row(page).selectOption(MINE);
  await row(page).selectOption(NATURAL);
  await row(page).selectOption(MINE);
  await row(page).selectOption(NATURAL);
  await card(page, "Your browser's voice").locator("b").click();
  release();
  await expect.poll(() => api.voices).toEqual([{ listen: BROWSER, speak: IOGRID }, { listen: IOGRID, speak: IOGRID }, { listen: BROWSER, speak: BROWSER }]);
  await expect(chosen(page, "Your browser's voice")).toBeChecked();
  await expect(row(page)).toHaveCount(0);
});

test("trying it takes who really listens and who really speaks", async ({ page }) => {
  natural();
  await opens(page);
  await settings(page);
  await row(page).selectOption(MINE);
  await expect(page.getByTestId("voice-state")).toContainText("Listening: Your browser does it.");
  await card(page, NATURAL).getByRole("button", { name: "Try it" }).click();
  const tries = page.getByTestId("voice-try");
  await expect(tries).toContainText("Now say a sentence. Your browser turns your speech into text.", { timeout: 15_000 });
  expect(said.join(" ")).toBe("Hello. This is how I sound.");
  await hears(page, "The coffee is hot");
  await expect(tries).toHaveText("You said: “The coffee is hot”");
  expect(written, "nothing of it went to the natural voice").toBe(0);
});

test("a live conversation goes on with the browser that listens and the natural voice that speaks", async ({ page }) => {
  natural();
  await opens(page);
  await live(page);
  expect(await browserEars(page), "so far the natural voice listens").toBe(0);
  await expect.poll(() => microphones(page)).toBe(1);
  await tells(page, "Voice");
  await row(page).selectOption(MINE);
  await expect.poll(() => browserEars(page), "without a reload").toBe(1);
  await page.keyboard.press("Escape");
  await somebodySpeaks(page, 1);
  await hears(page, "How far is my shop");
  await expect.poll(() => sent, "what the browser understood").toEqual(["How far is my shop"]);
  expect(written, "nothing of it goes to the natural voice").toBe(0);

  comes("It is half done. The rest comes tomorrow.");
  await expect(state(page)).toHaveText(SPEAKS);
  await expect.poll(() => said).toEqual(["It is half done.", "The rest comes tomorrow."]);
  expect(await browserEars(page), "the browser does not write down what the voice says").toBe(0);
  expect(await page.evaluate(() => (window as any).read), "the browser's own voice is silent").toEqual([]);
  await expect(state(page)).toHaveText(LISTENS, { timeout: 15_000 });
  expect(await browserEars(page)).toBe(1);
  expect(sent).toHaveLength(1);
});

test("its own sound from the speakers does not interrupt it, and a person does", async ({ page }) => {
  natural(BROWSER);
  await opens(page);
  await live(page);
  comes("This is long."); // it is heard after more than a second
  await expect(state(page)).toHaveText(SPEAKS);
  const began = Date.now();
  await expect(state(page)).toHaveText(LISTENS, { timeout: 15_000 });
  expect(Date.now() - began, "it was heard to its end").toBeGreaterThan(SECONDS * 1000 - 300); // the page says so only once there is sound

  comes("This is long too. And there is more. And more.");
  await expect.poll(() => said.length).toBeGreaterThan(2); // the second is made while the first is heard
  await page.waitForTimeout(800);
  await expect(state(page)).toHaveText(SPEAKS);
  await somebodySpeaks(page, 0.6);
  await expect(state(page)).toHaveText(LISTENS, { timeout: 1500 });
  expect(await browserEars(page), "and the browser listens to the person").toBe(1);
  await hears(page, "No, wait");
  await expect.poll(() => sent).toEqual(["No, wait"]);
  await page.waitForTimeout(500);
  expect(said, "what is left stands in the chat only").not.toContain("And more.");
});

test("who mutes it while it speaks is not heard, and it speaks to its end", async ({ page }) => {
  natural(BROWSER);
  await opens(page);
  await live(page);
  await hears(page, "Half a sen");
  await mute(page).click();
  await expect(state(page)).toHaveText(OFF);
  expect([await browserEars(page), await microphones(page)], "nobody listens").toEqual([0, 0]);
  await page.waitForTimeout(1200);
  expect(sent, "what was half said is not sent").toEqual([]);
  const half = page.getByTestId("message").filter({ hasText: "Half a sen" });
  await expect(half).toContainText("Not sent. You turned the microphone off while you spoke.");
  await half.getByRole("button", { name: "Delete" }).click();
  await expect(half).toHaveCount(0);
  await mute(page).click();
  await expect.poll(() => browserEars(page)).toBe(1);

  comes("The shop is ready. You can look at it.");
  await expect.poll(() => said.length).toBe(2);
  await expect.poll(() => microphones(page), "it notices who interrupts").toBe(1);
  await mute(page).click();
  expect([await browserEars(page), await microphones(page)], "the microphone is off at once").toEqual([0, 0]);
  await somebodySpeaks(page, 1);
  await page.waitForTimeout(1200);
  await expect(page.getByRole("button", { name: "Stop reading" }), "it speaks on").toBeVisible();
  await expect(state(page)).toHaveText(OFF, { timeout: 15_000 });
  expect([await browserEars(page), await microphones(page)]).toEqual([0, 0]);
  expect(sent).toEqual([]);
  await mute(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  await hears(page, "Thank you");
  await expect.poll(() => sent).toEqual(["Thank you"]);
});

test("a choice while it speaks counts from the next sentence of the person on", async ({ page }) => {
  natural();
  await opens(page);
  await live(page);
  await tells(page, "Voice");
  await expect(row(page)).toBeVisible();
  await page.evaluate(() => { (window as any).leak = 0; }); // the natural voice listens on while it speaks
  comes("This is long. And there is more.");
  await expect.poll(() => said.length).toBe(2);
  await row(page).selectOption(MINE);
  await expect.poll(() => api.voices).toHaveLength(1);
  await expect(page.getByRole("button", { name: "Stop reading" })).toBeVisible();
  await expect(state(page)).toHaveText(LISTENS, { timeout: 15_000 });
  expect(said).toHaveLength(2);
  expect(await browserEars(page)).toBe(1);
  await hears(page, "Good");
  await expect.poll(() => sent).toEqual(["Good"]);
  expect(written).toBe(0);
});

test("a page without the field at the bottom can stop the reading too", async ({ page }) => {
  natural();
  await opens(page);
  await live(page);
  await tells(page, "Voice");
  await expect(page.getByTestId("field")).toHaveCount(0);
  const pair = page.getByTestId("talk-pair"), stop = pair.getByRole("button", { name: "Stop reading" });
  await expect(stop).toHaveCount(0);
  comes("This is long. And there is more.");
  await expect.poll(() => said.length).toBe(2);
  await stop.click();
  await expect(stop).toHaveCount(0);
  await expect(state(page)).toHaveText(LISTENS);
});
