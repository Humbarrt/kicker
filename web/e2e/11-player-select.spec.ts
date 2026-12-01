import { expect, test } from '@playwright/test';
import { admin, login, wake } from './helpers.ts';

test.beforeEach(async ({ page }) => login(page, admin));

// Coins pick their player with the player picker, and the picker creates new players on the spot.
test('a coin for a player created in the picker', async ({ page }) => {
	await page.goto('/settings/coins');
	await page.getByLabel('Coin ID').fill('04E2E0000000A1');
	await expect(page.getByRole('button', { name: 'Add coin' })).toBeDisabled(); // no player yet
	await page.getByTestId('coin-add-player').click();

	const picker = page.locator('dialog[open]');
	await picker.getByTestId('pick-search').fill('Zoe');
	await expect(picker).toContainText('No player found.');
	await picker.getByTestId('pick-create').click(); // 'Create "Zoe"'
	await expect(page.locator('dialog[open]').getByLabel('Name', { exact: true })).toHaveValue('Zoe');
	await page.locator('dialog[open]').getByRole('button', { name: 'Create', exact: true }).click();
	await expect(page.locator('dialog[open]')).toHaveCount(0); // created and picked: both closed

	await expect(page.getByTestId('coin-add-player')).toContainText('Zoe');
	await page.getByRole('button', { name: 'Add coin' }).click();
	await expect(page.getByTestId('coin-player-04E2E0000000A1')).toContainText('Zoe');
});

test('a new player straight onto a side', async ({ page }) => {
	await page.goto('/');
	await wake(page);
	await page.getByTestId('roster-away').getByRole('button', { name: 'Add player' }).click();
	const picker = page.locator('dialog[open]');
	await picker.getByTestId('pick-new').click();
	await page.locator('dialog[open]').getByLabel('Name', { exact: true }).fill('Lou');
	await page.locator('dialog[open]').getByRole('button', { name: 'Create', exact: true }).click();
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	await expect(page.getByTestId('roster-away').getByTestId('reg')).toContainText('Lou');
});
