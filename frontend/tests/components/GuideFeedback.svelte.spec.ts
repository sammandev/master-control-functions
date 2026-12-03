import { page } from 'vitest/browser';
import { afterEach, describe, expect, it } from 'vitest';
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
	localStorage.clear();
});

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
});
