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
const microphone = (where: ReturnType<typeof line>) => where.getByLabel("Microphone");
const bar = (page: Page) => page.getByTestId("mic-level").locator("i").evaluate((e) => parseFloat((e as HTMLElement).style.width));
/** From which microphone the one that listens now gets its sound: undefined is the browser's own choice. */
const from = (page: Page) => page.evaluate(() => (window as any).ears.filter((e: any) => e.on).map((e: any) => e.from ?? "its own"));
/** The browser has opened its microphone for the one that listens. */
const begins = (page: Page) => page.evaluate(() => (window as any).ears.at(-1).onaudiostart());
async function talks(page: Page, can = {}) {
  await withVoice(page, can);
  await page.goto(api.url + "/app/");
  await page.getByRole("tab", { name: "Talk" }).first().click();
  await page.getByTestId("talk-aloud").click();
}
async function settings(page: Page) {
  await page.getByLabel(/^(Account menu|More controls)$/).click();
  await page.getByRole("menuitem", { name: "Settings" }).click();
  await page.getByRole("button", { name: "Voice" }).click();
}

for (const width of [1280, 390]) {
  test(`who is not heard is told so, and takes another microphone (${width} wide)`, async ({ page }, info) => {
    await page.setViewportSize({ width, height: 800 });
    await talks(page);
    expect(await from(page), "it listens in the click already").toEqual(["its own"]);
    await begins(page);
    const silent = page.getByTestId("mic-silent");
    await expect(microphone(line(page))).toHaveValue("");
    await expect(silent).toContainText("so far. If you are speaking, choose another microphone, or look whether it is muted.", { timeout: 7000 });
    await page.screenshot({ path: info.outputPath("silent.png") });
    expect(await paleTexts(page, '[data-testid="talk-aloud-state"]')).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), "nothing sticks out").toBeLessThanOrEqual(0);

    await expect.poll(() => bar(page), { message: "the bar moves with the voice", timeout: 9000, intervals: ODD }).toBeGreaterThan(20);
    await expect(silent).toBeEmpty();

    await microphone(line(page)).selectOption(ONE);
    await expect.poll(() => from(page)).toEqual([ONE]);
    await page.evaluate(() => (window as any).ears.at(-1).hears("Good morning"));
    await expect(line(page).locator("q")).toHaveText("Good morning");
    await microphone(line(page)).selectOption(TWO);
    await expect.poll(() => from(page), "and only one listens").toEqual([TWO]);

    await page.reload();
    await page.getByRole("tab", { name: "Talk" }).first().click();
    await page.getByTestId("talk-aloud").click();
    await expect.poll(() => from(page), "it is kept").toEqual([TWO]);
    await microphone(line(page)).selectOption({ index: 0 });
    await expect.poll(() => from(page)).toEqual(["its own"]);
  });
}

test("a microphone that is not there any more gives way to the standard one", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("ws-microphone", JSON.stringify({ id: "gone", name: "Old headset" })));
  await talks(page);
  await expect.poll(() => from(page)).toEqual(["Fake Default Audio Input"]);
  await expect(microphone(line(page)).locator("option").first()).toContainText("(Old headset is not there)");
});

test("in Settings a person tries the microphone and chooses the speaker of a voice", async ({ page }, info) => {
  const said: string[] = [];
  await page.addInitScript(() => {
    const set = (AudioContext.prototype as any).setSinkId;
    (window as any).sinks = [];
    (AudioContext.prototype as any).setSinkId = function (id: string) { (window as any).sinks.push(id); return set.call(this, id); };
  });
  await page.route("**/api/v1/speech/listen*", (route) => route.fulfill({ json: { text: "Hello." } }));
  await page.route("**/api/v1/speech/say", (route) => { said.push(route.request().postDataJSON().text); return route.fulfill({ contentType: "audio/wav", body: Buffer.from(wav(voice(0.3))) }); });
  await withVoice(page);
  await page.goto(api.url + "/app/");
  await settings(page);
  const part = page.getByTestId("voice-devices");
  await part.getByRole("button", { name: "Microphone and speaker" }).click();
  await expect(microphone(part)).toHaveValue("");
  await expect(part.getByLabel("Speaker"), "the browser's own voice takes no other one").toHaveCount(0);
  await expect(part).toContainText("Your browser always speaks through the standard speaker.");
  await expect.poll(() => bar(page), { timeout: 12000, intervals: ODD }).toBeGreaterThan(20);
  await part.getByRole("button", { name: "Done" }).click();
  await expect(page.getByTestId("mic-level")).toHaveCount(0);

  const small = { voice: "small", place: "here", name: "Private voice", languages: ["en"], state: "ready" };
  api.voice.listen = small; api.voice.speak = small;
  await page.reload();
  await settings(page);
  await part.getByRole("button", { name: "Microphone and speaker" }).click();
  await part.getByLabel("Speaker").selectOption(LOUDSPEAKER);
  await microphone(part).selectOption(ONE);
  await expect(part).toContainText(`Say something: the bar moves when ${ONE} hears you.`);
  await page.screenshot({ path: info.outputPath("devices.png") });
  expect(await paleTexts(page, '[data-testid="voice-devices"]')).toEqual([]);
  await page.getByRole("button", { name: "Try it" }).click();
  await expect.poll(() => said.length).toBeGreaterThan(0);
  const id = await page.evaluate(async (name) => (await navigator.mediaDevices.enumerateDevices()).find((d) => d.kind === "audiooutput" && d.label === name)!.deviceId, LOUDSPEAKER);
  await expect.poll(() => page.evaluate(() => (window as any).sinks)).toEqual([id]);
});

test("where the browser cannot take another microphone, it says so and offers none", async ({ browser }) => {
  const context = await browser.newContext({ userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15", locale: "en-GB", viewport: { width: 1280, height: 800 } });
  const page = await context.newPage();
  await talks(page);
  await begins(page).catch(() => {});
  await expect(line(page)).toContainText("Listening.");
  await expect(microphone(line(page))).toHaveCount(0);
  await expect(page.getByTestId("mic-level"), "it leaves the microphone to the browser").toHaveCount(0);
  await settings(page);
  await page.getByRole("button", { name: "Microphone and speaker" }).click();
  await expect(page.getByTestId("voice-devices")).toContainText("Your browser always listens with the standard microphone.");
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
