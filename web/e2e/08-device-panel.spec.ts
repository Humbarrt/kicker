import { expect, test } from '@playwright/test';
import { admin, baseURL, login } from './helpers.ts';
import { TestRepo } from './repo.ts';

// The device panel of a third-party capability (spec 11 §5): the simulator's LED strip
// (`--sim-third-party`, example.kicker/led_strip@1) gets a settings form and command buttons
// once a repository describes it; config and commands are checked against the schema.
const schema = {
	description: 'An LED strip along the table’s edge.',
	$defs: {
		config: {
			type: 'object', additionalProperties: false, properties: {
				brightness: { type: 'integer', minimum: 0, maximum: 100, title: 'Brightness', description: 'in percent' },
				effect: { enum: ['solid', 'pulse', 'rainbow'], title: 'Goal effect' },
				mirror: { type: 'boolean', title: 'Mirror the sides' }
			}
		},
		'event.changed': { type: 'object', required: ['col'], properties: { col: { type: 'string' } } },
		'command.color': { type: 'object', required: ['col'], properties: { col: { type: 'string', title: 'Color' } } },
		'command.off': { description: 'no data' }
	}
};
const repo = new TestRepo('Example strips', [
	{ dir: 'strip', mf: 'example/led-strip', name: 'LED strip', capabilities: { 'example.kicker/led_strip@1': schema } }
]);

test.beforeAll(async () => {
	await repo.start();
	repo.publish('1.0.0', 'strips');
});

test.afterAll(() => repo.stop());

test('drive a third-party module from its device panel', async ({ page }) => {
	await login(page, admin);
	const add = await page.request.post('/api/repositories', { data: { source: repo.source }, headers: { origin: baseURL() } });
	expect(add.ok(), await add.text()).toBeTruthy();

	await page.goto('/settings/modules');
	const card = page.locator('section.card').filter({ hasText: 'sim-led-strip' });
	await expect(card.getByTestId('module-about')).toContainText('LED strip');
	await expect(card.getByTestId('module-about')).toContainText('Example strips');
	const panel = card.getByTestId('device-panel');
	await expect(panel).toContainText('An LED strip along the table’s edge.');
	await expect(panel).toContainText('From Example strips.');

	// settings: checked against the schema, then stored and sent
	const cfg = panel.getByTestId('device-config');
	// the form takes the schema's limits (the server checks them too: Go tests)
	await cfg.locator('[data-field="brightness"]').fill('150');
	await cfg.getByTestId('device-config-save').click();
	expect(await cfg.locator('[data-field="brightness"]').evaluate((e) => (e as HTMLInputElement).validity.valid)).toBe(false);
	await cfg.locator('[data-field="brightness"]').fill('40');
	await cfg.locator('[data-field="effect"]').selectOption('"pulse"');
	await cfg.locator('[data-field="mirror"]').check();
	await cfg.getByTestId('device-config-save').click();
	await expect(cfg.getByTestId('device-config-error')).toHaveCount(0);
	await expect
		.poll(async () => {
			const mods = await (await page.request.get('/api/modules')).json();
			return mods.find((m: { uid: string }) => m.uid === 'sim-led-strip')?.caps[0].config;
		})
		.toEqual({ brightness: 40, effect: 'pulse', mirror: true });

	// commands: the module refuses a bad color, takes a good one, reports it as status and event
	const color = panel.locator('[data-command="color"]');
	await color.locator('[data-field="col"]').fill('red');
	await color.getByTestId('device-send').click();
	await expect(color.getByTestId('device-result')).toContainText('bad_args');
	await color.locator('[data-field="col"]').fill('#00ff00');
	await color.getByTestId('device-send').click();
	await expect(color.getByTestId('device-result')).toContainText('Sent');
	await expect(panel.getByTestId('device-events')).toContainText('{"col":"#00ff00"}');
	await expect(card).toContainText('color #00ff00');
	await panel.locator('[data-command="off"]').getByTestId('device-send').click();
	await expect(card).toContainText('ok: off');

	// the panel folds away
	await card.getByTestId('device-toggle').click();
	await expect(panel).toBeHidden();
});
