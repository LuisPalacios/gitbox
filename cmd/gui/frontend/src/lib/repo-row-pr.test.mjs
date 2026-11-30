import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';

test('I show both PR counts and the review popover', async (t) => {
  // The credential component test starts a Vite server in another test process.
  const cacheDir = await mkdtemp(join(tmpdir(), 'gitbox-repo-row-vite-'));
  t.after(() => rm(cacheDir, { recursive: true, force: true }));
  const server = await createServer({
    root: fileURLToPath(new URL('../../', import.meta.url)),
    configFile: fileURLToPath(new URL('../../vite.config.ts', import.meta.url)),
    cacheDir,
    logLevel: 'error',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, watch: null, ws: false },
  });
  try {
    const { default: RepoRow } = await server.ssrLoadModule('/src/lib/components/RepoRow.svelte');
    const { render } = await server.ssrLoadModule('svelte/server');
    const { languageStore } = await server.ssrLoadModule('/src/lib/i18n.ts');
    // The row reads the active session's stores; the fixture writes to its bundle (#381).
    const { activeSession } = await server.ssrLoadModule('/src/lib/stores.ts');
    const { get } = await server.ssrLoadModule('svelte/store');
    const { applyPRUpdate, prsByAccount, prSettings } = get(activeSession);

    const repoName = 'owner/project';
    const repoKey = 'source/' + repoName;
    const props = {
      repoName, repoKey, sourceKey: 'source', rowSourceKey: 'source', rowAccountKey: 'account',
      depth: 0, childCount: 0, descendants: [], isContainer: false, rowOpensDetail: true,
      state: { status: 'clean' }, deleteMode: false, fetchingRepos: {}, collapsedRepos: new Set(),
      workspaceChoices: new Set(), configEditors: [], configProfiles: [], configAIHarnesses: [],
    };
    const authored = [{ number: 1, repoFull: repoName, title: 'Authored fixture' }];
    const reviewRequested = [
      { number: 2, repoFull: repoName, title: 'First review fixture' },
      { number: 3, repoFull: repoName, title: 'Second review fixture' },
    ];
    prsByAccount.set({ account: { [repoName]: { authored, reviewRequested } } });

    const openReview = render(RepoRow, {
      props: { ...props, openPRPopover: repoKey + '|review' },
    }).body;
    assert.match(openReview, /class="pr-popover\b/);
    assert.match(openReview, /First review fixture/);
    assert.match(openReview, /Second review fixture/);
    assert.doesNotMatch(openReview, /Authored fixture/);
    assert.doesNotMatch(openReview, /lista puede estar incompleta/);

    applyPRUpdate({ accountKey: 'account', byRepo: { [repoName]: { authored, reviewRequested, partial: true } } });
    applyPRUpdate({ accountKey: 'account', byRepo: {}, error: 'Rate limited' });
    for (const [language, note] of [['en', 'This list may be incomplete.'], ['es', 'La lista puede estar incompleta.']]) {
      languageStore.set(language);
      const openPartial = render(RepoRow, {
        props: { ...props, openPRPopover: repoKey + '|review' },
      }).body;
      assert.ok(openPartial.includes(note));
      assert.match(openPartial, /First review fixture/);
    }


    const both = render(RepoRow, { props }).body.replace(/<!--[\s\S]*?-->/g, '');
    assert.match(both, /class="[^"]*pr-badge-authored[^"]*"[^>]*>\s*📝 1\s*<\/button>/u);
    assert.match(both, /class="[^"]*pr-badge-review[^"]*"[^>]*>\s*👀 2\s*<\/button>/u);

    prsByAccount.set({ account: { [repoName]: { authored, reviewRequested: [] } } });
    const authoredOnly = render(RepoRow, { props }).body;
    assert.match(authoredOnly, /pr-badge-authored/);
    assert.doesNotMatch(authoredOnly, /pr-badge-review/);

    prsByAccount.set({ account: { [repoName]: { authored, reviewRequested } } });
    prSettings.set({ enabled: false, includeDrafts: true });
    const disabled = render(RepoRow, { props }).body;
    assert.doesNotMatch(disabled, /pr-badge-authored|pr-badge-review/);

    languageStore.set('en');
    const deletionFailed = render(RepoRow, {
      props: {
        ...props, deleteMode: true,
        state: { status: 'upstream gone' },
        folderDeleteFailures: { [repoKey]: 'Fixture folder could not be removed' },
      },
    }).body;
    assert.match(deletionFailed, /folder-delete-failure/);
    assert.match(deletionFailed, /Fixture folder could not be removed/);
    assert.match(deletionFailed, /Stop showing owner\/project/);
    assert.doesNotMatch(deletionFailed, /Fix credential/);
  } finally {
    await server.close();
  }
});
