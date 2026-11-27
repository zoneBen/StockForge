/**
 * Generates the placeholder StockForge desktop icon set without external
 * image tooling. Replace these assets with the final brand package before
 * signing a production release.
 *
 *   pnpm icons
 */
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { deflateSync } from 'node:zlib';

const here = dirname(fileURLToPath(import.meta.url));
const outputDir = join(here, '..', 'src-tauri', 'icons');
const sizes = [16, 32, 48, 64, 128, 256, 512, 1024];
const cache = new Map();

mkdirSync(outputDir, { recursive: true });

for (const size of sizes) {
  const png = createIconPng(size);
  cache.set(size, png);
  if ([16, 32, 64, 128, 256, 512, 1024].includes(size)) {
    writeFileSync(join(outputDir, `${size}x${size}.png`), png);
  }
}

writeFileSync(join(outputDir, '32x32.png'), cache.get(32));
writeFileSync(join(outputDir, '128x128.png'), cache.get(128));
writeFileSync(join(outputDir, '128x128@2x.png'), cache.get(256));
writeFileSync(join(outputDir, 'icon.png'), cache.get(512));
writeFileSync(join(outputDir, 'icon.ico'), createIco([16, 32, 48, 256], cache));
writeFileSync(
  join(outputDir, 'icon.icns'),
  createIcns(
    [
      ['icp4', 16],
      ['icp5', 32],
      ['icp6', 64],
      ['ic07', 128],
      ['ic08', 256],
      ['ic09', 512],
      ['ic10', 1024],
    ],
    cache,
  ),
);

process.stdout.write(`Generated ${sizes.length} PNG sizes + ICO + ICNS in ${outputDir}\n`);

function createIconPng(size) {
  const pixels = Buffer.alloc(size * size * 4);
  const samples = 4;

  for (let y = 0; y < size; y += 1) {
    for (let x = 0; x < size; x += 1) {
      let r = 0;
      let g = 0;
      let b = 0;
      let a = 0;

      for (let sy = 0; sy < samples; sy += 1) {
        for (let sx = 0; sx < samples; sx += 1) {
          const px = (x + (sx + 0.5) / samples) / size;
          const py = (y + (sy + 0.5) / samples) / size;
          const sample = sampleIcon(px, py);
          r += sample[0];
          g += sample[1];
          b += sample[2];
          a += sample[3];
        }
      }

      const count = samples * samples;
      const offset = (y * size + x) * 4;
      pixels[offset] = Math.round(r / count);
      pixels[offset + 1] = Math.round(g / count);
      pixels[offset + 2] = Math.round(b / count);
      pixels[offset + 3] = Math.round(a / count);
    }
  }

  return encodePng(size, size, pixels);
}

function sampleIcon(x, y) {
  if (!insideRoundedRect(x, y, 0.025, 0.025, 0.975, 0.975, 0.21)) {
    return [0, 0, 0, 0];
  }

  // Forge Orange gradient.
  const t = Math.min(1, Math.max(0, (x + y) / 2));
  let color = mix([242, 100, 56], [190, 53, 20], t);

  // Steel anvil base.
  if (
    (x >= 0.27 && x <= 0.73 && y >= 0.78 && y <= 0.865) ||
    (x >= 0.35 && x <= 0.65 && y >= 0.72 && y < 0.78)
  ) {
    color = [47, 58, 69];
  }

  // Paper "F" monogram.
  if (
    (x >= 0.3 && x <= 0.42 && y >= 0.23 && y <= 0.73) ||
    (x >= 0.3 && x <= 0.7 && y >= 0.23 && y <= 0.35) ||
    (x >= 0.3 && x <= 0.6 && y >= 0.45 && y <= 0.56)
  ) {
    color = [247, 243, 234];
  }

  // Flow Blue spark.
  if (x >= 0.755 && x <= 0.85 && y >= 0.64 && y <= 0.735) {
    color = [26, 95, 180];
  }

  return [color[0], color[1], color[2], 255];
}

function insideRoundedRect(x, y, left, top, right, bottom, radius) {
  if (x < left || x > right || y < top || y > bottom) {
    return false;
  }
  const r = Math.min((right - left) * radius, (bottom - top) * radius);
  const cx = Math.min(Math.max(x, left + r), right - r);
  const cy = Math.min(Math.max(y, top + r), bottom - r);
  const dx = x - cx;
  const dy = y - cy;
  return dx * dx + dy * dy <= r * r;
}

function mix(from, to, t) {
  return from.map((value, index) => value + (to[index] - value) * t);
}

function encodePng(width, height, rgba) {
  const signature = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]);
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8;
  ihdr[9] = 6;
  ihdr[10] = 0;
  ihdr[11] = 0;
  ihdr[12] = 0;

  const stride = width * 4;
  const raw = Buffer.alloc((stride + 1) * height);
  for (let row = 0; row < height; row += 1) {
    raw[row * (stride + 1)] = 0;
    rgba.copy(raw, row * (stride + 1) + 1, row * stride, (row + 1) * stride);
  }

  return Buffer.concat([
    signature,
    pngChunk('IHDR', ihdr),
    pngChunk('IDAT', deflateSync(raw, { level: 9 })),
    pngChunk('IEND', Buffer.alloc(0)),
  ]);
}

function pngChunk(type, data) {
  const typeBuffer = Buffer.from(type, 'ascii');
  const length = Buffer.alloc(4);
  length.writeUInt32BE(data.length, 0);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([typeBuffer, data])), 0);
  return Buffer.concat([length, typeBuffer, data, crc]);
}

function crc32(buffer) {
  let crc = 0xffffffff;
  for (const byte of buffer) {
    crc ^= byte;
    for (let bit = 0; bit < 8; bit += 1) {
      crc = (crc >>> 1) ^ (crc & 1 ? 0xedb88320 : 0);
    }
  }
  return (crc ^ 0xffffffff) >>> 0;
}

function createIco(iconSizes, pngCache) {
  const header = Buffer.alloc(6);
  header.writeUInt16LE(0, 0);
  header.writeUInt16LE(1, 2);
  header.writeUInt16LE(iconSizes.length, 4);

  const entries = [];
  let offset = 6 + iconSizes.length * 16;
  for (const size of iconSizes) {
    const data = pngCache.get(size);
    const entry = Buffer.alloc(16);
    entry[0] = size >= 256 ? 0 : size;
    entry[1] = size >= 256 ? 0 : size;
    entry[2] = 0;
    entry[3] = 0;
    entry.writeUInt16LE(1, 4);
    entry.writeUInt16LE(32, 6);
    entry.writeUInt32LE(data.length, 8);
    entry.writeUInt32LE(offset, 12);
    entries.push(entry);
    offset += data.length;
  }

  return Buffer.concat([
    header,
    ...entries,
    ...iconSizes.map((size) => pngCache.get(size)),
  ]);
}

function createIcns(entries, pngCache) {
  const chunks = entries.map(([type, size]) => {
    const data = pngCache.get(size);
    const header = Buffer.alloc(8);
    header.write(type, 0, 4, 'ascii');
    header.writeUInt32BE(data.length + 8, 4);
    return Buffer.concat([header, data]);
  });
  const total = 8 + chunks.reduce((sum, chunk) => sum + chunk.length, 0);
  const header = Buffer.alloc(8);
  header.write('icns', 0, 4, 'ascii');
  header.writeUInt32BE(total, 4);
  return Buffer.concat([header, ...chunks]);
}
