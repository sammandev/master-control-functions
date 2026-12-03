import { page } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import GuideFeedback from '../../src/lib/components/docs/GuideFeedback.svelte';
import type { TroubleshootingGuideDetail } from '../../src/lib/troubleshooting.ts';

function guide(overrides: Partial<TroubleshootingGuideDetail> = {}): TroubleshootingGuideDetail {
	return {
		id: 7,
		title: 'RX timeout',
		description: 'Diagnose receive verification timeouts.',
		category: 'connection',
		project_keys: ['alpha'],
		device_name: 'WIFI_TEST',
		function_name: 'RX_VERIFY_PER',
		symptom: 'RX check times out.',
		root_cause: 'Prompt mismatch.',
		final_solution: 'Aligned the RD_SETTING prompt with the DUT shell.',
		test_log_normal: '',
		test_log_debug: '',
		notes: '',
		steps: [],
		created_at: '2026-11-19T08:00:00Z',
		updated_at: '2026-11-24T09:30:00Z',
		...overrides
	};
}

afterEach(() => {
	localStorage.removeItem('mcf.troubleshooting.feedback.v1.7');
	localStorage.removeItem('mcf.troubleshooting.feedback.v1.8');
	vi.unstubAllGlobals();
});

function deferred<T>() {
	let resolve!: (value: T) => void;
	let reject!: (reason?: unknown) => void;
	const promise = new Promise<T>((resolvePromise, rejectPromise) => {
		resolve = resolvePromise;
		reject = rejectPromise;
	});
	return { promise, resolve, reject };
}

describe('GuideFeedback', () => {
	it('tracks counts and stored votes when the guide prop changes', async () => {
		localStorage.setItem('mcf.troubleshooting.feedback.v1.8', 'false');
		const view = await render(GuideFeedback, {
			guide: guide({ feedback: { helpful_count: 2, not_helpful_count: 1 } })
		});

		await expect.element(page.getByText('2 helpful')).toBeVisible();
		await view.rerender({
			guide: guide({
				id: 8,
				feedback: { helpful_count: 5, not_helpful_count: 4 }
			})
		});

		await expect.element(page.getByText('5 helpful')).toBeVisible();
		await expect.element(page.getByLabelText('Feedback note (optional)')).toBeVisible();
	});
	it('stores the submitted vote when the selection changes while posting', async () => {
		const pending = deferred<Response>();
		const fetchMock = vi.fn(async () => pending.promise);
		vi.stubGlobal('fetch', fetchMock);
		await render(GuideFeedback, {
			guide: guide({ feedback: { helpful_count: 2, not_helpful_count: 1 } })
		});

		await page.getByRole('button', { name: 'Yes' }).click();
		await page.getByRole('button', { name: 'Submit feedback' }).click();
		await expect.poll(() => fetchMock.mock.calls.length).toBe(1);
		await page.getByRole('button', { name: 'No' }).click();
		pending.resolve(Response.json({ helpful_count: 3, not_helpful_count: 1 }));

		await expect.poll(() => localStorage.getItem('mcf.troubleshooting.feedback.v1.7')).toBe('true');
	});

	it('ignores a stale feedback response after a newer submission', async () => {
		const first = deferred<Response>();
		const second = deferred<Response>();
		const pending = [first, second];
		let call = 0;
		const fetchMock = vi.fn(async () => pending[call++].promise);
		vi.stubGlobal('fetch', fetchMock);
		await render(GuideFeedback, {
			guide: guide({ feedback: { helpful_count: 2, not_helpful_count: 1 } })
		});

		await page.getByRole('button', { name: 'Yes' }).click();
		await page.getByRole('button', { name: 'Submit feedback' }).click();
		await expect.poll(() => fetchMock.mock.calls.length).toBe(1);
		await page.getByRole('button', { name: 'No' }).click();
		await page.getByRole('button', { name: 'Submit feedback' }).click();
		await expect.poll(() => fetchMock.mock.calls.length).toBe(2);

		second.resolve(Response.json({ helpful_count: 2, not_helpful_count: 4 }));
		await expect.element(page.getByText('4 not helpful')).toBeVisible();
		first.resolve(Response.json({ helpful_count: 9, not_helpful_count: 1 }));
		await new Promise((resolve) => setTimeout(resolve, 0));

		await expect.element(page.getByText('4 not helpful')).toBeVisible();
		await expect.element(page.getByText('9 helpful')).not.toBeInTheDocument();
		expect(localStorage.getItem('mcf.troubleshooting.feedback.v1.7')).toBe('false');
	});
});
