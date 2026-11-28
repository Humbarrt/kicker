import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { createServer, type Server } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { admin, login } from './helpers.ts';

// Settings → Repositories (spec 11 §4): a repository served by address in the local network,
// made with the real `kicker release` commands – added after the preview and the warning, its
// key changed and accepted, then removed.
const bin = process.env.KICKER_BIN ?? '../bin/kicker';

let dir: string;
let server: Server;
let source: string;

function kicker(...args: string[]) {
	execFileSync(bin, args, { cwd: dir, stdio: 'pipe' });
}

// A repository: a key, kicker-repository.json, and a signed release of one module.
function publish(version: string, keyName: string) {
	kicker('release', 'keygen', '--test', '--out', 'keys', '--name', keyName);
	const key = readFileSync(join(dir, 'keys', keyName + '.pub'), 'utf8').split('\n')[1].trim();
	writeFileSync(join(dir, 'repo', 'kicker-repository.json'),
		JSON.stringify({ format: 1, name: 'Acme modules', author: 'Acme Ltd', description: 'LED strips for tables', public_key: key }));
	writeFileSync(join(dir, 'mods', 'led', 'platformio.ini'),
		`[kicker]\nmanifest = acme/led-strip\nversion = ${version}\nname = LED strip\ndescription = Lights up in the scoring team's color.\ncapabilities = acme.led/strip@1\n[env:zero]\nboard = waveshare_rp2040_zero\n`);
	kicker('release', 'manifest', '--version', version, '--url', source + '/latest', '--out', 'repo/latest', '--firmware', 'mods');
	kicker('release', 'sign', '--key', join('keys', keyName + '.key'), '--dir', 'repo/latest');
}

test.beforeAll(async () => {
	dir = mkdtempSync(join(tmpdir(), 'kicker-repo-'));
	for (const d of ['keys', 'repo/latest', 'mods/led/capabilities', 'mods/led/.pio/build/zero']) mkdirSync(join(dir, d), { recursive: true });
	writeFileSync(join(dir, 'mods/led/capabilities/acme.led~strip@1.schema.json'),
		JSON.stringify({ $defs: { 'command.color': { type: 'object', required: ['col'], properties: { col: { type: 'string' } } } } }));
	writeFileSync(join(dir, 'mods/led/.pio/build/zero/firmware.uf2'), 'uf2');
	server = createServer((req, res) => {
		try {
			res.end(readFileSync(join(dir, 'repo', decodeURIComponent(new URL(req.url!, 'http://x').pathname))));
		} catch {
			res.statusCode = 404;
			res.end();
		}
	});
	await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
	const addr = server.address();
	source = `http://127.0.0.1:${typeof addr === 'object' && addr ? addr.port : 0}`;
	publish('0.3.0', 'first');
});

test.afterAll(() => server?.close());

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
	publish('0.4.0', 'second');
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
	// the simulator's modules are the kicker project's own
	await expect(page.getByTestId('module-about').first()).toContainText('Kicker');
	await expect(page.getByTestId('module-no-repo')).toHaveCount(0);
});
