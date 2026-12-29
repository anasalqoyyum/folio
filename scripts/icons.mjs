import { readFile, writeFile } from "node:fs/promises";
import { chromium } from "playwright";

const svg = await readFile("public/favicon.svg", "base64");
const font = await readFile(
  "node_modules/@fontsource-variable/geist/files/geist-latin-wght-normal.woff2",
  "base64",
);
const browser = await chromium.launch({ executablePath: process.env.CHROME });
try {
  const page = await browser.newPage();
  const images = await page.evaluate(
    async ({ svg, font }) => {
      const face = new FontFace("Geist", "url(data:font/woff2;base64," + font + ")", {
        weight: "100 900",
      });
      document.fonts.add(await face.load());
      const icon = new Image();
      icon.src = "data:image/svg+xml;base64," + svg;
      await icon.decode();
      const canvas = document.createElement("canvas");
      const ctx = canvas.getContext("2d");
      const png = () => canvas.toDataURL().split(",")[1];
      const icons = [16, 32, 48, 180].map((size) => {
        canvas.width = canvas.height = size;
        if (size === 180) {
          ctx.fillStyle = "#0a0a0b";
          ctx.fillRect(0, 0, size, size);
        }
        ctx.drawImage(icon, 0, 0, size, size);
        return png();
      });
      canvas.width = 1200;
      canvas.height = 630;
      ctx.fillStyle = "#0a0a0b";
      ctx.fillRect(0, 0, 1200, 630);
      ctx.drawImage(icon, 343, 185, 172, 172);
      ctx.font = "600 144px Geist";
      ctx.letterSpacing = "-6px";
      ctx.fillStyle = "#fafafa";
      ctx.fillText("Folio", 552, 321);
      ctx.font = "400 38px Geist";
      ctx.textAlign = "center";
      ctx.letterSpacing = "-0.7px";
      ctx.fillStyle = "#b79aff";
      ctx.fillText("Private HTML and Markdown artifacts", 600, 433);
      return [...icons, png()];
    },
    { svg, font },
  );
  const [small, medium, large, touch, card] = images.map((data) => Buffer.from(data, "base64"));
  const sizes = [16, 32, 48];
  const header = Buffer.alloc(6 + 16 * sizes.length);
  header.writeUInt16LE(1, 2);
  header.writeUInt16LE(sizes.length, 4);
  let offset = header.length;
  const frames = [small, medium, large];
  frames.forEach((frame, i) => {
    const pos = 6 + 16 * i;
    header[pos] = header[pos + 1] = sizes[i];
    header.writeUInt16LE(1, pos + 4);
    header.writeUInt16LE(32, pos + 6);
    header.writeUInt32LE(frame.length, pos + 8);
    header.writeUInt32LE(offset, pos + 12);
    offset += frame.length;
  });
  await writeFile("public/favicon.ico", Buffer.concat([header, ...frames]));
  await writeFile("public/apple-touch-icon.png", touch);
  await writeFile("public/social.png", card);
} finally {
  await browser.close();
}
