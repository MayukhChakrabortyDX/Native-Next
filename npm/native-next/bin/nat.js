#!/usr/bin/env node
"use strict";

const { execFileSync } = require("node:child_process");
const path = require("node:path");

const PLATFORMS = {
  "linux-x64": ["@blissorg/native-next-linux-x64", "bin/nat"],
  "linux-arm64": ["@blissorg/native-next-linux-arm64", "bin/nat"],
  "darwin-x64": ["@blissorg/native-next-darwin-x64", "bin/nat"],
  "darwin-arm64": ["@blissorg/native-next-darwin-arm64", "bin/nat"],
  "win32-x64": ["@blissorg/native-next-win32-x64", "bin/nat.exe"],
  "win32-arm64": ["@blissorg/native-next-win32-arm64", "bin/nat.exe"],
};

const key = `${process.platform}-${process.arch}`;
const entry = PLATFORMS[key];

if (!entry) {
  console.error(
    `[nat] Unsupported platform: ${key}.\n` +
      `Supported platforms: ${Object.keys(PLATFORMS).join(", ")}.\n` +
      `Download or build from source: https://github.com/MayukhChakrabortyDX/Native-Next`
  );
  process.exit(1);
}

let binPath;
try {
  binPath = require.resolve(`${entry[0]}/${entry[1]}`);
} catch {
  console.error(
    `[nat] Could not locate native binary package "${entry[0]}".\n` +
      `Reinstall without --no-optional (e.g. "npm i -g @blissorg/native-next") or grab the binary from:\n` +
      `https://github.com/MayukhChakrabortyDX/Native-Next/releases/latest`
  );
  process.exit(1);
}

try {
  execFileSync(binPath, process.argv.slice(2), {
    stdio: "inherit",
    env: process.env,
  });
} catch (err) {
  if (typeof err.status === "number") {
    process.exit(err.status);
  }
  console.error(`[nat] Failed to execute ${path.basename(binPath)}:`, err.message);
  process.exit(1);
}
