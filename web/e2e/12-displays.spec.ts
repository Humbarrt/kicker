import { expect, test } from '@playwright/test';
import { admin, login, wake } from './helpers.ts';

test.beforeEach(async ({ page }) => login(page, admin));

// The simulated side displays follow the table (spec 12 §3): texts and look from the settings, the score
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

	// the look: saved at once, the displays get it with their config
	type Sim = { displays: { config: { look?: { score?: string; sep?: string; top?: string[]; font?: string } } }[] };
	const looks = async () => ((await (await page.request.get('/api/sim')).json()) as Sim).displays.map((d) => d.config.look);
	await page.goto('/settings/table');
	await page.getByTestId('dlook-score').selectOption('own');
	await page.getByTestId('dlook').getByRole('button', { name: '•' }).click();
	await page.getByTestId('dlook-top-1').selectOption(''); // msg, else nothing more
	await expect.poll(async () => (await looks()).map((l) => [l?.score, l?.sep, l?.top?.join()])).toEqual([
		['own', ' • ', 'msg'],
		['own', ' • ', 'msg']
	]);

	// one display gets its own look on its module card
	await page.goto('/settings/modules');
	const card = page.locator('tr', { hasText: 'display@' }).first();
	await card.getByRole('button', { name: 'Settings' }).click();
	await page.getByTestId('own-look-toggle').check();
	await page.getByTestId('own-look-font').selectOption('smooth');
	await expect.poll(async () => (await looks()).map((l) => l?.font).sort()).toEqual(['pixel', 'smooth']); // only that one
	await page.getByTestId('own-look-toggle').uncheck();
	await expect.poll(async () => (await looks()).map((l) => l?.font)).toEqual(['pixel', 'pixel']);

	await page.goto('/settings/table');
	await page.getByTestId('dlook-score').selectOption('both');
	await page.getByTestId('dlook-top-add').selectOption('clock');

	await page.goto('/settings/table'); // back to the standard text
	await page.getByTestId('dtext-waiting').fill('');
	await page.getByTestId('display-texts').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByTestId('display-texts').getByRole('status')).toBeVisible();
});
