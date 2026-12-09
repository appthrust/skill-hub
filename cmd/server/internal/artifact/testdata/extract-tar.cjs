// Header parsing mirrors vercel-labs/skills 1.10.1:
// src/sources/wellknown.ts extractTarGz/readTarString (lines 904-968).
const { readFileSync } = require('node:fs');
const { gunzipSync } = require('node:zlib');
const tar = gunzipSync(readFileSync(0), { maxOutputLength: 6 << 20 });
const files = new Map();
const executables = new Set();
const readTarString = (buffer, offset, length) => {
  const slice = buffer.subarray(offset, offset + length);
  const nul = slice.indexOf(0);
  return new TextDecoder().decode(nul >= 0 ? slice.subarray(0, nul) : slice);
};
let offset = 0;
while (offset + 512 <= tar.length) {
  const header = tar.subarray(offset, offset + 512);
  if (header.every((byte) => byte === 0)) break;
  const name = readTarString(header, 0, 100);
  const mode = Number.parseInt(readTarString(header, 100, 8).trim(), 8);
  const sizeText = readTarString(header, 124, 12).trim();
  const typeFlag = header[156];
  const prefix = readTarString(header, 345, 155);
  const path = prefix ? `${prefix}/${name}` : name;
  const size = Number.parseInt(sizeText || '0', 8);
  if (!Number.isFinite(size) || size < 0) throw new Error('Invalid tar entry size');
  offset += 512;
  if (typeFlag === 0x32 || typeFlag === 0x31) throw new Error('Archive link entry');
  if (typeFlag === 0 || typeFlag === 0x30) {
    if (offset + size > tar.length) throw new Error('Truncated tar archive');
    files.set(path, tar.subarray(offset, offset + size));
    if (mode & 0o111) executables.add(path);
    else executables.delete(path);
  }
  offset += Math.ceil(size / 512) * 512;
}
if (!files.has('SKILL.md')) throw new Error('Missing root SKILL.md');
process.stdout.write(JSON.stringify([...files].map(([path, content]) => ({
  path,
  executable: executables.has(path),
  base64: content.toString('base64'),
}))));
