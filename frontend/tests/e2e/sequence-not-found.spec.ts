import { expect, test } from '@playwright/test';

test('shows a clean not-found state for unknown and invalid sequence ids', async ({ page }) => {
	for (const route of [
		{ id: '99999', heading: 'No Sequence with id 99999' },
		{ id: 'abc', heading: 'Invalid Sequence id' }
	]) {
		await page.goto(`/sequences/${route.id}`);

		await expect(page.getByRole('heading', { name: route.heading })).toBeVisible();
		await expect(page.getByText('sequence not found', { exact: true })).toBeHidden();
		await expect(page.getByRole('button', { name: 'Retry sequence' })).toBeHidden();
		const sequenceLinks = page.getByRole('main').getByRole('link', { name: /sequences/i });
		await expect(sequenceLinks).toHaveCount(1);
		await expect(sequenceLinks).toHaveAttribute('href', '/sequences');
		await expect(page.getByText('Loading…')).toBeHidden();
	}
});
