import fs from 'node:fs';
import path from 'node:path';
import { loadReleaseCore } from './load-core.mjs';

function isPlainObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function makeValidationError(core, message) {
  const Ctor = core?.ValidationError || Error;
  const err = new Ctor(message);
  if (!err.code) err.code = 'VALIDATION_ERROR';
  return err;
}

function makeIndexError(core, message) {
  const Ctor = core?.IndexError || Error;
  const err = new Ctor(message);
  if (!err.code) err.code = 'INDEX_ERROR';
  return err;
}

/**
 * Load and validate declarative Layer-1 publish specs emitted by `cmd/plugin-pack emit-specs`.
 * Resolves any relative asset paths against `specsDir` and sorts specs deterministically by `id`.
 */
export function loadSpecsFromDir(specsDir, pluginFilter = '', core = null) {
  const resolvedDir = path.resolve(String(specsDir || '').trim());
  if (!specsDir || !fs.existsSync(resolvedDir) || !fs.statSync(resolvedDir).isDirectory()) {
    throw makeValidationError(core, `发布规格目录不存在或不是目录：${specsDir}`);
  }

  const files = fs
    .readdirSync(resolvedDir)
    .filter((name) => name.toLowerCase().endsWith('.json'))
    .sort();
  if (files.length === 0) {
    throw makeValidationError(core, `发布规格目录中未找到任何 .json 文件：${resolvedDir}`);
  }

  const seenIds = new Set();
  const specs = [];
  for (const file of files) {
    const fullPath = path.join(resolvedDir, file);
    let parsed;
    try {
      parsed = JSON.parse(fs.readFileSync(fullPath, 'utf8'));
    } catch (err) {
      throw makeValidationError(core, `解析发布规格 JSON 失败（${fullPath}）：${err.message}`);
    }
    if (!isPlainObject(parsed)) {
      throw makeValidationError(core, `发布规格必须是 JSON 对象：${fullPath}`);
    }
    const id = String(parsed.id ?? '').trim();
    const version = String(parsed.version ?? '').trim();
    if (!id || !version) {
      throw makeValidationError(core, `发布规格缺少有效的 id 或 version：${fullPath}`);
    }
    if (seenIds.has(id)) {
      throw makeValidationError(core, `发布规格目录存在重复的插件 ID：${id}`);
    }
    seenIds.add(id);

    if (Array.isArray(parsed.assets)) {
      parsed.assets = parsed.assets.map((item) =>
        typeof item === 'string' && !path.isAbsolute(item) ? path.resolve(resolvedDir, item) : item,
      );
    }
    specs.push(parsed);
  }

  specs.sort((left, right) => (left.id < right.id ? -1 : left.id > right.id ? 1 : 0));

  const trimmedFilter = String(pluginFilter || '').trim();
  if (trimmedFilter) {
    const matched = specs.filter((spec) => spec.id === trimmedFilter);
    if (matched.length === 0) {
      throw makeValidationError(core, `在规格目录 ${resolvedDir} 中未找到目标插件：${trimmedFilter}`);
    }
    return { mode: 'single', specs: matched };
  }

  return { mode: 'batch', specs };
}

/**
 * Extract the highest published strict SemVer for `pluginId` from an `aggregate-history` index document.
 * Mirrors Layer-1 `upsertAggregateHistoryIndex` version selection semantics exactly.
 */
export function extractHighestPublishedVersion(indexDoc, indexTarget, pluginId, core) {
  if (indexDoc === null || indexDoc === undefined) return null;
  if (!isPlainObject(indexDoc)) {
    throw makeIndexError(core, '远端索引文件根节点必须是 JSON 对象');
  }

  const arrayField = indexTarget.arrayField || 'plugins';
  const idField = indexTarget.idField || 'id';
  const versionsField = indexTarget.versionsField || 'versions';
  const versionField = indexTarget.versionField || 'version';

  const items = indexDoc[arrayField];
  if (items === undefined) return null;
  if (!Array.isArray(items)) {
    throw makeIndexError(core, `远端索引字段 \`${arrayField}\` 必须是数组`);
  }

  const entry = items.find((item) => isPlainObject(item) && String(item[idField] ?? '').trim() === pluginId);
  if (!entry) return null;

  const versions = entry[versionsField];
  if (!Array.isArray(versions)) {
    throw makeIndexError(core, `远端索引条目 \`${pluginId}\` 的 \`${versionsField}\` 必须是数组`);
  }

  let highest = null;
  for (const rec of versions) {
    const ver = String(rec?.[versionField] ?? '').trim();
    if (!ver) {
      throw makeIndexError(core, `远端索引条目 \`${pluginId}\` 的历史记录缺少 \`${versionField}\` 字段`);
    }
    if (!highest || core.compareSemverStrict(ver, highest) > 0) {
      highest = ver;
    }
  }
  return highest;
}

/**
 * Classify a plugin in non-force live batch mode:
 * - `'publish'` when brand new or strictly higher SemVer than remote
 * - `'skip'` when equal to remote already-published version
 * - throws `IndexError` immediately on any version downgrade
 */
export function classifyBatchAction(pluginId, localVersion, remoteVersion, core) {
  const normalizedLocal = core.parseSemverStrict(localVersion);
  if (!normalizedLocal) {
    throw makeValidationError(core, `插件 ${pluginId} 版本号必须是严格三段式 SemVer（x.y.z）：${localVersion}`);
  }
  if (!remoteVersion) {
    return 'publish';
  }
  const cmp = core.compareSemverStrict(normalizedLocal, remoteVersion);
  if (cmp < 0) {
    throw makeIndexError(
      core,
      `插件 ${pluginId} 本地版本 ${normalizedLocal} 低于远端已发布版本 ${remoteVersion}，禁止降级发布`,
    );
  }
  return cmp === 0 ? 'skip' : 'publish';
}

async function fetchRemoteIndexDocument(apiClient, spec, core) {
  const indexTarget = spec.index;
  if (!isPlainObject(indexTarget) || indexTarget.mode !== 'aggregate-history') {
    throw makeValidationError(
      core,
      `批量增量发布模式要求规格 ${spec.id} 使用 aggregate-history 索引配置`,
    );
  }
  const repo = indexTarget.repo || spec.releaseRepo;
  const branch = indexTarget.branch || 'main';
  const file = indexTarget.file;
  const remote = await apiClient.getRepoFile(repo, file, branch, { allowAnonymous: false });
  if (!remote) {
    if (indexTarget.requireExistingIndex) {
      throw makeIndexError(core, `远端索引文件不存在：${repo}@${branch}:${file}`);
    }
    return null;
  }
  try {
    return JSON.parse(remote.content);
  } catch (err) {
    throw makeIndexError(core, `远端索引文件 \`${file}\` 不是合法 JSON：${err.message}`);
  }
}

function buildReportSummary({ mode, dryRun, force, items }) {
  return {
    mode,
    dryRun,
    force,
    total: items.length,
    publishedCount: items.filter((item) => item.action === 'published').length,
    dryRunCount: items.filter((item) => item.action === 'dry-run').length,
    skippedCount: items.filter((item) => item.action === 'skipped').length,
    items,
  };
}

/**
 * Orchestrate single-plugin or batch plugin release by delegating ALL GitHub Release uploads,
 * optimistic-concurrency index commits, rollbacks, and remote verification to Layer-1 `release-workflows`.
 */
export async function runPluginReleaseBatch(options, apiClient = null, core = null) {
  const resolvedCore = core || (await loadReleaseCore(options.coreDir));
  const client = apiClient || new resolvedCore.GitHubApiClient();
  const dryRun = Boolean(options.dryRun);
  const force = Boolean(options.force);
  const skipRemoteVerify = Boolean(options.skipRemoteVerify);
  const log = typeof options.logger === 'function' ? options.logger : () => {};

  const { mode, specs } = loadSpecsFromDir(options.specsDir, options.pluginId || '', resolvedCore);

  // Single-plugin mode, dry-run mode, or force mode: delegate every selected spec directly to Layer-1.
  if (mode === 'single' || dryRun || force) {
    const items = [];
    for (const spec of specs) {
      const label = dryRun ? 'DRY-RUN' : force ? 'FORCE-PUBLISH' : 'PUBLISH';
      log(`[${label}] ${spec.id} v${spec.version} -> Layer-1 release-workflows`);
      const pubResult = await resolvedCore.publishRelease(client, {
        ...spec,
        dryRun,
        force,
        skipRemoteVerify,
      });
      items.push({
        id: spec.id,
        version: spec.version,
        remoteVersion: pubResult.versionPolicy?.publishedVersion ?? null,
        action: dryRun ? 'dry-run' : 'published',
        tag: pubResult.tag,
        releaseRepo: pubResult.releaseRepo,
        indexRepo: pubResult.indexRepo,
        indexPath: pubResult.indexPath,
        releaseUrl: pubResult.releaseUrl,
        indexCommitUrl: pubResult.indexCommitUrl,
        versionPolicy: pubResult.versionPolicy,
        remoteVerification: pubResult.remoteVerification ?? null,
      });
    }
    return buildReportSummary({ mode, dryRun, force, items });
  }

  // Batch live non-force mode: inspect remote index first, pre-validate ALL plugins before any mutation,
  // skip unchanged versions cleanly, fail fast on any downgrade, and delegate bumped/new plugins to Layer-1.
  if (!client.hasReleaseToken()) {
    throw makeValidationError(resolvedCore, '缺少 GITHUB_TOKEN / RELEASE_TOKEN，无法执行正式发布');
  }

  const indexCache = new Map();
  const plan = [];
  for (const spec of specs) {
    const idx = spec.index;
    const cacheKey = `${idx?.repo || spec.releaseRepo}@${idx?.branch || 'main'}:${idx?.file || ''}`;
    let indexDoc;
    if (indexCache.has(cacheKey)) {
      indexDoc = indexCache.get(cacheKey);
    } else {
      indexDoc = await fetchRemoteIndexDocument(client, spec, resolvedCore);
      indexCache.set(cacheKey, indexDoc);
    }
    const remoteVersion = extractHighestPublishedVersion(indexDoc, idx, spec.id, resolvedCore);
    const decision = classifyBatchAction(spec.id, spec.version, remoteVersion, resolvedCore);
    plan.push({ spec, remoteVersion, decision });
  }

  const items = [];
  for (const step of plan) {
    const { spec, remoteVersion, decision } = step;
    if (decision === 'skip') {
      log(`[SKIP] ${spec.id} v${spec.version}: unchanged (already published on remote)`);
      items.push({
        id: spec.id,
        version: spec.version,
        remoteVersion,
        action: 'skipped',
        reason: 'unchanged',
      });
      continue;
    }

    log(
      `[PUBLISH] ${spec.id} v${spec.version} (remote: ${remoteVersion || 'none'}) -> Layer-1 release-workflows`,
    );
    const pubResult = await resolvedCore.publishRelease(client, {
      ...spec,
      dryRun: false,
      force: false,
      skipRemoteVerify,
    });
    items.push({
      id: spec.id,
      version: spec.version,
      remoteVersion,
      action: 'published',
      tag: pubResult.tag,
      releaseRepo: pubResult.releaseRepo,
      indexRepo: pubResult.indexRepo,
      indexPath: pubResult.indexPath,
      releaseUrl: pubResult.releaseUrl,
      indexCommitUrl: pubResult.indexCommitUrl,
      versionPolicy: pubResult.versionPolicy,
      remoteVerification: pubResult.remoteVerification ?? null,
    });
  }

  return buildReportSummary({ mode, dryRun, force, items });
}
