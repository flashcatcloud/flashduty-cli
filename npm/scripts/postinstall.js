"use strict";

const { ensureBinary } = require("../lib/install");

async function main() {
  if (process.env.FLASHDUTY_NPM_SKIP_DOWNLOAD === "1") {
    return;
  }
  const result = await ensureBinary();
  if (result.installed) {
    process.stderr.write(`Installed flashduty ${result.version} -> ${result.binaryPath}\n`);
  }
}

main().catch((err) => {
  process.stderr.write(`${err && err.message ? err.message : String(err)}\n`);
  process.exit(1);
});
