import { expect, test } from '@playwright/test';
import { admin, login } from './helpers.ts';
import { TestRepo } from './repo.ts';

// Settings → Repositories (spec 11 §4): a repository served by address in the local network,
// made with the real `kicker release` commands – added after the preview and the warning, its
// key changed and accepted, then removed.
const testRepo = new TestRepo('Acme modules', [{
	dir: 'led', mf: 'acme/led-strip', name: 'LED strip', description: "Lights up in the scoring team's color.",
	capabilities: { 'acme.led/strip@1': { $defs: { 'command.color': { type: 'object', required: ['col'], properties: { col: { type: 'string' } } } } } }
}]);
let source: string;

test.beforeAll(async () => {
	await testRepo.start();
	source = testRepo.source;
	testRepo.publish('0.3.0', 'first');
});

test.afterAll(() => testRepo.stop());

test('add a repository, accept a changed key, remove it', async ({ page }) => {
	await login(page, admin);
	await page.goto('/settings/repositories');
	await expect(page.locator('[data-repo="builtin"]')).toBeVisible();

	// adding: a bad address, then the preview with the warning
	await page.getByTestId('repo-add').click();
	await page.getByTestId('repo-source').fill('http://example.org/kicker');
	await page.getByTestId('repo-check').click();
	await expect(page.getByTestId('repo-add-error')).toContainText('only in the local network');
	await page.getByTestId('repo-source').fill(source);
	await page.getByTestId('repo-check').click();
	const preview = page.getByTestId('repo-preview');
	await expect(preview).toContainText('Acme modules');
	await expect(preview).toContainText('LED strip');
	await expect(page.getByTestId('repo-warning')).toContainText('come from Acme Ltd');
	const fingerprint = (await page.getByTestId('repo-preview-fingerprint').textContent())!.trim();
	expect(fingerprint).toMatch(/^[0-9A-F]{16}$/);
	await page.getByTestId('repo-confirm').click();
	await expect(page.getByTestId('repo-add-dialog')).toBeHidden();

	const repo = page.locator(`[data-repo="${source}"]`);
	await expect(repo.getByTestId('repo-version')).toHaveText('0.3.0');
	await expect(repo.getByTestId('repo-fingerprint')).toHaveText(fingerprint);
	await expect(repo).toContainText('Added by anna');
	await expect(repo.getByTestId('repo-module')).toContainText("Lights up in the scoring team's color.");

	// adding it again
	await page.getByTestId('repo-add').click();
	await page.getByTestId('repo-source').fill(source + '/');
	await page.getByTestId('repo-check').click();
	await expect(page.getByTestId('repo-add-error')).toHaveText('This repository has already been added.');
	await page.getByRole('button', { name: 'Cancel' }).click();

	// the maker signs with a new key: blocked until accepted
	testRepo.publish('0.4.0', 'second');
	await repo.getByTestId('repo-refresh').click();
	await expect(repo.getByTestId('repo-key-changed')).toBeVisible();
	await expect(repo.getByTestId('repo-version')).toHaveText('0.3.0');
	await repo.getByTestId('repo-key-review').click();
	const newKey = (await page.getByTestId('repo-key-new').textContent())!.trim();
	expect(newKey).not.toBe(fingerprint);
	await page.getByTestId('repo-key-accept').click();
	await expect(repo.getByTestId('repo-key-changed')).toBeHidden();
	await expect(repo.getByTestId('repo-version')).toHaveText('0.4.0');
	await expect(repo.getByTestId('repo-fingerprint')).toHaveText(newKey);

	// the audit log has all of it
	const log = await (await page.request.get('/api/audit?limit=20')).json();
	const actions = (log as { action: string }[]).map((e) => e.action);
	expect(actions).toContain('repository_added');
	expect(actions).toContain('repository_key_accepted');

	// removing
	page.once('dialog', (d) => d.accept());
	await repo.getByTestId('repo-menu').click();
	await repo.getByTestId('repo-remove').click();
	await expect(repo).toBeHidden();
	await expect(page.locator('[data-repo="builtin"]')).toBeVisible();
});

test('modules show the repository that describes them', async ({ page }) => {
	await login(page, admin);
	await page.goto('/settings/modules');
	// the simulator's modules are the kicker project's own; its LED strip is nobody's
	const goals = page.locator('section.card').filter({ hasText: 'sim-goal-sensor' });
	await expect(goals.getByTestId('module-about')).toContainText('Kicker');
	const strip = page.locator('section.card').filter({ hasText: 'sim-led-strip' });
	await expect(strip.getByTestId('module-no-repo')).toBeVisible();
	await expect(strip.getByTestId('not-described')).toBeVisible();
});
