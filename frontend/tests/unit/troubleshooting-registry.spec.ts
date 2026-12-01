import { afterEach, describe, expect, test, vi } from 'vitest';
import {
	createTroubleshootingCategory,
	createTroubleshootingProject,
	deleteTroubleshootingCategory,
	deleteTroubleshootingProject,
	listTroubleshootingCategories,
	listTroubleshootingProjects,
	reorderTroubleshootingCategory,
	reorderTroubleshootingProject,
	updateTroubleshootingCategory,
	updateTroubleshootingProject
} from '../../src/lib/troubleshooting-registry';

function mockJsonResponse(body: unknown, status = 200) {
	const fetchMock = vi.fn(
		async () =>
			new Response(JSON.stringify(body), {
				status,
				headers: { 'Content-Type': 'application/json' }
			})
	);
	vi.stubGlobal('fetch', fetchMock);
	return fetchMock;
}

afterEach(() => vi.unstubAllGlobals());

test('deletes a project without a reassignment query', async () => {
	const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
	vi.stubGlobal('fetch', fetchMock);
	await deleteTroubleshootingProject('Project/Alpha');
	expect(fetchMock).toHaveBeenCalledWith('/api/troubleshooting/projects/Project%2FAlpha', {
		method: 'DELETE'
	});
});

describe('troubleshooting category registry client', () => {
	test('lists categories from the exact collection route', async () => {
		const fetchMock = mockJsonResponse({ items: [], total: 0 });

		await expect(listTroubleshootingCategories()).resolves.toEqual({ items: [], total: 0 });
		expect(fetchMock).toHaveBeenCalledWith('/api/troubleshooting/categories', undefined);
	});

	test('creates a category with the JSON body unchanged', async () => {
		const input = { label: 'Line Setup' };
		const fetchMock = mockJsonResponse({ key: 'line-setup', ...input });

		await createTroubleshootingCategory(input);
		expect(fetchMock).toHaveBeenCalledWith('/api/troubleshooting/categories', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(input)
		});
	});

	test('updates a category using its case-preserved encoded key', async () => {
		const input = { label: 'Line Setup', sort_order: 4 };
		const fetchMock = mockJsonResponse({ key: 'Line Setup/Primary', ...input });

		await updateTroubleshootingCategory('Line Setup/Primary', input);
		expect(fetchMock).toHaveBeenCalledWith(
			'/api/troubleshooting/categories/Line%20Setup%2FPrimary',
			{
				method: 'PUT',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(input)
			}
		);
	});

	test('reorders a category with a JSON request', async () => {
		const fetchMock = mockJsonResponse({ items: [] });

		await reorderTroubleshootingCategory('connection', 'execution');
		expect(fetchMock).toHaveBeenCalledWith('/api/troubleshooting/categories/reorder', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ key: 'connection', with_key: 'execution' })
		});
	});

	test('deletes a category with encoded key and replacement query', async () => {
		const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
		vi.stubGlobal('fetch', fetchMock);

		await deleteTroubleshootingCategory('foo-bar', 'connection');
		expect(fetchMock).toHaveBeenCalledWith(
			'/api/troubleshooting/categories/foo-bar?reassign_to=connection',
			{ method: 'DELETE' }
		);
	});
});

describe('troubleshooting project registry client', () => {
	test('lists projects from the exact collection route', async () => {
		const fetchMock = mockJsonResponse({ items: [], total: 0 });

		await expect(listTroubleshootingProjects()).resolves.toEqual({ items: [], total: 0 });
		expect(fetchMock).toHaveBeenCalledWith('/api/troubleshooting/projects', undefined);
	});

	test('creates a project with the JSON body unchanged', async () => {
		const input = { label: 'Needs Review' };
		const fetchMock = mockJsonResponse({ key: 'needs-review', ...input });

		await createTroubleshootingProject(input);
		expect(fetchMock).toHaveBeenCalledWith('/api/troubleshooting/projects', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(input)
		});
	});

	test('updates a project using its case-preserved encoded key', async () => {
		const input = {
			label: 'Needs Review',
			sort_order: 5
		};
		const fetchMock = mockJsonResponse({ key: 'Review/Level', ...input });

		await updateTroubleshootingProject('Review/Level', input);
		expect(fetchMock).toHaveBeenCalledWith('/api/troubleshooting/projects/Review%2FLevel', {
			method: 'PUT',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(input)
		});
	});

	test('reorders a project with a JSON request', async () => {
		const fetchMock = mockJsonResponse({ items: [] });

		await reorderTroubleshootingProject('critical', 'high');
		expect(fetchMock).toHaveBeenCalledWith('/api/troubleshooting/projects/reorder', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ key: 'critical', with_key: 'high' })
		});
	});

	test('deletes a project with an encoded key', async () => {
		const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
		vi.stubGlobal('fetch', fetchMock);

		await deleteTroubleshootingProject('Urgent/Now');
		expect(fetchMock).toHaveBeenCalledWith('/api/troubleshooting/projects/Urgent%2FNow', {
			method: 'DELETE'
		});
	});
});
