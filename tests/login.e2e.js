// Doorloopt alles zoals een bezoeker: wachtwoord, passkey maken, Firefox zien,
// uitloggen, weer inloggen met de passkey en overal uitloggen.
//
// Gebruik: FIREFOX_PASSWORD=... node tests/login.e2e.js
"use strict";

const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");
const fs = require("node:fs");
const net = require("node:net");
const os = require("node:os");
const path = require("node:path");
const tls = require("node:tls");
const { chromium } = require("playwright");

const DOMAIN = "firefox.test";
const GATEWAY_PORT = 3340;
const TUNNEL_PORT = 3443;

function createCertificate() {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), "certificate-"));
  const [key, cert] = ["key.pem", "cert.pem"].map((name) => path.join(folder, name));
  execFileSync("openssl", [
    "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
    "-subj", `/CN=${DOMAIN}`, "-addext", `subjectAltName=DNS:${DOMAIN}`,
    "-keyout", key, "-out", cert,
  ], { stdio: "ignore" });
  return { key: fs.readFileSync(key), cert: fs.readFileSync(cert) };
}

// Speelt de rol van je tunnel: https aan de buitenkant, http naar het poortje.
function startTunnel() {
  const server = tls.createServer(createCertificate(), (outside) => {
    const inside = net.connect(GATEWAY_PORT, "127.0.0.1");
    outside.pipe(inside).pipe(outside);
    outside.on("error", () => inside.destroy());
    inside.on("error", () => outside.destroy());
  });
  return new Promise((resolve) => server.listen(TUNNEL_PORT, () => resolve(server)));
}

function openBrowser() {
  return chromium.launch({
    args: [
      `--host-resolver-rules=MAP ${DOMAIN}:443 127.0.0.1:${TUNNEL_PORT}`,
      "--ignore-certificate-errors",
    ],
  });
}

async function addVirtualPasskeyDevice(page) {
  const devtools = await page.context().newCDPSession(page);
  await devtools.send("WebAuthn.enable");
  await devtools.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });
}

async function createFirstPasskey(page) {
  await page.goto(`https://${DOMAIN}/`);
  await page.fill("#password", process.env.FIREFOX_PASSWORD);
  await page.click("text=Verder");
  await page.click("#register");
  await page.waitForURL(`https://${DOMAIN}/`);
}

// Een zwart scherm telt niet: er moeten echt lichte beeldpunten te zien zijn.
async function expectFirefoxPicture(page) {
  await page.waitForFunction(() => {
    const picture = [...document.querySelectorAll("video, canvas")]
      .find((element) => element.getBoundingClientRect().width > 600);
    if (!picture) return false;
    const sample = document.createElement("canvas").getContext("2d");
    sample.drawImage(picture, 0, 0, 20, 20);
    const pixels = sample.getImageData(0, 0, 20, 20).data;
    return pixels.some((value, index) => index % 4 !== 3 && value > 60);
  }, null, { timeout: 30_000, polling: 250 });
}

async function logoutAndLoginAgain(page) {
  await page.goto(`https://${DOMAIN}/gateway/passkeys`);
  await page.click("text=Uitloggen");
  assert.equal(await page.locator("#password").count(), 0, "wachtwoord moet uit staan");
  await page.click("#login");
  await page.waitForURL(`https://${DOMAIN}/`);
}

// Ook een tabblad dat nog open staat, moet dan terug naar de inlogpagina.
async function logoutEverywhere(page) {
  const otherTab = await page.context().newPage();
  await otherTab.goto(`https://${DOMAIN}/gateway/passkeys`);
  await otherTab.click("text=Overal uitloggen");
  await page.waitForURL(`https://${DOMAIN}/gateway/login`, { timeout: 20_000 });
}

async function openPage(browser) {
  const screen = { viewport: { width: 1792, height: 921 }, deviceScaleFactor: 2 };
  const context = await browser.newContext(screen);
  return context.newPage();
}

async function main() {
  const tunnel = await startTunnel();
  const browser = await openBrowser();
  try {
    const page = await openPage(browser);
    await addVirtualPasskeyDevice(page);
    await createFirstPasskey(page);
    await expectFirefoxPicture(page);
    await logoutAndLoginAgain(page);
    await expectFirefoxPicture(page);
    await page.screenshot({ path: process.env.SCREENSHOT ?? "/dev/null", type: "png", scale: "css" });
    await logoutEverywhere(page);
    console.log("GOED: passkey maken, opnieuw inloggen en overal uitloggen werkt.");
  } finally {
    await browser.close();
    tunnel.close();
  }
}

main().then(() => process.exit(0), (error) => {
  console.error("FOUT:", error.message);
  process.exit(1);
});
