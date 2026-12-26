#!/usr/bin/env node
// Stages the 6 platform npm packages + main `native-next` package into dist/npm/
// from cross-compiled Go binaries in dist/nat-<goos>-<goarch>[.exe].
import fs from "node:fs";
import path from "node:path";

const version = (process.argv[2] || "0.1.0").replace(/^v/, "");
const root = process.cwd();
const distDir = path.join(root, "dist");
const outRoot = path.join(distDir, "npm");

const TARGETS = [
  { goos: "linux", goarch: "amd64", npmOs: "linux", npmCpu: "x64", ext: "" },
  { goos: "linux", goarch: "arm64", npmOs: "linux", npmCpu: "arm64", ext: "" },
  { goos: "darwin", goarch: "amd64", npmOs: "darwin", npmCpu: "x64", ext: "" },
  { goos: "darwin", goarch: "arm64", npmOs: "darwin", npmCpu: "arm64", ext: "" },
  { goos: "windows", goarch: "amd64", npmOs: "win32", npmCpu: "x64", ext: ".exe" },
  { goos: "windows", goarch: "arm64", npmOs: "win32", npmCpu: "arm64", ext: ".exe" },
];

fs.rmSync(outRoot, { recursive: true, force: true });
fs.mkdirSync(outRoot, { recursive: true });

for (const t of TARGETS) {
  const dirName = `native-next-${t.npmOs}-${t.npmCpu}`;
  const pkgName = `@blissorg/${dirName}`;
  const srcBin = path.join(distDir, `nat-${t.goos}-${t.goarch}${t.ext}`);
  if (!fs.existsSync(srcBin)) {
    throw new Error(`Missing compiled binary: ${srcBin}`);
  }
  const pkgDir = path.join(outRoot, dirName);
  const binDir = path.join(pkgDir, "bin");
  fs.mkdirSync(binDir, { recursive: true });

  const dstBin = path.join(binDir, `nat${t.ext}`);
  fs.copyFileSync(srcBin, dstBin);
  if (!t.ext) fs.chmodSync(dstBin, 0o755);

  const pkgJson = {
    name: pkgName,
    version,
    description: `Native Next Compiler (nat) binary for ${t.npmOs}-${t.npmCpu}`,
    homepage: "https://native-next.vercel.app",
    repository: {
      type: "git",
      url: "git+https://github.com/MayukhChakrabortyDX/Native-Next.git",
    },
    license: "MIT",
    os: [t.npmOs],
    cpu: [t.npmCpu],
    files: [`bin/nat${t.ext}`],
  };
  fs.writeFileSync(path.join(pkgDir, "package.json"), JSON.stringify(pkgJson, null, 2) + "\n");
}

// Stage main `native-next` package
const mainSrc = path.join(root, "npm", "native-next");
const mainDst = path.join(outRoot, "native-next");
fs.mkdirSync(path.join(mainDst, "bin"), { recursive: true });
fs.copyFileSync(path.join(mainSrc, "bin", "nat.js"), path.join(mainDst, "bin", "nat.js"));
fs.chmodSync(path.join(mainDst, "bin", "nat.js"), 0o755);
if (fs.existsSync(path.join(root, "README.md"))) {
  fs.copyFileSync(path.join(root, "README.md"), path.join(mainDst, "README.md"));
}

const mainPkg = JSON.parse(fs.readFileSync(path.join(mainSrc, "package.json"), "utf8"));
mainPkg.version = version;
for (const dep of Object.keys(mainPkg.optionalDependencies || {})) {
  mainPkg.optionalDependencies[dep] = version;
}
fs.writeFileSync(path.join(mainDst, "package.json"), JSON.stringify(mainPkg, null, 2) + "\n");

console.log(`Staged 7 npm packages for @blissorg/native-next@${version} in ${outRoot}`);
