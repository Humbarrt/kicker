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

	// the canvases are drawn by the display core: lit pixels, and they change as the game goes on
	const lit = (testid: string) =>
		page.getByTestId(testid).getByTestId('sim-display-canvas').evaluate((c: HTMLCanvasElement) => {
			const d = c.getContext('2d')!.getImageData(0, 0, c.width, c.height).data;
			let n = 0;
			for (let i = 0; i < d.length; i += 4) if (d[i] > 128) n++;
			return n;
		});
	await expect.poll(() => lit('sim-display-home')).toBeGreaterThan(100);
	const before = await page.getByTestId('sim-display-away').getByTestId('sim-display-canvas').evaluate((c: HTMLCanvasElement) => c.toDataURL());
	await page.getByRole('button', { name: 'Ball into home goal' }).click(); // away scores again: 2 : 0
	await expect(away.getByTestId('sim-display-score')).toHaveText('2 : 0');
	await expect
		.poll(() => page.getByTestId('sim-display-away').getByTestId('sim-display-canvas').evaluate((c: HTMLCanvasElement) => c.toDataURL()))
		.not.toBe(before);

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

	// a text that a connected display would shorten: measured by the display core
	await page.goto('/settings/table');
	await page.getByTestId('dtext-waiting').fill('Insert a coin, both players please');
	await expect(page.getByTestId('dtext-waiting-short')).toContainText('128×64');
	await page.getByTestId('dtext-waiting').fill('Coin!');
	await expect(page.getByTestId('dtext-waiting-short')).toHaveCount(0);

	// the display lab: several sizes, an animation played frame by frame
	await page.goto('/lab/display');
	await expect(page.getByTestId('lab-canvas')).toHaveCount(2); // 128×32 and 128×64
	await page.getByTestId('lab-size-320x240').check();
	await expect(page.getByTestId('lab-canvas')).toHaveCount(3);
	await page.getByTestId('lab-pause').click();
	await page.getByTestId('lab-anim-goal_for').click();
	const frame = () => page.getByTestId('lab-canvas').first().evaluate((c: HTMLCanvasElement) => c.toDataURL());
	const f0 = await frame();
	for (let i = 0; i < 10; i++) await page.getByTestId('lab-step').click();
	await expect.poll(frame).not.toBe(f0);
	await expect(page.getByTestId('lab-frame-time')).toContainText('ms');

	await page.goto('/settings/table'); // back to the standard text
	await page.getByTestId('dtext-waiting').fill('');
	await page.getByTestId('display-texts').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByTestId('display-texts').getByRole('status')).toBeVisible();
});

// The display lab draws every animation and every variant at every screen size, without errors
// (spec 12 §8.2).
test('display lab: every animation at every size', async ({ page }) => {
	test.setTimeout(120_000); // 25 variants × 7 screens
	const errors: string[] = [];
	page.on('pageerror', (e) => errors.push(e.message));
	page.on('console', (m) => m.type() === 'error' && errors.push(m.text()));
	await page.goto('/lab/display');
	await expect(page.getByTestId('lab-canvas')).toHaveCount(2);
	for (const id of ['160x80', '240x135', '320x170', '320x240', '480x320']) await page.getByTestId(`lab-size-${id}`).check();
	await expect(page.getByTestId('lab-canvas')).toHaveCount(7);
	await page.getByTestId('lab-pause').click();
	const frames = () => page.getByTestId('lab-canvas').evaluateAll((cs) => (cs as HTMLCanvasElement[]).map((c) => c.toDataURL()));
	const buttons = page.locator('[data-testid^="lab-anim-"]');
	// each button: the name, and "×n" if it has n variants
	const anims = await buttons.evaluateAll((bs) =>
		bs.map((b) => ({ name: b.getAttribute('data-testid')!.slice('lab-anim-'.length), n: Number(/×(\d+)/.exec(b.textContent ?? '')?.[1] ?? 1) }))
	);
	expect(anims.map((a) => a.name)).toContain('comeback');
	const variants = page.getByRole('combobox', { name: 'Variant' });
	for (const { name, n } of anims) {
		for (let v = 0; v < n; v++) {
			await variants.selectOption({ index: v + 1 }); // after "Random"
			const before = await frames();
			await page.getByTestId(`lab-anim-${name}`).click();
			for (let i = 0; i < 6; i++) await page.getByTestId('lab-step').click(); // 0.2 s in
			const after = await frames();
			// at least one screen changed
			expect(after.some((f, i) => f !== before[i]), `${name} variant ${v + 1}`).toBe(true);
		}
	}
	expect(errors).toEqual([]);
});
