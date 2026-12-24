#!/usr/bin/env node
"use strict";

const { spawn } = require("node:child_process");
const path = require("node:path");
const { ensureBinary, resolveInstalledBinary, resolvePlatform } = require("../lib/install");

async function main() {
  const packageRoot = path.resolve(__dirname, "..");
  const info = resolvePlatform();
  let binaryPath = resolveInstalledBinary({ packageRoot });

  if (!binaryPath) {
    try {
      const res = await ensureBinary({ packageRoot, allowCacheFallback: true });
      binaryPath = res.binaryPath;
    } catch (err) {
      const script = info.platform === "win32" ? "install.ps1" : "install.sh";
      process.stderr.write(
        `flashduty binary is missing and could not be downloaded: ${err.message}\n` +
          `Reinstall without --ignore-scripts or install directly via https://static.flashduty.com/flashduty-cli/${script}\n`
      );
      process.exit(1);
    }
  }

  const child = spawn(binaryPath, process.argv.slice(2), {
    stdio: "inherit",
  });

  let childExited = false;
  // On POSIX terminals, Ctrl-C sends SIGINT to the whole foreground process group,
  // so ignore SIGINT in the wrapper and let the child handle it once.
  const ignoreSigint = () => {};
  const forwardSigterm = () => {
    if (!childExited) {
      try {
        child.kill("SIGTERM");
      } catch {
        // Child may already have exited.
      }
    }
  };
  process.on("SIGINT", ignoreSigint);
  process.on("SIGTERM", forwardSigterm);

  child.on("error", (err) => {
    childExited = true;
    process.stderr.write(`Failed to execute ${binaryPath}: ${err.message}\n`);
    process.exit(1);
  });

  child.on("exit", (code, signal) => {
    childExited = true;
    process.off("SIGINT", ignoreSigint);
    process.off("SIGTERM", forwardSigterm);
    if (signal) {
      process.kill(process.pid, signal);
      return;
    }
    process.exit(code === null ? 1 : code);
  });
}

main();
