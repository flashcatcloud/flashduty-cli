"use strict";

const crypto = require("node:crypto");
const { execFileSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

const DEFAULT_MIRROR_URL = "https://static.flashduty.com/flashduty-cli";
const GITHUB_RELEASES_URL = "https://github.com/flashcatcloud/flashduty-cli";
const DOWNLOAD_TIMEOUT_MS = 60_000;

const OS_MAP = {
  darwin: { osName: "Darwin", ext: "tar.gz", archiveBinaryName: "flashduty-cli", binaryName: "flashduty" },
  linux: { osName: "Linux", ext: "tar.gz", archiveBinaryName: "flashduty-cli", binaryName: "flashduty" },
  win32: { osName: "Windows", ext: "zip", archiveBinaryName: "flashduty-cli.exe", binaryName: "flashduty.exe" },
};

const ARCH_MAP = {
  x64: "x86_64",
  arm64: "arm64",
};

function toTag(version) {
  return version.startsWith("v") ? version : `v${version}`;
}

function resolvePlatform(platform = process.platform, arch = process.arch) {
  const osInfo = OS_MAP[platform];
  const archName = ARCH_MAP[arch];
  if (!osInfo || !archName) {
    throw new Error(
      `Unsupported platform/arch: ${platform}/${arch} (supported: darwin/linux/win32 on x64/arm64)`
    );
  }
  return {
    platform,
    arch,
    osName: osInfo.osName,
    archName,
    ext: osInfo.ext,
    archiveBinaryName: osInfo.archiveBinaryName,
    binaryName: osInfo.binaryName,
    assetName: `flashduty-cli_${osInfo.osName}_${archName}.${osInfo.ext}`,
  };
}

function normalizeBaseUrl(rawUrl) {
  const trimmed = String(rawUrl || "").trim().replace(/\/+$/, "");
  if (!trimmed.startsWith("https://")) {
    throw new Error(`Mirror URL must start with https:// (got ${JSON.stringify(rawUrl)})`);
  }
  return trimmed;
}

function candidateDownloadBases(version, env = process.env) {
  const tag = toTag(version);
  const bases = [];
  const hasCustom = Object.prototype.hasOwnProperty.call(env, "FLASHDUTY_MIRROR_URL")
    || Object.prototype.hasOwnProperty.call(env, "MIRROR_URL");
  const rawMirror = Object.prototype.hasOwnProperty.call(env, "FLASHDUTY_MIRROR_URL")
    ? env.FLASHDUTY_MIRROR_URL
    : env.MIRROR_URL;

  if (hasCustom) {
    // Explicit empty string disables the CDN mirror and downloads from GitHub Releases only,
    // matching install.sh / install.ps1.
    if (String(rawMirror || "").trim() !== "") {
      bases.push(`${normalizeBaseUrl(rawMirror)}/releases/download/${tag}`);
    }
  } else {
    bases.push(`${DEFAULT_MIRROR_URL}/releases/download/${tag}`);
  }

  const ghBase = `${GITHUB_RELEASES_URL}/releases/download/${tag}`;
  if (!bases.includes(ghBase)) {
    bases.push(ghBase);
  }
  return bases;
}

function parseChecksums(text) {
  const map = new Map();
  for (const rawLine of String(text || "").split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line) continue;
    const match = /^([a-fA-F0-9]{64})\s+\*?(.+)$/.exec(line);
    if (!match) continue;
    map.set(match[2].trim(), match[1].toLowerCase());
  }
  return map;
}

async function fetchBuffer(url, timeoutMs = DOWNLOAD_TIMEOUT_MS) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    const res = await fetch(url, {
      redirect: "follow",
      signal: controller.signal,
      headers: { "User-Agent": "flashduty-cli-npm" },
    });
    if (url.startsWith("https://") && res.url && !res.url.startsWith("https://")) {
      throw new Error(`Refusing insecure redirect from HTTPS to ${res.url}`);
    }
    if (!res.ok) {
      throw new Error(`HTTP ${res.status} ${res.statusText}`);
    }
    const arrayBuf = await res.arrayBuffer();
    return Buffer.from(arrayBuf);
  } finally {
    clearTimeout(timer);
  }
}

function sha256Hex(buf) {
  return crypto.createHash("sha256").update(buf).digest("hex");
}

function extractArchive(archivePath, extractDir, info) {
  if (info.ext === "tar.gz") {
    execFileSync("tar", ["-xzf", archivePath, "-C", extractDir, info.archiveBinaryName], {
      stdio: ["ignore", "pipe", "pipe"],
    });
    return;
  }

  // Windows .zip: Windows 10 1803+ and Windows 11 ship bsdtar with zip support;
  // fall back to PowerShell Expand-Archive if tar is unavailable or lacks zip support.
  try {
    execFileSync("tar", ["-xf", archivePath, "-C", extractDir, info.archiveBinaryName], {
      stdio: ["ignore", "pipe", "pipe"],
    });
  } catch {
    execFileSync(
      "powershell",
      [
        "-NoProfile",
        "-NonInteractive",
        "-Command",
        "Expand-Archive -LiteralPath $env:FD_ARCHIVE -DestinationPath $env:FD_DEST -Force",
      ],
      {
        stdio: ["ignore", "pipe", "pipe"],
        env: { ...process.env, FD_ARCHIVE: archivePath, FD_DEST: extractDir },
      }
    );
  }
}

function binaryLocation(packageRoot, info) {
  const vendorBinDir = path.join(packageRoot, "vendor", "bin");
  return {
    vendorRoot: path.join(packageRoot, "vendor"),
    vendorBinDir,
    binaryPath: path.join(vendorBinDir, info.binaryName),
    versionFile: path.join(vendorBinDir, ".version"),
  };
}

function userCacheLocation(tag, info, env = process.env) {
  const baseDir = info.platform === "win32"
    ? (env.LOCALAPPDATA || path.join(os.homedir(), "AppData", "Local"))
    : (env.XDG_CACHE_HOME || path.join(os.homedir(), ".cache"));
  const vendorRoot = path.join(baseDir, "flashduty-cli", "npm");
  const vendorBinDir = path.join(vendorRoot, tag);
  return {
    vendorRoot,
    vendorBinDir,
    binaryPath: path.join(vendorBinDir, info.binaryName),
    versionFile: path.join(vendorBinDir, ".version"),
  };
}

function isPermissionError(err) {
  return Boolean(err && (err.code === "EACCES" || err.code === "EPERM" || err.code === "EROFS"));
}

function isInstalled(loc, tag) {
  try {
    if (!fs.existsSync(loc.binaryPath)) return false;
    return fs.readFileSync(loc.versionFile, "utf8").trim() === tag;
  } catch {
    return false;
  }
}

function probeWritable(loc) {
  fs.mkdirSync(loc.vendorBinDir, { recursive: true });
  const rootProbe = fs.mkdtempSync(path.join(loc.vendorRoot, ".probe-"));
  fs.rmSync(rootProbe, { recursive: true, force: true });
  const binProbe = path.join(loc.vendorBinDir, `.probe-${process.pid}-${crypto.randomBytes(4).toString("hex")}`);
  fs.writeFileSync(binProbe, "");
  fs.rmSync(binProbe, { force: true });
}

function resolveInstalledBinary(options = {}) {
  const packageRoot = options.packageRoot || path.resolve(__dirname, "..");
  const pkg = JSON.parse(fs.readFileSync(path.join(packageRoot, "package.json"), "utf8"));
  const tag = toTag(options.version || pkg.version);
  const info = resolvePlatform(options.platform, options.arch);
  const primaryLoc = binaryLocation(packageRoot, info);
  if (isInstalled(primaryLoc, tag)) {
    return primaryLoc.binaryPath;
  }
  const fallbackLoc = userCacheLocation(tag, info, options.env);
  if (isInstalled(fallbackLoc, tag)) {
    return fallbackLoc.binaryPath;
  }
  return null;
}

async function ensureBinary(options = {}) {
  const packageRoot = options.packageRoot || path.resolve(__dirname, "..");
  const pkg = JSON.parse(fs.readFileSync(path.join(packageRoot, "package.json"), "utf8"));
  const version = options.version || pkg.version;
  const tag = toTag(version);
  const info = resolvePlatform(options.platform, options.arch);
  const primaryLoc = binaryLocation(packageRoot, info);
  const fallbackLoc = userCacheLocation(tag, info, options.env);

  if (isInstalled(primaryLoc, tag)) {
    return { binaryPath: primaryLoc.binaryPath, installed: false, version: tag };
  }
  if (options.allowCacheFallback && isInstalled(fallbackLoc, tag)) {
    return { binaryPath: fallbackLoc.binaryPath, installed: false, version: tag };
  }

  let targetLoc = primaryLoc;
  try {
    probeWritable(primaryLoc);
  } catch (err) {
    if (options.allowCacheFallback && isPermissionError(err)) {
      targetLoc = fallbackLoc;
      probeWritable(targetLoc);
    } else if (isPermissionError(err)) {
      throw new Error(
        `Cannot write to ${primaryLoc.vendorRoot} (${err.code}). ` +
          `Grant write permission to your global npm prefix, or set FLASHDUTY_NPM_SKIP_DOWNLOAD=1 to download into the user cache on first run.`
      );
    } else {
      throw err;
    }
  }

  const bases = options.baseUrls || candidateDownloadBases(version, options.env);
  const errors = [];

  for (const base of bases) {
    const checksumsUrl = `${base}/checksums.txt`;
    const assetUrl = `${base}/${info.assetName}`;
    let tmpDir;
    try {
      const checksumsBuf = await fetchBuffer(checksumsUrl, options.timeoutMs);
      const checksums = parseChecksums(checksumsBuf.toString("utf8"));
      const expectedSha = checksums.get(info.assetName);
      if (!expectedSha) {
        throw new Error(`checksums.txt does not contain ${info.assetName}`);
      }

      const assetBuf = await fetchBuffer(assetUrl, options.timeoutMs);
      const actualSha = sha256Hex(assetBuf);
      if (actualSha !== expectedSha) {
        throw new Error(
          `SHA-256 mismatch for ${info.assetName}: expected ${expectedSha}, got ${actualSha}`
        );
      }

      // Keep temp directory under vendorRoot so renameSync stays on the same filesystem.
      tmpDir = fs.mkdtempSync(path.join(targetLoc.vendorRoot, ".tmp-"));
      const archivePath = path.join(tmpDir, info.assetName);
      const extractDir = path.join(tmpDir, "extract");
      fs.mkdirSync(extractDir);
      fs.writeFileSync(archivePath, assetBuf);

      extractArchive(archivePath, extractDir, info);

      const extractedBinary = path.join(extractDir, info.archiveBinaryName);
      if (!fs.existsSync(extractedBinary)) {
        throw new Error(`Extracted archive did not contain ${info.archiveBinaryName}`);
      }
      if (info.platform !== "win32") {
        fs.chmodSync(extractedBinary, 0o755);
      }

      const stagedBinary = path.join(
        targetLoc.vendorBinDir,
        `.${info.binaryName}.tmp-${process.pid}-${crypto.randomBytes(6).toString("hex")}`
      );
      fs.renameSync(extractedBinary, stagedBinary);
      fs.renameSync(stagedBinary, targetLoc.binaryPath);
      fs.writeFileSync(targetLoc.versionFile, `${tag}\n`, "utf8");

      return { binaryPath: targetLoc.binaryPath, installed: true, version: tag, source: assetUrl };
    } catch (err) {
      errors.push(`${base}: ${err && err.message ? err.message : String(err)}`);
    } finally {
      if (tmpDir) {
        fs.rmSync(tmpDir, { recursive: true, force: true });
      }
    }
  }

  throw new Error(
    `Failed to install flashduty ${tag} (${info.assetName}):\n  - ${errors.join("\n  - ")}`
  );
}

module.exports = {
  resolvePlatform,
  normalizeBaseUrl,
  candidateDownloadBases,
  parseChecksums,
  sha256Hex,
  binaryLocation,
  resolveInstalledBinary,
  ensureBinary,
};
