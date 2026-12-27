import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import {
  classifyBatchAction,
  extractHighestPublishedVersion,
  loadSpecsFromDir,
  runPluginReleaseBatch,
} from '../tools/release/driver.mjs';
import { loadReleaseCore, resolveReleaseCoreDir } from '../tools/release/load-core.mjs';
import { parseArgs } from '../tools/release/publish-plugins.mjs';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const CLI_PATH = path.join(REPO_ROOT, 'tools', 'release', 'publish-plugins.mjs');

class FakeValidationError extends Error {
  constructor(message) {
    super(message);
    this.code = 'VALIDATION_ERROR';
  }
}

class FakeIndexError extends Error {
  constructor(message) {
    super(message);
    this.code = 'INDEX_ERROR';
  }
}

function parseSemverStrictFake(raw) {
  if (typeof raw !== 'string') return null;
  const trimmed = raw.trim();
  const parts = trimmed.split('.');
  if (parts.length !== 3) return null;
  return parts.every((seg) => /^\d+$/.test(seg) && (seg === '0' || !seg.startsWith('0')))
    ? trimmed
    : null;
}

function compareSemverStrictFake(left, right) {
  const l = parseSemverStrictFake(left);
  const r = parseSemverStrictFake(right);
  if (!l || !r) throw new FakeValidationError(`invalid semver: ${left} / ${right}`);
  const lp = l.split('.').map(Number);
  const rp = r.split('.').map(Number);
  for (let i = 0; i < 3; i++) {
    if (lp[i] !== rp[i]) return lp[i] < rp[i] ? -1 : 1;
  }
  return 0;
}

function makeFakeCore(publishImpl) {
  return {
    ValidationError: FakeValidationError,
    IndexError: FakeIndexError,
    parseSemverStrict: parseSemverStrictFake,
    compareSemverStrict: compareSemverStrictFake,
    publishRelease: publishImpl,
  };
}

function writeSpecFixture(specsDir, { id, version, assetPath, requireExistingIndex = true }) {
  const spec = {
    releaseRepo: 'eucli-projects/eucli-search-plugins',
    id,
    version,
    tagTemplate: '{id}-v{version}',
    name: `${id}-v${version}`,
    body: `Official esearch provider plugin release ${id}-v${version}`,
    assets: [assetPath],
    itemMetaTemplate: {
      id: '{{id}}',
      name: id,
      description: `${id} plugin`,
      kind: 'declarative',
      capabilities: ['search'],
      modes: ['general'],
      latestVersion: '{{version}}',
    },
    entryTemplate: {
      version: '{{version}}',
      protocolVersion: 1,
      publishedAt: '{{generatedAt}}',
      artifacts: [
        {
          os: 'any',
          arch: 'any',
          url: '{{assets[0].downloadUrl}}',
          sha256: '{{assets[0].sha256}}',
          size: '{{assets[0].sizeBytes}}',
          format: 'zip',
        },
      ],
    },
    index: {
      mode: 'aggregate-history',
      repo: 'eucli-projects/eucli-search-plugins',
      branch: 'main',
      file: 'registry/index.json',
      arrayField: 'plugins',
      idField: 'id',
      versionsField: 'versions',
      versionField: 'version',
      sortBy: 'id',
      timestampField: 'updatedAt',
      requireExistingIndex,
    },
  };
  fs.writeFileSync(path.join(specsDir, `${id}.json`), `${JSON.stringify(spec, null, 2)}\n`, 'utf8');
  return spec;
}

function runProcessAsync(command, args, options = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, { ...options, stdio: ['ignore', 'pipe', 'pipe'] });
    let stdout = '';
    let stderr = '';
    child.stdout.setEncoding('utf8');
    child.stderr.setEncoding('utf8');
    child.stdout.on('data', (chunk) => {
      stdout += chunk;
    });
    child.stderr.on('data', (chunk) => {
      stderr += chunk;
    });
    child.on('error', reject);
    child.on('close', (status) => resolve({ status, stdout, stderr }));
  });
}

function discoverLocalReleaseCoreDir() {
  const explicit = process.env.RELEASE_CORE_DIR;
  if (explicit && explicit.trim()) {
    return path.resolve(explicit.trim());
  }
  const candidates = [
    path.resolve(REPO_ROOT, '..', 'release-workflows'),
    path.resolve(REPO_ROOT, '..', '..', 'release-workflows'),
  ];
  for (const dir of candidates) {
    if (fs.existsSync(path.join(dir, 'lib', 'index.mjs'))) {
      return dir;
    }
  }
  return '';
}

test('loadReleaseCore resolves precedence and fails fast on missing entry', async () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'search-rel-nocore-'));
  try {
    assert.equal(resolveReleaseCoreDir(tmp), path.resolve(tmp));
    await assert.rejects(() => loadReleaseCore(tmp), /release-workflows/);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('CLI parseArgs handles all flags and rejects unknown or missing values', () => {
  const parsed = parseArgs([
    '--core', './core',
    '--specs-dir', './specs',
    '--plugin', 'tavily',
    '--dry-run',
    '--force',
    '--skip-remote-verify',
    '--json',
  ]);
  assert.deepEqual(parsed, {
    coreDir: './core',
    specsDir: './specs',
    pluginId: 'tavily',
    dryRun: true,
    force: true,
    skipRemoteVerify: true,
    json: true,
    help: false,
  });

  assert.throws(() => parseArgs(['--specs-dir']), /缺少值/);
  assert.throws(() => parseArgs(['--bogus']), /未知参数/);

  const helpRes = spawnSync(process.execPath, [CLI_PATH, '--help'], { encoding: 'utf8' });
  assert.equal(helpRes.status, 0);
  assert.match(helpRes.stdout, /--specs-dir/);
  assert.match(helpRes.stdout, /--core/);

  const missingSpecs = spawnSync(process.execPath, [CLI_PATH, '--dry-run'], { encoding: 'utf8' });
  assert.equal(missingSpecs.status, 1);
  assert.match(missingSpecs.stderr, /VALIDATION_ERROR/);
});

test('loadSpecsFromDir sorts specs, resolves relative assets, filters by plugin, and rejects duplicates', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'search-rel-specs-'));
  try {
    const fakeCore = makeFakeCore();
    const specsDir = path.join(tmp, 'specs');
    fs.mkdirSync(specsDir, { recursive: true });
    writeSpecFixture(specsDir, { id: 'zhihu', version: '1.1.0', assetPath: '../zhihu.zip' });
    writeSpecFixture(specsDir, { id: 'anysearch', version: '1.1.0', assetPath: path.join(tmp, 'anysearch.zip') });

    const batch = loadSpecsFromDir(specsDir, '', fakeCore);
    assert.equal(batch.mode, 'batch');
    assert.deepEqual(batch.specs.map((s) => s.id), ['anysearch', 'zhihu']);
    assert.equal(batch.specs[1].assets[0], path.resolve(specsDir, '../zhihu.zip'));

    const single = loadSpecsFromDir(specsDir, 'zhihu', fakeCore);
    assert.equal(single.mode, 'single');
    assert.equal(single.specs.length, 1);
    assert.equal(single.specs[0].id, 'zhihu');

    assert.throws(() => loadSpecsFromDir(specsDir, 'missing', fakeCore), /missing/);

    // Duplicate plugin ID across two spec files must fail fast
    fs.writeFileSync(
      path.join(specsDir, 'duplicate.json'),
      fs.readFileSync(path.join(specsDir, 'anysearch.json'), 'utf8'),
    );
    assert.throws(() => loadSpecsFromDir(specsDir, '', fakeCore), /重复/);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('extractHighestPublishedVersion and classifyBatchAction enforce strict SemVer transitions', () => {
  const fakeCore = makeFakeCore();
  const indexDoc = {
    schemaVersion: 1,
    plugins: [
      {
        id: 'tavily',
        versions: [{ version: '1.0.0' }, { version: '1.10.0' }, { version: '1.2.0' }],
      },
    ],
  };
  const target = { arrayField: 'plugins', idField: 'id', versionsField: 'versions', versionField: 'version' };

  assert.equal(extractHighestPublishedVersion(indexDoc, target, 'tavily', fakeCore), '1.10.0');
  assert.equal(extractHighestPublishedVersion(indexDoc, target, 'new-plugin', fakeCore), null);

  assert.equal(classifyBatchAction('new-plugin', '1.0.0', null, fakeCore), 'publish');
  assert.equal(classifyBatchAction('tavily', '1.10.1', '1.10.0', fakeCore), 'publish');
  assert.equal(classifyBatchAction('tavily', '1.10.0', '1.10.0', fakeCore), 'skip');
  assert.throws(() => classifyBatchAction('tavily', '1.9.9', '1.10.0', fakeCore), /禁止降级/);
});

test('driver single-plugin mode delegates strictly to Layer-1 publishRelease', async () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'search-rel-single-'));
  try {
    const specsDir = path.join(tmp, 'specs');
    fs.mkdirSync(specsDir, { recursive: true });
    const zip = path.join(tmp, 'anysearch.zip');
    fs.writeFileSync(zip, 'zip');
    writeSpecFixture(specsDir, { id: 'anysearch', version: '1.1.0', assetPath: zip });

    const calls = [];
    const fakeCore = makeFakeCore(async (_client, spec) => {
      calls.push(spec);
      if (!spec.dryRun && !spec.force) {
        throw new FakeIndexError('版本号 1.1.0 必须严格大于远端已发布版本 1.1.0');
      }
      return {
        dryRun: spec.dryRun,
        id: spec.id,
        version: spec.version,
        tag: `${spec.id}-v${spec.version}`,
        releaseRepo: spec.releaseRepo,
        versionPolicy: { status: spec.force ? 'force-overwrite' : 'already-published-dry-run-only' },
      };
    });

    const mockClient = { hasReleaseToken: () => true };

    // Live single plugin without force -> propagates Layer-1 fail-fast error
    await assert.rejects(
      () =>
        runPluginReleaseBatch(
          { specsDir, pluginId: 'anysearch', dryRun: false, force: false },
          mockClient,
          fakeCore,
        ),
      /严格大于/,
    );

    // Force single plugin -> delegates to Layer-1 with force=true
    const forceReport = await runPluginReleaseBatch(
      { specsDir, pluginId: 'anysearch', dryRun: false, force: true },
      mockClient,
      fakeCore,
    );
    assert.equal(forceReport.mode, 'single');
    assert.equal(forceReport.publishedCount, 1);
    assert.equal(forceReport.skippedCount, 0);
    assert.equal(calls.at(-1).force, true);
    assert.equal(calls.at(-1).dryRun, false);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('driver batch mode: dryRun and force delegate all; live non-force skips unchanged, publishes bumped & new, and aborts before publishing on downgrade', async () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'search-rel-batch-'));
  try {
    const specsDir = path.join(tmp, 'specs');
    fs.mkdirSync(specsDir, { recursive: true });
    const zipA = path.join(tmp, 'a.zip');
    const zipB = path.join(tmp, 'b.zip');
    const zipC = path.join(tmp, 'c.zip');
    fs.writeFileSync(zipA, 'a');
    fs.writeFileSync(zipB, 'b');
    fs.writeFileSync(zipC, 'c');

    writeSpecFixture(specsDir, { id: 'alpha', version: '1.1.0', assetPath: zipA }); // unchanged
    writeSpecFixture(specsDir, { id: 'beta', version: '1.2.0', assetPath: zipB }); // bumped
    writeSpecFixture(specsDir, { id: 'gamma', version: '1.0.0', assetPath: zipC }); // brand new

    const remoteIndex = {
      schemaVersion: 1,
      updatedAt: '2026-12-27T18:36:25Z',
      plugins: [
        { id: 'alpha', latestVersion: '1.1.0', versions: [{ version: '1.0.0' }, { version: '1.1.0' }] },
        { id: 'beta', latestVersion: '1.1.0', versions: [{ version: '1.1.0' }] },
      ],
    };

    const publishedIds = [];
    const logs = [];
    const fakeCore = makeFakeCore(async (_client, spec) => {
      publishedIds.push(`${spec.id}@${spec.version}:dry=${spec.dryRun}:force=${spec.force}`);
      return {
        dryRun: spec.dryRun,
        id: spec.id,
        version: spec.version,
        tag: `${spec.id}-v${spec.version}`,
        releaseRepo: spec.releaseRepo,
        indexRepo: spec.index.repo,
        indexPath: spec.index.file,
        releaseUrl: spec.dryRun ? null : `https://github.com/${spec.releaseRepo}/releases/tag/${spec.id}-v${spec.version}`,
        indexCommitUrl: spec.dryRun ? null : 'https://github.com/eucli-projects/eucli-search-plugins/commit/abc',
        versionPolicy: { status: spec.dryRun ? 'ok' : spec.force ? 'force-overwrite' : 'ok' },
      };
    });

    const mockClient = {
      hasReleaseToken: () => true,
      async getRepoFile() {
        return { sha: '0'.repeat(40), content: JSON.stringify(remoteIndex) };
      },
    };

    // 1. Batch dryRun=true -> delegates ALL 3 plugins to Layer-1
    const dryReport = await runPluginReleaseBatch(
      { specsDir, dryRun: true, force: false, logger: (l) => logs.push(l) },
      mockClient,
      fakeCore,
    );
    assert.equal(dryReport.mode, 'batch');
    assert.equal(dryReport.total, 3);
    assert.equal(dryReport.dryRunCount, 3);
    assert.equal(dryReport.skippedCount, 0);
    assert.deepEqual(publishedIds, [
      'alpha@1.1.0:dry=true:force=false',
      'beta@1.2.0:dry=true:force=false',
      'gamma@1.0.0:dry=true:force=false',
    ]);

    // 2. Batch force=true, dryRun=false -> delegates ALL 3 plugins with force=true
    publishedIds.length = 0;
    const forceReport = await runPluginReleaseBatch(
      { specsDir, dryRun: false, force: true, logger: (l) => logs.push(l) },
      mockClient,
      fakeCore,
    );
    assert.equal(forceReport.publishedCount, 3);
    assert.equal(forceReport.skippedCount, 0);
    assert.deepEqual(publishedIds, [
      'alpha@1.1.0:dry=false:force=true',
      'beta@1.2.0:dry=false:force=true',
      'gamma@1.0.0:dry=false:force=true',
    ]);

    // 3. Batch live non-force -> skips unchanged alpha, publishes bumped beta & brand-new gamma
    publishedIds.length = 0;
    logs.length = 0;
    const liveReport = await runPluginReleaseBatch(
      { specsDir, dryRun: false, force: false, logger: (l) => logs.push(l) },
      mockClient,
      fakeCore,
    );
    assert.equal(liveReport.total, 3);
    assert.equal(liveReport.skippedCount, 1);
    assert.equal(liveReport.publishedCount, 2);
    assert.deepEqual(publishedIds, [
      'beta@1.2.0:dry=false:force=false',
      'gamma@1.0.0:dry=false:force=false',
    ]);
    assert.equal(liveReport.items[0].action, 'skipped');
    assert.equal(liveReport.items[0].id, 'alpha');
    assert.ok(logs.some((line) => line.includes('[SKIP]') && line.includes('alpha')));

    // 4. Batch live non-force with ONE downgraded plugin -> aborts BEFORE publishing ANY plugin!
    publishedIds.length = 0;
    writeSpecFixture(specsDir, { id: 'zeta', version: '1.0.0', assetPath: zipC });
    remoteIndex.plugins.push({ id: 'zeta', latestVersion: '1.1.0', versions: [{ version: '1.1.0' }] });

    await assert.rejects(
      () =>
        runPluginReleaseBatch(
          { specsDir, dryRun: false, force: false },
          mockClient,
          fakeCore,
        ),
      /禁止降级/,
    );
    assert.equal(publishedIds.length, 0, 'downgrade check MUST abort batch before publishing any plugin');
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('REAL Layer-1 release-workflows integration: emit-specs + exact registry/index.json schema parity + live mock & CLI dry-run', async (t) => {
  const coreDir = discoverLocalReleaseCoreDir();
  if (!coreDir) {
    if (process.env.CI === 'true') {
      assert.fail('CI=true requires RELEASE_CORE_DIR pointing to eucli-projects/release-workflows');
    }
    t.skip('RELEASE_CORE_DIR not set and sibling release-workflows checkout not found');
    return;
  }

  const core = await loadReleaseCore(coreDir);
  const realRegistryRaw = fs.readFileSync(path.join(REPO_ROOT, 'registry', 'index.json'), 'utf8');
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'search-rel-real-core-'));

  try {
    const outDir = path.join(tmp, 'artifacts');
    const specsDir = path.join(tmp, 'specs');

    // 1. Emit real Layer-1 specs for declarative (`anysearch`) & multi-artifact executable (`zhihu`)
    for (const pluginId of ['anysearch', 'zhihu']) {
      const packRes = spawnSync(
        'go',
        [
          'run',
          './cmd/plugin-pack',
          'emit-specs',
          '--root',
          '.',
          '--out',
          outDir,
          '--specs-dir',
          specsDir,
          '--plugin',
          pluginId,
          '--release-repo',
          'eucli-projects/eucli-search-plugins',
        ],
        { cwd: REPO_ROOT, encoding: 'utf8' },
      );
      assert.equal(packRes.status, 0, `emit-specs ${pluginId} failed:\n${packRes.stderr}`);
    }

    // 2. End-to-end REAL CLI dry-run via local mock GitHub REST API serving real registry/index.json
    const server = http.createServer((req, res) => {
      if (req.url && req.url.startsWith('/repos/eucli-projects/eucli-search-plugins/contents/registry/index.json')) {
        res.writeHead(200, { 'Content-Type': 'application/json' });
        res.end(
          JSON.stringify({
            sha: '1'.repeat(40),
            content: Buffer.from(realRegistryRaw, 'utf8').toString('base64'),
          }),
        );
        return;
      }
      res.writeHead(404, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ message: 'Not Found' }));
    });
    await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
    const { port } = server.address();
    try {
      const cliDryRes = await runProcessAsync(
        process.execPath,
        [CLI_PATH, '--core', coreDir, '--specs-dir', specsDir, '--dry-run', '--json'],
        {
          cwd: REPO_ROOT,
          env: {
            ...process.env,
            GITHUB_API_URL: `http://127.0.0.1:${port}`,
            GITHUB_TOKEN: '',
            RELEASE_TOKEN: '',
            INDEX_REPO_TOKEN: '',
          },
        },
      );
      assert.equal(cliDryRes.status, 0, `CLI dry-run failed:\n${cliDryRes.stderr}`);
      const dryReport = JSON.parse(cliDryRes.stdout);
      assert.equal(dryReport.mode, 'batch');
      assert.equal(dryReport.dryRun, true);
      assert.equal(dryReport.dryRunCount, 2);
      const zhihuItem = dryReport.items.find((i) => i.id === 'zhihu');
      assert.ok(zhihuItem);
      assert.equal(zhihuItem.versionPolicy.status, 'already-published-dry-run-only');
    } finally {
      server.closeAllConnections?.();
      await new Promise((resolve) => server.close(resolve));
    }

    // 3. Full LIVE atomic transaction through real Layer-1 publishRelease + verifyRemoteIndex
    // Simulate bumping `zhihu` to 1.2.0 while keeping `anysearch` at 1.1.0 (unchanged -> skipped!)
    const zhihuSpecPath = path.join(specsDir, 'zhihu.json');
    const zhihuSpec = JSON.parse(fs.readFileSync(zhihuSpecPath, 'utf8'));
    zhihuSpec.version = '1.2.0';
    zhihuSpec.name = 'zhihu-v1.2.0';
    zhihuSpec.body = 'Official esearch provider plugin release zhihu-v1.2.0';
    fs.writeFileSync(zhihuSpecPath, `${JSON.stringify(zhihuSpec, null, 2)}\n`, 'utf8');

    let currentIndexContent = realRegistryRaw;
    const uploadedAssets = new Map();
    const createdReleases = [];

    const mockClient = {
      hasReleaseToken: () => true,
      hasIndexWriteToken: () => true,
      async getRepoFile() {
        return { sha: '2'.repeat(40), content: currentIndexContent };
      },
      async getReleaseByTag() {
        return null;
      },
      async createRelease(repoSlug, { tag, name, body }) {
        createdReleases.push({ repoSlug, tag, name, body });
        return {
          id: 700,
          html_url: `https://github.com/${repoSlug}/releases/tag/${tag}`,
          upload_url: 'https://uploads.github.com/repos/eucli-projects/eucli-search-plugins/releases/700/assets{?name,label}',
        };
      },
      async uploadReleaseAsset(_release, { fileName, filePath, sizeBytes }) {
        uploadedAssets.set(fileName, {
          sizeBytes: sizeBytes ?? fs.statSync(filePath).size,
          sha256: crypto.createHash('sha256').update(fs.readFileSync(filePath)).digest('hex'),
        });
        return { id: 800 + uploadedAssets.size };
      },
      async putRepoFile(_repo, _file, _branch, _msg, content) {
        currentIndexContent = content;
        return 'https://github.com/eucli-projects/eucli-search-plugins/commit/deadbeef';
      },
      async probeAssetUrl(downloadUrl) {
        const name = decodeURIComponent(new URL(downloadUrl).pathname.split('/').pop() || '');
        const meta = uploadedAssets.get(name);
        if (!meta) {
          return { url: downloadUrl, finalUrl: downloadUrl, status: 404, ok: false, method: 'HEAD', contentLength: null };
        }
        return {
          url: downloadUrl,
          finalUrl: downloadUrl,
          status: 200,
          ok: true,
          method: 'HEAD',
          contentLength: meta.sizeBytes,
        };
      },
    };

    const liveReport = await runPluginReleaseBatch(
      { specsDir, dryRun: false, force: false },
      mockClient,
      core,
    );

    assert.equal(liveReport.mode, 'batch');
    assert.equal(liveReport.skippedCount, 1);
    assert.equal(liveReport.publishedCount, 1);
    assert.equal(createdReleases.length, 1);
    assert.equal(createdReleases[0].tag, 'zhihu-v1.2.0');

    const zhihuPub = liveReport.items.find((i) => i.id === 'zhihu');
    assert.equal(zhihuPub.action, 'published');
    assert.equal(zhihuPub.remoteVerification.ok, true);
    assert.equal(zhihuPub.remoteVerification.pureIndexRepoChecked, false);
    assert.equal(zhihuPub.remoteVerification.verifiedAssets.length, 3);
    assert.deepEqual(zhihuPub.remoteVerification.verifiedHistoricalVersions, ['1.0.0', '1.1.0']);

    // Assert 100% schema parity on updated registry/index.json
    const updatedDoc = JSON.parse(currentIndexContent);
    assert.equal(updatedDoc.schemaVersion, 1);
    assert.match(updatedDoc.updatedAt, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}/);
    const ids = updatedDoc.plugins.map((p) => p.id);
    assert.deepEqual(ids, [...ids].sort());

    const zhihuPlugin = updatedDoc.plugins.find((p) => p.id === 'zhihu');
    assert.equal(zhihuPlugin.latestVersion, '1.2.0');
    assert.equal(zhihuPlugin.kind, 'executable');
    assert.deepEqual(
      zhihuPlugin.versions.map((v) => v.version),
      ['1.0.0', '1.1.0', '1.2.0'],
    );
    const v120 = zhihuPlugin.versions.find((v) => v.version === '1.2.0');
    assert.equal(v120.protocolVersion, 1);
    assert.deepEqual(v120.cliCompatibility, {
      maximumVersionExclusive: '1.0.0',
      minimumVersion: '0.1.0',
    });
    assert.equal(v120.artifacts.length, 3);
    for (const art of v120.artifacts) {
      assert.equal(typeof art.size, 'number', 'artifact.size MUST be an integer number, not a string');
      assert.ok(Number.isSafeInteger(art.size) && art.size > 0);
      assert.equal(art.format, 'zip');
      assert.match(
        art.url,
        /^https:\/\/github\.com\/eucli-projects\/eucli-search-plugins\/releases\/download\/zhihu-v1\.2\.0\/.+\.zip$/,
      );
      const fileName = path.basename(new URL(art.url).pathname);
      assert.equal(art.sha256, uploadedAssets.get(fileName).sha256);
      assert.equal(art.size, uploadedAssets.get(fileName).sizeBytes);
    }
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});
