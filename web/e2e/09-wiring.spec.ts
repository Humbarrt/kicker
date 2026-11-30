import { expect, test } from '@playwright/test';
import { admin, baseURL, login } from './helpers.ts';

// The wiring editor (spec 11 §6) with the simulator's generic module (`--sim-generic`): wire two
// light gates, see the module restart with them, lose the wiring and restore it.
test('wire a generic module, lose the wiring, restore it', async ({ page }) => {
	await login(page, admin);
	await page.goto('/settings/modules');
	const card = page.locator('section.card').filter({ hasText: 'sim-generic' });
	await expect(card.getByTestId('not-wired')).toBeVisible();
	await card.getByRole('button', { name: 'Set up wiring' }).click();

	const dialog = page.getByTestId('wiring-dialog');
	await expect(dialog).toContainText('Waveshare RP2040-Zero');
	await expect(dialog.getByTestId('wiring-empty')).toBeVisible();

	// two light gates; a pin taken by one is greyed out for the other
	await dialog.getByTestId('wiring-add').click();
	await dialog.getByTestId('wiring-add').click();
	const rows = dialog.getByTestId('wiring-row');
	await expect(rows).toHaveCount(2);
	await rows.nth(0).getByTestId('wiring-instance').fill('home');
	await rows.nth(0).locator('[data-pin="in"]').selectOption('2');
	await expect(rows.nth(1).locator('[data-pin="in"] option[value="2"]')).toBeDisabled();
	await expect(rows.nth(1).locator('[data-pin="in"] option[value="2"]')).toContainText('used by home');
	// GP16 drives the board's LED: not offered
	await expect(rows.nth(1).locator('[data-pin="in"] option[value="16"]')).toHaveCount(0);

	// names are checked as they are typed
	await rows.nth(1).getByTestId('wiring-instance').fill('Away');
	await expect(dialog.getByTestId('wiring-problems')).toContainText('Away: instance names');
	await expect(dialog.getByTestId('wiring-save')).toBeDisabled();
	await rows.nth(1).getByTestId('wiring-instance').fill('away');
	await rows.nth(1).locator('[data-pin="in"]').selectOption('3');
	await rows.nth(1).locator('[data-field="level"]').selectOption('"high"');
	await expect(dialog.getByTestId('wiring-problems')).toHaveCount(0);
	await dialog.getByTestId('wiring-save').click();
	await expect(dialog).toBeHidden();

	// the module restarts with both gates
	await expect(card.getByTestId('not-wired')).toBeHidden();
	await expect(card).toContainText('home');
	await expect(card).toContainText('away');
	await expect(card).toContainText('goal_sensor@1');

	// the editor shows what the module has
	await card.getByTestId('wiring-open').click();
	await expect(rows).toHaveCount(2);
	await expect(rows.nth(1).locator('[data-field="level"]')).toHaveValue('"high"');
	await expect(dialog.getByTestId('wiring-remembered')).toHaveCount(0);

	// the wiring is lost (cleared here; in real life a module flashed from scratch)
	await rows.nth(1).getByTestId('wiring-remove').click();
	await rows.nth(0).getByTestId('wiring-remove').click();
	await dialog.getByTestId('wiring-save').click();
	await expect(dialog).toBeHidden();
	await expect(card.getByTestId('not-wired')).toBeVisible();

	// the kicker remembers it
	await card.getByRole('button', { name: 'Set up wiring' }).click();
	const remembered = dialog.getByTestId('wiring-remembered');
	await expect(remembered).toContainText('Restore the wiring from');
	await expect(remembered).toContainText('home: Light gate in=GP2');
	await remembered.getByTestId('wiring-restore').click();
	await expect(dialog).toBeHidden();
	await expect(card.getByTestId('not-wired')).toBeHidden();
	await expect(card).toContainText('away');

	const log = await (await page.request.get('/api/audit?limit=20', { headers: { origin: baseURL() } })).json();
	const actions = (log as { action: string }[]).map((e) => e.action);
	expect(actions).toContain('module_wiring');
	expect(actions).toContain('module_wiring_restored');
});
