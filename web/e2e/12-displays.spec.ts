import { expect, test } from '@playwright/test';
import { admin, login, wake } from './helpers.ts';

test.beforeEach(async ({ page }) => login(page, admin));

// The simulated side displays follow the table (spec 12 §3): texts from the settings, the score
// from each side's point of view, the animations.
test('side displays: texts, score and animations', async ({ page }) => {
	await page.goto('/settings/table');
	const form = page.getByTestId('display-texts');
	await form.getByTestId('dtexts-lang').selectOption('en');
	await form.getByTestId('dtext-waiting').fill('Insert coin!');
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(form.getByRole('status')).toBeVisible();

	await page.goto('/');
	await wake(page);
	const home = page.getByTestId('sim-display-home');
	const away = page.getByTestId('sim-display-away');
	await expect(home.getByTestId('sim-display-msg')).toHaveText('Insert coin!');

	await page.getByRole('button', { name: 'Start game' }).first().click();
	await page.getByRole('dialog').getByRole('button', { name: 'Start game' }).click();
	await expect(home).toContainText('kickoff');
	await page.getByRole('button', { name: 'Ball into home goal' }).click(); // away scores
	await expect(away.getByTestId('sim-display-score')).toHaveText('1 : 0');
	await expect(home.getByTestId('sim-display-score')).toHaveText('0 : 1');
	await expect(away).toContainText('goal_for');
	await expect(home).toContainText('goal_against');

	// which scores: saved at once, the displays get it with their config
	await page.goto('/settings/table');
	await page.getByTestId('dlook-score').selectOption('own');
	await expect
		.poll(async () => ((await (await page.request.get('/api/sim')).json()) as { displays: { config: { score?: string } }[] }).displays.map((d) => d.config.score))
		.toEqual(['own', 'own']);
	await page.getByTestId('dlook-score').selectOption('both');

	await page.goto('/settings/table'); // back to the standard text
	await page.getByTestId('dtext-waiting').fill('');
	await page.getByTestId('display-texts').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByTestId('display-texts').getByRole('status')).toBeVisible();
});
