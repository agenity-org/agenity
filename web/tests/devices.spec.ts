// Which microphone hears the person and which speaker they hear, with the pretended devices of
// Chromium. They hear nothing for some seconds, and then somebody who speaks.
import { writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { paleTexts } from "./contrast";
import { silence, voice, withVoice } from "./browser-voice";
import { canHearChosen } from "../src/lib/devices.js";
import { wav } from "../src/lib/speech.js";

const FILE = join(tmpdir(), `agenity-quiet-microphone-${process.pid}.wav`);
writeFileSync(FILE, Buffer.from(wav(Float32Array.from([...silence(8), ...voice(3), ...silence(30)]))));
test.use({ locale: "en-GB", launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", `--use-file-for-fake-audio-capture=${FILE}`] } });

const ONE = "Fake Audio Input 1", TWO = "Fake Audio Input 2", LOUDSPEAKER = "Fake Audio Output 1";
const ODD = [130]; // milliseconds: the pretended voice has two beats in a second, and is silent between them
let api: StandIn;
let pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  pageErrors = [];
  page.on("pageerror", (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, "errors on the page").toEqual([]);
});

const line = (page: Page) => page.getByTestId("talk-aloud-state");
const rows = (page: Page) => page.getByTestId("voice-rows");
const row = (page: Page, name: string) => rows(page).getByLabel(name, { exact: true });
const bar = (where: ReturnType<typeof line>) => where.getByTestId("mic-level").locator("i").evaluate((e) => parseFloat((e as HTMLElement).style.width));
/** From which microphone the one that listens now gets its sound: undefined is the browser's own choice. */
const from = (page: Page) => page.evaluate(() => (window as any).ears.filter((e: any) => e.on).map((e: any) => e.from ?? "its own"));
/** The browser has opened its microphone for the one that listens. */
const begins = (page: Page) => page.evaluate(() => (window as any).ears.at(-1).onaudiostart());
async function talks(page: Page, can = {}) {
  await withVoice(page, can);
  await page.goto(api.url + "/app/");
  await page.getByRole("tab", { name: "Chat" }).first().click();
  if (page.viewportSize()!.width < 640) await page.getByTestId("chat-row").first().click(); // a phone shows the list first
  await page.getByTestId("talk-aloud").click();
}
async function settings(page: Page) {
  await page.getByLabel(/^(Account menu|More controls)$/).click();
  await page.getByRole("menuitem", { name: "Settings" }).click();
  await page.getByRole("button", { name: "♪ Voice" }).click();
}

for (const width of [1280, 390]) {
  test(`who is not heard is told so, and takes another microphone (${width} wide)`, async ({ page }, info) => {
    await page.setViewportSize({ width, height: 800 });
    await talks(page);
    expect(await from(page), "it listens in the click already").toEqual(["its own"]);
    await begins(page);
    const silent = line(page).getByTestId("mic-silent");
    await expect(silent).toContainText("so far. If you are speaking, choose another microphone in the voice settings, or look whether it is muted.", { timeout: 7000 });
    await page.screenshot({ path: info.outputPath("silent.png") });
    expect(await paleTexts(page, '[data-testid="talk-aloud-state"]')).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), "nothing sticks out").toBeLessThanOrEqual(0);

    await expect.poll(() => bar(line(page)), { message: "the bar moves with the voice", timeout: 9000, intervals: ODD }).toBeGreaterThan(20);
    await expect(silent).toBeEmpty();

    await line(page).getByRole("button", { name: "Voice settings" }).click();
    await row(page, "Microphone").selectOption(ONE);
    await expect.poll(() => from(page)).toEqual([ONE]);
    await expect(rows(page)).toContainText("Microphone");
    await page.screenshot({ path: info.outputPath("rows.png") });
    expect(await paleTexts(page, '[data-testid="voice-rows"]')).toEqual([]);
    expect(await rows(page).evaluate((e) => e.scrollWidth - e.clientWidth), "nothing sticks out").toBeLessThanOrEqual(0);
    await page.evaluate(() => (window as any).ears.at(-1).hears("Good morning"));
    await expect(line(page).locator("q")).toHaveText("Good morning");
    await row(page, "Microphone").selectOption(TWO);
    await expect.poll(() => from(page), "and only one listens").toEqual([TWO]);

    await page.reload();
    await page.getByRole("tab", { name: "Chat" }).first().click();
    await page.getByTestId("talk-aloud").click();
    await expect.poll(() => from(page), "it is kept").toEqual([TWO]);
    await line(page).getByRole("button", { name: "Voice settings" }).click();
    await row(page, "Microphone").selectOption({ index: 0 });
    await expect.poll(() => from(page)).toEqual(["its own"]);
  });
}

test("a microphone that is not there any more gives way to the standard one", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("ws-microphone", JSON.stringify({ id: "gone", name: "Old headset" })));
  await talks(page);
  await expect.poll(() => from(page)).toEqual(["Fake Default Audio Input"]);
  await line(page).getByRole("button", { name: "Voice settings" }).click();
  await expect(row(page, "Microphone").locator("option").first()).toContainText("(Old headset is not there)");
});

test("the settings of a voice stand in one row each, and count at once", async ({ page }, info) => {
  const said: { text: string; voice?: string }[] = [];
  await page.addInitScript(() => {
    const w = window as any, set = (AudioContext.prototype as any).setSinkId, play = HTMLMediaElement.prototype.play;
    w.sinks = []; w.rates = [];
    (AudioContext.prototype as any).setSinkId = function (id: string) { w.sinks.push(id); return set.call(this, id); };
    HTMLMediaElement.prototype.play = function () { w.rates.push(this.playbackRate); return play.call(this); };
  });
  await page.route("**/api/v1/speech/say", (route) => { said.push(route.request().postDataJSON()); return route.fulfill({ contentType: "audio/wav", body: Buffer.from(wav(voice(0.3))) }); });
  const small = { voice: "small", place: "here", name: "Private voice", languages: ["en"], state: "ready" };
  api.voice.listen = small; api.voice.speak = { ...small, voices: ["anna", "ben"] };
  await withVoice(page);
  await page.goto(api.url + "/app/");
  await settings(page);
  await expect(rows(page).locator(".row > label > span, .row > .label > span:first-child")).toHaveText(["Microphone", "Speakers", "Spoken language", "Hold to record", "Style", "Speed"]);
  await row(page, "Microphone").selectOption(ONE);
  await expect.poll(() => bar(rows(page)), { timeout: 14000, intervals: ODD }).toBeGreaterThan(20);

  await row(page, "Speakers").selectOption(LOUDSPEAKER);
  const HELLO = "Hello. This is how I sound.";
  await expect.poll(() => said.map((s) => s.text).join(" "), "it shows how it sounds").toBe(HELLO);
  const id = await page.evaluate(async (name) => (await navigator.mediaDevices.enumerateDevices()).find((d) => d.kind === "audiooutput" && d.label === name)!.deviceId, LOUDSPEAKER);
  await expect.poll(() => page.evaluate(() => (window as any).sinks)).toEqual([id]);

  await row(page, "Style").selectOption("Ben");
  await expect.poll(() => said.at(-1)!.voice).toBe("ben");
  expect(await page.evaluate(() => (window as any).rates), "at its own speed").toEqual([]);
  await row(page, "Speed").selectOption("Fast");
  await expect.poll(() => page.evaluate(() => (window as any).rates[0])).toBe(1.25);
  await page.screenshot({ path: info.outputPath("devices.png") });
  expect(await paleTexts(page, '[data-testid="voice-rows"]')).toEqual([]);

  await page.reload();
  await settings(page);
  await expect(row(page, "Style"), "it is kept").toHaveValue("ben");
  await expect(row(page, "Speed")).toHaveValue("1.25");
});

test("a browser names its microphones only once it may use one: a click asks for that", async ({ page }) => {
  await page.addInitScript(() => {
    const m = navigator.mediaDevices, names = m.enumerateDevices.bind(m), open = m.getUserMedia.bind(m);
    let may = false;
    m.enumerateDevices = async () => (may ? names() : (await names()).map((d) => ({ kind: d.kind, deviceId: "", label: "" }) as any));
    m.getUserMedia = async (c) => { const s = await open(c); may = true; return s; };
  });
  await withVoice(page);
  await page.goto(api.url + "/app/");
  await settings(page);
  await expect(row(page, "Microphone")).toHaveCount(0);
  await rows(page).getByRole("button", { name: "Choose a microphone" }).click();
  await expect(row(page, "Microphone")).toBeFocused();
  await expect(rows(page).getByTestId("mic-level")).toBeVisible();
  await row(page, "Microphone").selectOption(TWO);
  await expect(row(page, "Microphone").locator("option:checked")).toHaveText(TWO);
});

test("the browser's own voice: another language, one of its voices, faster", async ({ page }) => {
  await withVoice(page);
  await page.addInitScript(() => { (window as any).voices = [["Daniel", "en-GB"], ["Tolga", "tr-TR"], ["Emel", "tr-TR"]].map(([name, lang]) => ({ name, lang })); });
  await page.goto(api.url + "/app/");
  await settings(page);
  await expect(row(page, "Style"), "one voice is no choice").toHaveCount(0);
  await expect(rows(page)).toContainText("Your browser's voice always uses the ones that are set in your computer.");
  await row(page, "Spoken language").selectOption("Turkish");
  const spoke = () => page.evaluate(() => (window as any).spoke.at(-1));
  await row(page, "Style").selectOption("Emel");
  await expect.poll(spoke).toEqual(["Emel", 1, "tr-TR"]);
  await row(page, "Speed").selectOption("Very fast");
  await expect.poll(spoke).toEqual(["Emel", 1.5, "tr-TR"]);
  await page.keyboard.press("Escape");
  await page.getByRole("tab", { name: "Chat" }).first().click();
  await page.getByTestId("talk-aloud").click();
  await expect.poll(() => page.evaluate(() => (window as any).ears.at(-1)?.lang)).toBe("tr-TR");
});

test("where the browser cannot take another microphone, it says so and offers none", async ({ browser }) => {
  const context = await browser.newContext({ userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15", locale: "en-GB", viewport: { width: 1280, height: 800 } });
  const page = await context.newPage();
  await talks(page);
  await begins(page).catch(() => {});
  await expect(line(page)).toContainText("Listening.");
  await expect(page.getByTestId("mic-level"), "it leaves the microphone to the browser").toHaveCount(0);
  await line(page).getByRole("button", { name: "Voice settings" }).click();
  await expect(rows(page)).toContainText("Your browser always uses the one that is set in your computer.");
  await expect(row(page, "Microphone")).toHaveCount(0);
  await context.close();
});

test("which browsers take another microphone", async ({ page }) => {
  const chrome = (v: string, more = "") => `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/${v} ${more}Safari/537.36`;
  for (const [agent, can] of [
    [chrome("135.0.0.0"), true], [chrome("134.0.0.0"), false], [chrome("148.0.0.0", "Edg/148 "), true],
    ["Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Mobile Safari/537.36", false],
    ["Mozilla/5.0 (X11; Linux x86_64; rv:160.0) Gecko/20100101 Firefox/160.0", true], ["Mozilla/5.0 (X11; Linux x86_64; rv:150.0) Gecko/20100101 Firefox/150.0", false],
    ["Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/148.0 Mobile/15E148 Safari/604.1", false],
  ] as const) expect(canHearChosen(agent), agent).toBe(can);
  // This real browser looks at what start() gets, so it takes a microphone there.
  await page.goto(api.url + "/app/");
  expect(await page.evaluate(() => { try { new (window as any).webkitSpeechRecognition().start({}); return "it did not look"; } catch (e) { return (e as Error).name; } })).toBe("TypeError");
});
