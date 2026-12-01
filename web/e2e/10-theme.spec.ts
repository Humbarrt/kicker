import { expect, test } from '@playwright/test';
import { admin, login } from './helpers.ts';

// Light or dark, chosen per browser next to the language: automatic follows the system.
test('choose automatic, light or dark', async ({ page }) => {
	const html = page.locator('html');
	await page.emulateMedia({ colorScheme: 'dark' });
	await login(page, admin);
	await page.goto('/account');
	const picker = page.getByTestId('theme');
	await expect(picker).toHaveValue('auto');
	await expect(html).toHaveClass(/dark/); // the system is dark

	await picker.selectOption('light');
	await expect(html).not.toHaveClass(/dark/);
	await page.reload();
	await expect(html).not.toHaveClass(/dark/); // kept, and set before the page is drawn
	await expect(page.getByTestId('theme')).toHaveValue('light');

	await page.getByTestId('theme').selectOption('dark');
	await page.emulateMedia({ colorScheme: 'light' });
	await expect(html).toHaveClass(/dark/);
	// the palette turns around: cards are dark
	const bg = await page.locator('section.card').first().evaluate((el) => getComputedStyle(el).backgroundColor);
	expect(bg).not.toMatch(/255, 255, 255|oklab\(1 /);

	await page.getByTestId('theme').selectOption('auto');
	await expect(html).not.toHaveClass(/dark/); // follows the system again
	await page.emulateMedia({ colorScheme: 'dark' });
	await expect(html).toHaveClass(/dark/);
});
