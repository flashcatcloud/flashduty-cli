"use strict";

const assert = require("node:assert/strict");
const { execFileSync, spawnSync } = require("node:child_process");
const fs = require("node:fs");
const http = require("node:http");
const os = require("node:os");
const path = require("node:path");
const test = require("node:test");
const {
  candidateDownloadBases,
  ensureBinary,
  normalizeBaseUrl,
  parseChecksums,
  resolvePlatform,
  sha256Hex,
} = require("../lib/install");

test("resolvePlatform maps supported OS and arch combinations", () => {
  assert.deepEqual(resolvePlatform("darwin", "arm64"), {
    platform: "darwin",
    arch: "arm64",
    osName: "Darwin",
    archName: "arm64",
    ext: "tar.gz",
    archiveBinaryName: "flashduty-cli",
    binaryName: "flashduty",
    assetName: "flashduty-cli_Darwin_arm64.tar.gz",
  });
  assert.equal(resolvePlatform("darwin", "x64").assetName, "flashduty-cli_Darwin_x86_64.tar.gz");
  assert.equal(resolvePlatform("linux", "x64").assetName, "flashduty-cli_Linux_x86_64.tar.gz");
  assert.equal(resolvePlatform("linux", "arm64").assetName, "flashduty-cli_Linux_arm64.tar.gz");
  assert.equal(resolvePlatform("win32", "x64").assetName, "flashduty-cli_Windows_x86_64.zip");
  assert.equal(resolvePlatform("win32", "arm64").binaryName, "flashduty.exe");
  assert.throws(() => resolvePlatform("freebsd", "x64"), /Unsupported platform\/arch/);
  assert.throws(() => resolvePlatform("linux", "ia32"), /Unsupported platform\/arch/);
});

test("candidateDownloadBases orders mirror before GitHub Releases, honors empty override, and enforces https", () => {
  assert.deepEqual(candidateDownloadBases("1.12.0", {}), [
    "https://static.flashduty.com/flashduty-cli/releases/download/v1.12.0",
    "https://github.com/flashcatcloud/flashduty-cli/releases/download/v1.12.0",
  ]);

  assert.deepEqual(
    candidateDownloadBases("1.12.0", { FLASHDUTY_MIRROR_URL: "https://mirror.example.com/cli/" }),
    [
      "https://mirror.example.com/cli/releases/download/v1.12.0",
      "https://github.com/flashcatcloud/flashduty-cli/releases/download/v1.12.0",
    ]
  );

  // Explicit empty MIRROR_URL disables CDN mirror, matching install.sh / install.ps1
  assert.deepEqual(candidateDownloadBases("1.12.0", { MIRROR_URL: "" }), [
    "https://github.com/flashcatcloud/flashduty-cli/releases/download/v1.12.0",
  ]);

  assert.throws(() => normalizeBaseUrl("http://insecure.example.com"), /must start with https/);
});

test("parseChecksums parses standard sha256sum lines", () => {
  const hashA = "a".repeat(64);
  const hashB = "B".repeat(64);
  const parsed = parseChecksums(
    `${hashA}  flashduty-cli_Linux_x86_64.tar.gz\n${hashB} *flashduty-cli_Windows_x86_64.zip\ninvalid line\n`
  );
  assert.equal(parsed.get("flashduty-cli_Linux_x86_64.tar.gz"), hashA);
  assert.equal(parsed.get("flashduty-cli_Windows_x86_64.zip"), "b".repeat(64));
  assert.equal(parsed.size, 2);
});

function createFakePackageRoot(version = "1.12.0") {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "fd-npm-test-"));
  fs.writeFileSync(
    path.join(dir, "package.json"),
    JSON.stringify({ name: "@flashcatcloud/flashduty-cli", version })
  );
  return dir;
}

function createFakeArchive(binaryName, scriptBody, ext) {
  const workDir = fs.mkdtempSync(path.join(os.tmpdir(), "fd-archive-"));
  const binPath = path.join(workDir, binaryName);
  fs.writeFileSync(binPath, scriptBody, { mode: 0o755 });
  const archivePath = path.join(workDir, `archive.${ext}`);
  try {
    execFileSync("tar", [ext === "tar.gz" ? "-czf" : "-acf", archivePath, "-C", workDir, binaryName]);
  } catch (err) {
    if (ext !== "zip" || process.platform !== "win32") throw err;
    execFileSync(
      "powershell",
      [
        "-NoProfile",
        "-NonInteractive",
        "-Command",
        "Compress-Archive -LiteralPath $env:FD_BIN -DestinationPath $env:FD_ARCHIVE -Force",
      ],
      { env: { ...process.env, FD_BIN: binPath, FD_ARCHIVE: archivePath } }
    );
  }
  const buf = fs.readFileSync(archivePath);
  fs.rmSync(workDir, { recursive: true, force: true });
  return buf;
}

test("ensureBinary downloads, verifies sha256, falls back across mirrors, and handles read-only packageRoot", async (t) => {
  const info = resolvePlatform();
  const payload =
    info.platform === "win32"
      ? "@echo off\r\necho flashduty fake-1.12.0\r\n"
      : "#!/bin/sh\necho \"flashduty fake-1.12.0 $*\"\n";
  const archiveBuf = createFakeArchive(info.archiveBinaryName, payload, info.ext);
  const checksum = sha256Hex(archiveBuf);
  const checksumsTxt = `${checksum}  ${info.assetName}\n`;

  let primaryHits = 0;
  let secondaryHits = 0;
  const server = http.createServer((req, res) => {
    if (req.url.startsWith("/primary/")) {
      primaryHits++;
      res.writeHead(503);
      res.end("mirror down");
      return;
    }
    if (req.url === "/secondary/checksums.txt") {
      secondaryHits++;
      res.writeHead(200, { "Content-Type": "text/plain" });
      res.end(checksumsTxt);
      return;
    }
    if (req.url === "/badsha/checksums.txt") {
      res.writeHead(200, { "Content-Type": "text/plain" });
      res.end(`${"0".repeat(64)}  ${info.assetName}\n`);
      return;
    }
    if (req.url === `/secondary/${info.assetName}` || req.url === `/badsha/${info.assetName}`) {
      if (req.url.startsWith("/secondary/")) secondaryHits++;
      res.writeHead(200, { "Content-Type": "application/octet-stream" });
      res.end(archiveBuf);
      return;
    }
    res.writeHead(404);
    res.end("not found");
  });

  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  t.after(() => server.close());
  const { port } = server.address();
  const base = `http://127.0.0.1:${port}`;

  const pkgRoot = createFakePackageRoot("1.12.0");
  t.after(() => fs.rmSync(pkgRoot, { recursive: true, force: true }));

  // Rejects corrupted archive when SHA-256 mismatches
  await assert.rejects(
    ensureBinary({ packageRoot: pkgRoot, baseUrls: [`${base}/badsha`] }),
    /SHA-256 mismatch/
  );

  // Falls back from primary 503 to healthy secondary mirror
  const res1 = await ensureBinary({
    packageRoot: pkgRoot,
    baseUrls: [`${base}/primary`, `${base}/secondary`],
  });
  assert.equal(res1.installed, true);
  assert.equal(res1.version, "v1.12.0");
  assert.ok(fs.existsSync(res1.binaryPath));
  assert.equal(primaryHits, 1);
  assert.equal(secondaryHits, 2);

  if (info.platform !== "win32") {
    const out = execFileSync(res1.binaryPath, ["--version"], { encoding: "utf8" });
    assert.equal(out.trim(), "flashduty fake-1.12.0 --version");
  }

  // Second call is idempotent and makes zero network requests
  const res2 = await ensureBinary({
    packageRoot: pkgRoot,
    baseUrls: [`${base}/primary`],
  });
  assert.equal(res2.installed, false);
  assert.equal(primaryHits, 1);

  // Read-only packageRoot falls back to user cache when allowCacheFallback is true
  if (info.platform !== "win32" && typeof process.getuid === "function" && process.getuid() !== 0) {
    const roPkgRoot = createFakePackageRoot("1.12.0");
    const cacheBase = fs.mkdtempSync(path.join(os.tmpdir(), "fd-cache-test-"));
    t.after(() => {
      fs.chmodSync(roPkgRoot, 0o755);
      fs.rmSync(roPkgRoot, { recursive: true, force: true });
      fs.rmSync(cacheBase, { recursive: true, force: true });
    });
    fs.chmodSync(roPkgRoot, 0o555);
    const res3 = await ensureBinary({
      packageRoot: roPkgRoot,
      baseUrls: [`${base}/secondary`],
      allowCacheFallback: true,
      env: { XDG_CACHE_HOME: cacheBase },
    });
    assert.equal(res3.installed, true);
    assert.ok(res3.binaryPath.startsWith(cacheBase));
    assert.ok(fs.existsSync(res3.binaryPath));
  }
});

test("bin/flashduty.js forwards arguments and exit code from the installed binary", (t) => {
  if (process.platform === "win32") return;
  const info = resolvePlatform();
  const fakePkg = fs.mkdtempSync(path.join(os.tmpdir(), "fd-bin-test-"));
  t.after(() => fs.rmSync(fakePkg, { recursive: true, force: true }));

  const npmSrc = path.resolve(__dirname, "..");
  fs.cpSync(path.join(npmSrc, "package.json"), path.join(fakePkg, "package.json"));
  fs.cpSync(path.join(npmSrc, "bin"), path.join(fakePkg, "bin"), { recursive: true });
  fs.cpSync(path.join(npmSrc, "lib"), path.join(fakePkg, "lib"), { recursive: true });

  const vendorBin = path.join(fakePkg, "vendor", "bin");
  fs.mkdirSync(vendorBin, { recursive: true });
  fs.writeFileSync(
    path.join(vendorBin, info.binaryName),
    "#!/bin/sh\necho \"args:$*\"\nexit 42\n",
    { mode: 0o755 }
  );
  const pkg = JSON.parse(fs.readFileSync(path.join(fakePkg, "package.json"), "utf8"));
  fs.writeFileSync(path.join(vendorBin, ".version"), `v${pkg.version}\n`);

  const proc = spawnSync(process.execPath, [path.join(fakePkg, "bin", "flashduty.js"), "incident", "list"], {
    encoding: "utf8",
  });
  assert.equal(proc.stdout.trim(), "args:incident list");
  assert.equal(proc.status, 42);
});
