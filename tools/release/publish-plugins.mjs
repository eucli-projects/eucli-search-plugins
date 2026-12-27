#!/usr/bin/env node
/**
 * Layer-2 in-repo release driver CLI for `eucli-search-plugins`.
 * Consumes declarative Layer-1 publish specs emitted by `cmd/plugin-pack emit-specs`
 * and delegates ALL Release uploads, index commits, rollbacks, and remote verification
 * to Layer-1 `eucli-projects/release-workflows`.
 */
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { runPluginReleaseBatch } from './driver.mjs';
import { loadReleaseCore } from './load-core.mjs';

function printUsage() {
  console.log(`Usage:
  node tools/release/publish-plugins.mjs --specs-dir <dir> [options]

Options:
  --core <dir>           Path to Layer-1 release-workflows repo (or set RELEASE_CORE_DIR)
  --specs-dir <dir>      Directory containing JSON specs emitted by cmd/plugin-pack emit-specs (required)
  --plugin <id>          Publish a single plugin ID (omit for batch mode across all specs)
  --dry-run              Run Layer-1 preflight and preview index without mutating GitHub
  --force                Overwrite existing release assets & same-version index snapshot
  --skip-remote-verify   Explicitly skip post-publish remote index & asset verification
  --json                 Print machine-readable JSON report to stdout (logs go to stderr)
  -h, --help             Show this help message`);
}

function cliError(message) {
  const err = new Error(message);
  err.code = 'VALIDATION_ERROR';
  return err;
}

function takeValue(argv, index, flag) {
  const val = argv[index];
  if (val === undefined || val.startsWith('--')) {
    throw cliError(`参数 ${flag} 缺少值`);
  }
  return val;
}

export function parseArgs(argv) {
  const opts = {
    coreDir: '',
    specsDir: '',
    pluginId: '',
    dryRun: false,
    force: false,
    skipRemoteVerify: false,
    json: false,
    help: false,
  };

  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    switch (arg) {
      case '-h':
      case '--help':
        opts.help = true;
        break;
      case '--core':
        opts.coreDir = takeValue(argv, ++i, '--core');
        break;
      case '--specs-dir':
        opts.specsDir = takeValue(argv, ++i, '--specs-dir');
        break;
      case '--plugin':
        opts.pluginId = takeValue(argv, ++i, '--plugin');
        break;
      case '--dry-run':
        opts.dryRun = true;
        break;
      case '--force':
        opts.force = true;
        break;
      case '--skip-remote-verify':
        opts.skipRemoteVerify = true;
        break;
      case '--json':
        opts.json = true;
        break;
      default:
        throw cliError(`未知参数：${arg}`);
    }
  }
  return opts;
}

async function main() {
  const argv = process.argv.slice(2);
  if (argv.length === 0) {
    printUsage();
    return;
  }

  const opts = parseArgs(argv);
  if (opts.help) {
    printUsage();
    return;
  }
  if (!opts.specsDir) {
    throw cliError('必须提供 --specs-dir <dir>');
  }

  const core = await loadReleaseCore(opts.coreDir);
  const apiClient = new core.GitHubApiClient();
  const report = await runPluginReleaseBatch(
    {
      ...opts,
      logger: (line) => console.error(line),
    },
    apiClient,
    core,
  );

  if (opts.json) {
    console.log(JSON.stringify(report, null, 2));
    return;
  }

  const label = report.dryRun ? 'DRY-RUN' : 'LIVE';
  console.log(
    `[${label}] mode=${report.mode} total=${report.total} published=${report.publishedCount} dryRun=${report.dryRunCount} skipped=${report.skippedCount}`,
  );
}

const isMain = process.argv[1] && pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url;
if (isMain) {
  main().catch((err) => {
    const code = err?.code ? `[${err.code}] ` : '';
    console.error(`ERROR: ${code}${err?.message || String(err)}`);
    process.exit(1);
  });
}
