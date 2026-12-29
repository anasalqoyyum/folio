import { chromium } from "playwright";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import assert from "node:assert/strict";
const env = Object.fromEntries(
  readFileSync(process.env.HOME + "/.config/folio/service.env", "utf8")
    .trim()
    .split("\n")
    .map((l) => l.split("=")),
);
const base = process.argv[2] || env.OWNER_URL;
assert(
  base === env.OWNER_URL || base === env.PUBLIC_URL,
  "Use a configured Folio origin",
);
function tool(name, args = {}) {
  const input =
    JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: { name, arguments: args },
    }) + "\n";
  const out = JSON.parse(execFileSync("./folio", ["stdio"], { input })).result;
  assert(!out.isError, out.content[0].text);
  return out.content[0].text;
}
assert.match(tool("get_theme"), /--accent/);
const browser = await chromium.launch({
  executablePath: process.env.CHROME,
  args: process.env.EDGE_IP
    ? [
        "--host-resolver-rules=MAP " +
          new URL(env.PUBLIC_URL || base).hostname +
          " " +
          process.env.EDGE_IP,
      ]
    : [],
});
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.setDefaultTimeout(5000);
page.on("pageerror", (e) => console.error(e.message));
page.on("console", (m) => {
  if (m.type() === "error") console.log(m.text().slice(0, 120));
});
const doc = {
  title: "Temporary check " + Date.now(),
  format: "markdown",
  content: "# Test heading\n\nHello.",
};
const { id } = JSON.parse(tool("create_artifact", doc));
try {
  await page.goto(base);
  await page.fill("#login input", env.MASTER_PASSWORD);
  await page.click("#login button");
  await page.locator("#search").fill(doc.title);
  await page.click('[data-filter="html"]');
  await page.getByText("No artifacts match these filters.").waitFor();
  await page.click('[data-filter="markdown"]');
  await page.frameLocator(".card iframe").getByText("Test heading").waitFor();
  await page.setViewportSize({ width: 375, height: 700 });
  assert(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByText(doc.title).click();
  await page.frameLocator("#reader iframe").getByText("Test heading").waitFor();
  await page.click("#share");
  await page.fill("[name=cap]", "1");
  await page.fill("#create [name=password]", "guest");
  await page.click("#create button");
  const url = await page.locator("#links input").first().inputValue();
  assert(url.startsWith((env.PUBLIC_URL || env.OWNER_URL) + "/s#"));
  const guest = await browser.newPage({
    viewport: { width: 375, height: 700 },
  });
  guest.setDefaultTimeout(5000);
  await guest.goto(url);
  await guest.click("#login button");
  await guest.getByText("Incorrect password.").waitFor();
  tool("update_artifact", {
    ...doc,
    id,
    format: "html",
    content:
      '<h2>Updated</h2><script>document.querySelector("h2").textContent="Script works"</script>',
  });
  await guest.fill("#login input", "guest");
  await guest.click("#login button");
  await guest
    .frameLocator("#reader iframe")
    .getByText("Test heading")
    .waitFor();
  await guest.reload();
  await guest.fill("#login input", "guest");
  await guest.click("#login button");
  await guest.getByText(/expired/).waitFor();
  await page.setViewportSize({ width: 375, height: 700 });
  await page.selectOption("#create select", "live");
  await page.click("#create button");
  await page.getByText(/Live ·/).waitFor();
  const live = await page.locator("#links input").first().inputValue();
  await guest.goto(live);
  await guest.click("#login button");
  await guest
    .frameLocator("#reader iframe")
    .getByText("Script works")
    .waitFor();
  for (const p of [guest, page])
    assert(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
  await page.locator("#links button").getByText("Revoke").first().click();
  await page.getByText(/Live ·/).waitFor({ state: "detached" });
  console.log(
    "Passed owner login, MCP CRUD, Markdown, frozen, password, expiry, live HTML, mobile width and revoke at",
    base,
  );
} finally {
  tool("delete_artifact", { id });
  await browser.close();
}
