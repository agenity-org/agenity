// Who listens and who speaks: the choice in Settings (SetupVoice, which the setup shows too), and
// the browser that steps in when the chosen voice is not there.
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { paleTexts } from "./contrast";
import { agenity, dashboard, endAll, listening, notBuilt, soon } from "./program";
import { MICROPHONE, voice, withVoice } from "./browser-voice";
import { wav } from "../src/lib/speech.js";

let api: StandIn;
let pageErrors: string[];
const HERE = "On the machine where Agenity runs";
const IOGRID = { place: "iogrid", voice: "better" }, SMALL = { voice: "small", place: "here" }, BROWSER = { voice: "browser", place: "browser" }, NOBODY = { voice: "", place: "" };

test.use(MICROPHONE);
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  pageErrors = [];
  page.on("pageerror", (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  await endAll();
  expect(pageErrors, "errors on the page").toEqual([]);
});

const box = (page: Page) => page.getByTestId("setup-voice");
const card = (page: Page, name: string) => box(page).locator("label.card").filter({ has: page.locator("b", { hasText: new RegExp(`^${name}$`) }) });
const use = (page: Page) => box(page).locator("button[type=submit]");
const state = (page: Page) => page.getByTestId("voice-state");
const at = (voice: string, place: string) => api.voice.voices.find((v: any) => v.id === voice).at.find((p: any) => p.place === place);

/** Opens Settings, Voice. */
async function choice(page: Page) {
  await page.getByLabel(/^(Account menu|More controls)$/).click();
  await page.getByRole("menuitem", { name: "Settings" }).click();
  await page.getByRole("button", { name: "Voice" }).click();
  await expect(use(page)).toBeVisible();
}
async function opens(page: Page, can = {}) {
  await withVoice(page, can);
  await page.goto(api.url + "/app/");
}
/** What the chosen voice does with a sound and with a sentence. */
async function chosenOne(page: Page, words: string) {
  const said: string[] = [];
  await page.route("**/api/v1/speech/listen*", (route) => route.fulfill({ json: { text: words } }));
  await page.route("**/api/v1/speech/say", (route) => { said.push(route.request().postDataJSON().text); return route.fulfill({ contentType: "audio/wav", body: Buffer.from(wav(voice(0.5))) }); });
  return said;
}

test("a rented graphics card: what it costs, the key, and what it waits for", async ({ page }) => {
  await opens(page);
  await choice(page);
  const rented = card(page, "The voice on a rented graphics card");
  await rented.click();
  await expect(rented).toContainText("for every minute that it is switched on, also when nobody talks");
  await expect(box(page)).toContainText("It belongs to somebody else.");
  await expect(use(page)).toBeDisabled();
  await box(page).getByLabel("Your key for ioGrid").fill("good");
  api.voiceWaits = "It waits for a computer with a graphics card at ioGrid. No computer is free now.";
  await use(page).click();
  await expect(state(page)).toContainText("It waits for a computer with a graphics card at ioGrid.");
  expect(await paleTexts(page, '[data-testid="setup-voice"]')).toEqual([]);
});

test("it can be left out, and switched on later", async ({ page }) => {
  await opens(page);
  await choice(page);
  await expect(card(page, "Your browser").getByRole("radio"), "until somebody chooses, the browser does it").toBeChecked();
  await card(page, "Skip for now").click();
  await expect(card(page, "Skip for now")).toContainText("You can switch it on later, under Settings, Voice.");
  await use(page).click();
  await expect(state(page)).toHaveText("Off.");
  expect(api.voices).toEqual([{ listen: NOBODY, speak: NOBODY }]);
  await expect(box(page).getByRole("button", { name: "Try it" }), "there is nothing to try").toHaveCount(0);
  await page.keyboard.press("Escape");
  await page.getByRole("tab", { name: "Talk" }).click();
  await expect(page.getByTestId("transcript-compose")).toBeVisible();
  await expect(page.getByTestId("talk-aloud")).toHaveCount(0);

  await page.reload();
  await choice(page);
  await expect(card(page, "Nobody").getByRole("radio")).toBeChecked();
  await card(page, "Your browser").click();
  await use(page).click();
  await expect(state(page)).toHaveText("Your browser does it.");
  await page.keyboard.press("Escape");
  await page.getByRole("tab", { name: "Talk" }).click();
  await expect(page.getByTestId("talk-aloud")).toHaveText("Talk aloud");
});

for (const size of [{ width: 1280, height: 900 }, { width: 390, height: 800 }]) {
  test(`first how good, then where, then a person tries it, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    const said = await chosenOne(page, "The coffee is hot.");
    await opens(page, { hears: false, speaks: false });
    await choice(page);
    await expect(box(page).getByText("Where should it run?")).toHaveCount(0);
    await card(page, "The small voice").click();
    await expect(box(page).getByText("Where should it run?")).toBeVisible();
    await expect(card(page, "The small voice"), "what it needs, before the choice").toContainText("Up to 2 GB of memory");
    await expect(card(page, HERE).getByRole("radio")).toBeChecked();
    await expect(card(page, HERE)).toContainText("What you say stays on the machine");
    expect(api.voices, "nothing starts before the person says so").toEqual([]);
    await page.screenshot({ path: info.outputPath("choice.png") });
    expect(await paleTexts(page, "[data-testid=\"setup-voice\"]")).toEqual([]);
    const wide = await box(page).evaluate((e) => [e.scrollWidth, e.clientWidth]);
    expect(wide[1], "there is room to read, on a phone too").toBeGreaterThan(300);
    expect(wide[0], "nothing sticks out").toBeLessThanOrEqual(wide[1]);

    await use(page).click();
    await expect(state(page)).toHaveText("The small voice is starting. It fetches its models, only this once: 12 of 708 MB are here. Your browser does it meanwhile.");
    expect(api.voices).toEqual([{ listen: SMALL, speak: SMALL }]);
    for (const half of ["listen", "speak"]) api.voice[half] = { ...api.voice[half], state: "ready", reason: undefined };
    await expect(state(page), "it looks again by itself").toHaveText("The small voice is ready.");

    await box(page).getByRole("button", { name: "Try it" }).click();
    const tries = page.getByTestId("voice-try");
    await expect(tries).toContainText("You hear: “Hello. This is how I sound.”");
    await expect(tries).toContainText("Now say a sentence. The small voice turns your speech into text.");
    await expect(tries).toHaveText("You said: “The coffee is hot.”");
    expect(said.join(" ")).toBe("Hello. This is how I sound.");
    await page.screenshot({ path: info.outputPath("tried.png") });
    expect(await paleTexts(page, "[data-testid=\"setup-voice\"]")).toEqual([]);
  });
}

test("what does not fit cannot be chosen, and says why", async ({ page }) => {
  at("small", "here").missing = "This machine has 1.0 GB of memory. It needs 2.0 GB.";
  Object.assign(at("better", "iogrid"), { missing: "ioGrid does not answer.", needs_key: undefined });
  await opens(page);
  await choice(page);
  for (const [name, why] of [["The small voice", "This machine has 1.0 GB of memory. It needs 2.0 GB."], ["The better voice", "ioGrid does not answer."]]) {
    await expect(card(page, name).getByRole("radio")).toBeDisabled();
    await expect(card(page, name)).toContainText("Not possible here yet: " + why);
  }
  expect(await paleTexts(page, "[data-testid=\"setup-voice\"]")).toEqual([]);
});

test("one that needs a key asks for it, and the key goes only where keys are kept", async ({ page }) => {
  await opens(page);
  await choice(page);
  await card(page, "The better voice").click();
  await expect(card(page, "The better voice")).toContainText("Costs: ioGrid takes it from your credit there");
  await expect(use(page)).toBeDisabled();
  await box(page).getByLabel("Your key for ioGrid").fill("bad");
  await use(page).click();
  await expect(box(page).getByRole("alert")).toHaveText("the key was refused");
  expect(api.voices).toEqual([]);
  await box(page).getByLabel("Your key for ioGrid").fill("good");
  await use(page).click();
  await expect(state(page)).toHaveText("The better voice is ready.");
  expect(api.voices).toEqual([{ listen: IOGRID, speak: IOGRID }]);
  expect(api.vault.map((v) => v.provider)).toEqual(["iogrid-api"]);
});

test("a service of one's own", async ({ page }) => {
  await opens(page);
  await choice(page);
  await card(page, "Your own service").click();
  await expect(use(page)).toBeDisabled();
  for (const [label, text] of [["Address", "https://voice.example.com/v1"], ["Key, if it needs one", "my-key"], ["Model that listens", "ear"], ["Model that speaks", "mouth"]]) await box(page).getByLabel(label, { exact: true }).fill(text);
  await expect(use(page), "the voice is missing").toBeDisabled();
  await box(page).getByLabel("Voice", { exact: true }).fill("anna");
  await use(page).click();
  await expect(state(page)).toHaveText("Your own service is ready.");
  const own = { voice: "own", place: "service" };
  expect(api.voices).toEqual([{ listen: own, speak: own, own: { address: "https://voice.example.com/v1", listen: "ear", speak: "mouth", voice: "anna", key: "my-key" } }]);
  await expect(box(page).getByLabel("Key, if it needs one")).toHaveValue("");

  await page.reload();
  await choice(page);
  await expect(box(page).getByLabel("Address", { exact: true })).toHaveValue("https://voice.example.com/v1");
  await expect(box(page).getByLabel("Key, if it needs one")).toHaveAttribute("placeholder", "It is stored");
  await box(page).getByLabel("Address", { exact: true }).fill("https://other.example.com/v1");
  await expect(box(page).getByLabel("Key, if it needs one"), "the key belongs to its address").toHaveAttribute("placeholder", "");
});

test("one listens and another speaks", async ({ page }) => {
  await opens(page);
  await choice(page);
  await box(page).getByLabel("Choose who listens and who speaks apart from each other").check();
  const [listens, speaks] = [box(page).getByRole("group", { name: "Who writes down what you say?" }), box(page).getByRole("group", { name: "Who reads the answers to you?" })];
  await listens.getByRole("radio", { name: /^The small voice/ }).check();
  await speaks.getByRole("radio", { name: /^Nobody/ }).check();
  await use(page).click();
  await expect(state(page)).toContainText("Listening: The small voice is starting.");
  await expect(state(page)).toContainText("Reading: Off.");
  expect(api.voices).toEqual([{ listen: SMALL, speak: NOBODY }]);
  await page.reload();
  await choice(page);
  await expect(box(page).getByLabel("Choose who listens and who speaks apart from each other"), "it is shown as it was chosen").toBeChecked();
  await box(page).getByLabel("Choose who listens and who speaks apart from each other").uncheck();
  await use(page).click();
  await expect.poll(() => api.voices.at(-1)).toEqual({ listen: SMALL, speak: SMALL });
});

test("one that does not come up says why, and can be started again", async ({ page }) => {
  const failed = { ...SMALL, name: "The small voice", languages: ["en"], state: "failed", reason: "It ran out of memory. It gets 2.0 GB." };
  api.voice = { ...api.voice, chosen: true, listen: failed, speak: failed };
  await opens(page);
  await choice(page);
  await expect(state(page)).toHaveText("The small voice does not work. It ran out of memory. It gets 2.0 GB. Your browser does it meanwhile.");
  await box(page).getByRole("button", { name: "Try to start it again" }).click();
  await expect(state(page)).toContainText("The small voice is starting.");
  expect(api.voices).toEqual([{ listen: SMALL, speak: SMALL }]);
});

test("when the daemon refuses a choice, or does not answer, the page says it", async ({ page }) => {
  await opens(page);
  let down = true;
  await page.route("**/api/v1/voice", (route) => (route.request().method() === "PUT" ? route.fulfill({ status: 400, json: { error: "The small voice cannot be used yet: podman does not answer." } }) : down ? route.abort() : route.fallback()));
  await page.getByLabel("Account menu").click();
  await page.getByRole("menuitem", { name: "Settings" }).click();
  await page.getByRole("button", { name: "Voice" }).click();
  await expect(box(page).getByRole("alert")).toContainText("Agenity does not answer. Try again in a moment.");
  down = false;
  await box(page).getByRole("button", { name: "Try again" }).click();
  await card(page, "The small voice").click();
  await use(page).click();
  await expect(box(page).getByRole("alert")).toHaveText("The small voice cannot be used yet: podman does not answer.");
  await expect(state(page), "all stays as it was").toHaveText("Your browser does it.");
});

test("what the daemon said before a choice does not come back after it", async ({ page }) => {
  await opens(page);
  await choice(page);
  await card(page, "The small voice").click();
  await use(page).click();
  await expect(state(page)).toContainText("The small voice is starting.");
  let release = () => {}, asked = 0;
  const held = new Promise<void>((done) => { release = done; }), old = structuredClone(api.voice);
  await page.route("**/api/v1/voice", async (route) => {
    if (route.request().method() !== "GET") return route.fallback();
    asked++; await held; return route.fulfill({ json: old });
  });
  await expect.poll(() => asked, "it looks how far the voice is").toBe(1);
  await card(page, "Nobody").click();
  await use(page).click();
  await expect(state(page)).toHaveText("Off.");
  const answered = page.waitForResponse("**/api/v1/voice");
  release();
  await (await answered).finished();
  await page.waitForTimeout(200);
  await expect(state(page)).toHaveText("Off.");
});

test("while the chosen voice starts the browser does it, and the page says so once", async ({ page }) => {
  const starting = { ...SMALL, name: "The small voice", languages: ["en"], state: "starting", reason: "Its program is starting." };
  api.voice = { ...api.voice, chosen: true, listen: starting, speak: starting };
  const said = await chosenOne(page, "The coffee is hot.");
  const comes = (body: string) => { api.messages.push({ id: "t" + body, author: "lead", body, created_at: new Date().toISOString() }); api.news(); };
  const line = page.getByTestId("talk-aloud-state").getByRole("status"), LISTENS = "Listening. A short pause sends what you said.";
  const read = () => page.evaluate(() => (window as any).read), ends = () => page.evaluate(() => (window as any).speechSynthesis.ends());
  await opens(page);
  await page.getByRole("tab", { name: "Talk" }).click();
  await page.getByTestId("talk-aloud").click();
  await expect(line).toHaveText("The small voice is still starting, so your browser listens meanwhile. " + LISTENS);
  await page.evaluate(() => (window as any).ears.at(-1).hears("Good morning"));
  await expect(line).toHaveText(LISTENS);
  comes("Good morning to you.");
  await expect.poll(read).toEqual(["Good morning to you."]);
  await ends();
  await expect(line, "it was said already").toHaveText(LISTENS);

  api.voice.listen = api.voice.speak = { ...starting, state: "ready", reason: undefined };
  await page.getByRole("button", { name: "Stop talking aloud" }).click();
  await page.getByTestId("talk-aloud").click();
  await expect(page.getByTestId("talk-aloud-state")).toContainText("The small voice turns your speech into text.");
  comes("Now I sound better.");
  await expect.poll(() => said).toEqual(["Now I sound better."]);
  expect(await read()).toEqual(["Good morning to you."]);
});

test("it listens in the click already, and does not wait for the daemon", async ({ page }) => {
  await opens(page);
  await page.getByRole("tab", { name: "Talk" }).click();
  await expect(page.getByTestId("talk-aloud")).toBeVisible();
  await page.route("**/api/v1/speech", () => {}); // it never answers
  const began = await page.getByTestId("talk-aloud").evaluate((b: HTMLElement) => { b.click(); return (window as any).ears.filter((e: any) => e.on).length; });
  expect(began).toBe(1);
});

test("who switches it off in the middle of a conversation is not listened to any more", async ({ page }) => {
  await opens(page);
  await page.getByRole("tab", { name: "Talk" }).click();
  await page.getByTestId("talk-aloud").click();
  const ears = () => page.evaluate(() => (window as any).ears.filter((e: any) => e.on).length);
  await expect.poll(ears).toBe(1);
  await choice(page);
  await card(page, "Skip for now").click();
  await use(page).click();
  await expect(state(page)).toHaveText("Off.");
  await expect(page.getByTestId("talk-aloud-state")).toHaveCount(0);
  expect(await ears()).toBe(0);
});

test("the real program: a service of one's own, chosen in Settings, tried, and its key stays in the daemon", async ({ page }) => {
  test.skip(notBuilt, "the program is not built");
  const KEY = "the-key-of-my-voice", asked: { path: string; key?: string; body: string }[] = [];
  const port = await listening(createServer(async (req, res) => {
    const parts: Buffer[] = [];
    for await (const part of req) parts.push(part as Buffer);
    asked.push({ path: req.url!, key: req.headers.authorization, body: Buffer.concat(parts).toString("latin1") });
    if (req.url!.endsWith("/transcriptions")) return res.writeHead(200, { "content-type": "application/json" }).end(JSON.stringify({ text: "The coffee is hot." }));
    res.writeHead(200, { "content-type": "audio/mpeg" }).end(Buffer.from(wav(voice(0.7))));
  }));
  const register = mkdtempSync(join(tmpdir(), "agenity-register-"));
  try {
    writeFileSync(join(register, "better.yaml"), `version: agenity.org/v1
kind: voice
id: better
name: The better voice
about: It is not there in this test.
listens: {model: ear}
at: [{place: iogrid, address: "http://127.0.0.1:1", account: iogrid-api}]
`);
    const a = await agenity("local", { AGENITY_REGISTER_DIR: register }), seen: string[] = [];
    page.on("response", async (r) => { if (/json|script|html/.test(r.headers()["content-type"] || "")) seen.push(await r.text().catch(() => "")); });
    await dashboard(page, a, `http://127.0.0.1:${a.port}`);
    await choice(page);
    await expect(card(page, "The better voice")).toContainText("Not possible here yet: ioGrid does not answer.");
    await expect(card(page, "The small voice"), "agents run without containers here").toContainText("Not possible here yet: ");
    await card(page, "Your own service").click();
    for (const [label, text] of [["Address", `http://127.0.0.1:${port}/v1`], ["Key, if it needs one", KEY], ["Model that listens", "ear"], ["Model that speaks", "mouth"]]) await box(page).getByLabel(label, { exact: true }).fill(text);
    await box(page).getByLabel("Voice", { exact: true }).fill("anna");
    await use(page).click();
    await expect(state(page)).toHaveText("Your own service is ready.", soon);
    await box(page).getByRole("button", { name: "Try it" }).click();
    await expect(page.getByTestId("voice-try")).toHaveText("You said: “The coffee is hot.”", soon);
    const spoken = asked.filter((x) => x.path === "/v1/audio/speech" && x.body !== "{}").map((x) => JSON.parse(x.body));
    expect(spoken.map((x) => [x.model, x.voice, x.input])).toEqual([["mouth", "anna", "Hello."], ["mouth", "anna", "This is how I sound."]]);
    expect(new Set(asked.map((x) => x.key))).toEqual(new Set(["Bearer " + KEY]));
    await page.reload();
    await choice(page);
    await expect(state(page), "it is kept").toHaveText("Your own service is ready.", soon);
    expect(seen.join("\n"), "the key stays in the daemon").not.toContain(KEY);
    expect(seen.length).toBeGreaterThan(5);
  } finally { rmSync(register, { recursive: true, force: true }); }
});
