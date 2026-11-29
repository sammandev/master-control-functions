import { expect, test } from '@playwright/test';

test('does not show a sequences link while a sequence is loading', async ({ page }) => {
	const release = Promise.withResolvers<void>();
	await page.route('**/api/sequences/99999', async (route) => {
		await release.promise;
		await route.fulfill({ status: 404, json: { error: 'sequence not found' } });
	});

	const navigation = page.goto('/sequences/99999');
	await expect(page.getByText('Loading…')).toBeVisible();
	await expect(page.getByRole('main').getByRole('link', { name: /sequences/i })).toHaveCount(0);

	release.resolve();
	await navigation;
	await expect(page.getByRole('heading', { name: 'No Sequence with id 99999' })).toBeVisible();
});

test('shows a clean not-found state for unknown and invalid sequence ids', async ({ page }) => {
	const sequenceDetailRequests: string[] = [];
	page.on('request', (request) => {
		const path = new URL(request.url()).pathname;
		if (request.method() === 'GET' && path.startsWith('/api/sequences/')) {
			sequenceDetailRequests.push(path);
		}
	});

	for (const route of [
		{
			id: '99999',
			heading: 'No Sequence with id 99999',
			alert: 'Sequence 99999 not found',
			detailRequests: 1
		},
		{ id: 'abc', heading: 'Invalid Sequence id', alert: 'Invalid Sequence id', detailRequests: 0 }
	]) {
		const requestsBefore = sequenceDetailRequests.length;
		await page.goto(`/sequences/${route.id}`);

		await expect(page.getByRole('heading', { name: route.heading })).toBeVisible();
		await expect(page.locator('.sequence-announcer')).toContainText(route.alert);
		expect(sequenceDetailRequests.length - requestsBefore).toBe(route.detailRequests);
		await expect(page.getByText('sequence not found', { exact: true })).toBeHidden();
		await expect(page.getByRole('button', { name: 'Retry sequence' })).toBeHidden();
		const sequenceLinks = page.getByRole('main').getByRole('link', { name: /sequences/i });
		await expect(sequenceLinks).toHaveCount(1);
		await expect(sequenceLinks).toHaveAttribute('href', '/sequences');
		await expect(page.getByText('Loading…')).toBeHidden();
	}

	await page.route('**/api/sequences/1', (route) =>
		route.fulfill({
			json: {
				id: 1,
				name: 'Signed sequence',
				description: '',
				steps: [],
				created_at: '2026-01-01T00:00:00Z',
				updated_at: '2026-01-01T00:00:00Z'
			}
		})
	);
	await page.route('**/api/sequences/1/emit', (route) =>
		route.fulfill({ json: { text: '', steps: [] } })
	);
	await page.goto('/sequences/+1');
	await expect(page.getByRole('heading', { name: 'Signed sequence' })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Invalid Sequence id' })).toBeHidden();
});
