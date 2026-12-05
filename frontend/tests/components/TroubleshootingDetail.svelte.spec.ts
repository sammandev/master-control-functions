import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import TroubleshootingDetail from '../../src/lib/components/TroubleshootingDetail.svelte';
import type {
	TroubleshootingGuideDetail,
	TroubleshootingGuideListItem
} from '../../src/lib/troubleshooting.ts';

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
		test_log_normal: 'Normal log',
		test_log_debug: 'Debug log',
		notes: 'Check the fixture.',
		steps: [
			{
				id: 1,
				position: 1,
				title: 'Inspect',
				instruction: 'Inspect the prompt.',
				script_snippet: '',
				verification: ''
			}
		],
		created_at: '2026-11-19T08:00:00Z',
		updated_at: '2026-11-24T09:30:00Z',
		...overrides
	};
}

const alternateGuide: TroubleshootingGuideListItem = {
	id: 8,
	title: 'Alternate network cause',
	description: 'Check network retries before changing calibration.',
	category: 'connection',
	project_keys: ['alpha'],
	device_name: 'WIFI_TEST',
	function_name: 'RX_VERIFY_PER',
	symptom: 'The alternate receive path times out.',
	root_cause: 'The retry window is too short.',
	final_solution: 'Extended the retry window to 20 ms.',
	test_log_normal: '',
	test_log_debug: '',
	notes: '',
	step_count: 2,
	related_count: 1,
	created_at: '2026-11-20T08:00:00Z',
	updated_at: '2026-11-25T09:30:00Z'
};

function renderDetail(
	value: TroubleshootingGuideDetail,
	relatedGuides: TroubleshootingGuideListItem[] = [],
	onSelectGuide: (id: number) => void = vi.fn()
) {
	render(TroubleshootingDetail, {
		guide: value,
		relatedGuides,
		onSelectGuide,
		onAddAlternate: vi.fn(),
		onEdit: vi.fn(),
		onExport: vi.fn(),
		onDelete: vi.fn()
	});
	return onSelectGuide;
}

describe('TroubleshootingDetail', () => {
	it('renders the current guide details and resolution steps', async () => {
		renderDetail(guide());

		await expect.element(page.getByRole('heading', { name: 'RX timeout' })).toBeVisible();
		await expect.element(page.getByText('RX check times out.')).toBeVisible();
		await expect
			.element(page.getByRole('heading', { name: 'Possible Cause / Hypothesis' }))
			.toBeVisible();
		await expect.element(page.getByText('Prompt mismatch.')).toBeVisible();
		await expect
			.element(page.getByRole('heading', { name: 'Final Solution', exact: true }))
			.not.toBeInTheDocument();
		await expect.element(page.getByText('Inspect the prompt.')).toBeVisible();
	});

	it('shows all selected devices and functions in the scope', async () => {
		renderDetail(
			guide({
				scope_tags: {
					device_names: ['WIFI_TEST', 'BT_TEST'],
					function_names: ['RX_VERIFY_PER', 'CHECK_RSSI'],
					category_keys: ['measurement']
				}
			})
		);
		await expect
			.element(page.getByLabelText('Guide scope'))
			.toHaveTextContent('WIFI_TEST, BT_TEST / RX_VERIFY_PER, CHECK_RSSI');
	});

	it('renders markdown in guide fields while preserving script snippets exactly', async () => {
		renderDetail(
			guide({
				symptom: '> [!WARNING]\n> **Power loss** causes retries\n\n- Check cable',
				root_cause: 'Use `INI` quoting.',
				steps: [
					{
						id: 1,
						position: 1,
						title: 'Inspect',
						instruction: 'Run **carefully**.',
						script_snippet: 'LINE 1\n  INDENTED\n\nEND',
						verification: 'Prompt **returns**'
					}
				]
			})
		);

		await expect.element(page.getByText('Power loss')).toBeVisible();
		await expect.element(page.getByText('WARNING')).toBeVisible();
		await expect.element(page.getByText('Check cable')).toBeVisible();
		await expect.element(page.getByText('carefully')).toBeVisible();
		await expect.element(page.getByText('returns')).toBeVisible();
		expect(document.querySelector('.step-card pre')?.textContent).toBe('LINE 1\n  INDENTED\n\nEND');
	});

	it('uses one copy-page control with markdown actions in its dropdown', async () => {
		const fetchMock = vi.fn<(input: RequestInfo | URL) => Promise<Response>>(
			async () => new Response('# RX timeout\n', { status: 200 })
		);
		vi.stubGlobal('fetch', fetchMock);
		const openMock = vi.fn();
		vi.stubGlobal('open', openMock);
		renderDetail(guide());

		await expect.element(page.getByRole('button', { name: 'Copy as Markdown' })).toBeVisible();
		await expect.element(page.getByRole('button', { name: 'Copy page options' })).toBeVisible();
		expect(page.getByRole('button', { name: 'Copy Markdown' }).elements()).toHaveLength(0);
		expect(page.getByRole('button', { name: 'Copy link' }).elements()).toHaveLength(0);
		expect(page.getByRole('button', { name: 'Copy AI Context' }).elements()).toHaveLength(0);

		await page.getByRole('button', { name: 'Copy as Markdown' }).click();
		await expect.poll(() => fetchMock.mock.calls.length).toBe(1);
		expect(String(fetchMock.mock.calls[0][0])).toBe('/api/troubleshooting/7/markdown');

		await page.getByRole('button', { name: 'Copy page options' }).click();
		await expect.element(page.getByRole('menuitem', { name: 'Copy page' })).toBeVisible();
		expect(page.getByRole('menuitem').elements()).toHaveLength(2);
		await page.getByRole('menuitem', { name: 'View as Markdown' }).click();
		expect(openMock).toHaveBeenCalledWith('/api/troubleshooting/7/markdown', '_blank', 'noopener');
	});

	it('keeps document metadata compact and free of badge pills', async () => {
		renderDetail(guide());
		await expect
			.element(page.getByLabelText('Guide scope'))
			.toHaveTextContent('WIFI_TEST / RX_VERIFY_PER');
		expect(document.querySelector('.badge-row')).toBeNull();
		expect(document.querySelector('.document-metadata')).toBeNull();
	});

	it('shows freshness metadata', async () => {
		renderDetail(guide());
		await expect.element(page.getByText('Last updated')).toBeVisible();
	});

	it('selects an alternate guide', async () => {
		const onSelectGuide = vi.fn();
		renderDetail(guide(), [alternateGuide], onSelectGuide);

		await page.getByRole('button', { name: /Alternate network cause/ }).click();
		expect(onSelectGuide).toHaveBeenCalledWith(8);
	});

	it('omits the function separator for unassigned alternate guides', async () => {
		renderDetail(guide(), [{ ...alternateGuide, function_name: '' }]);

		const alternatives = page.getByRole('region', { name: 'Alternative Solutions' });
		await expect.element(alternatives).toMatchTextContent('2 steps');
		await expect.element(alternatives).not.toMatchTextContent('· 2 steps');
	});

	it('presents test logs in a copyable reference card like step scripts', async () => {
		renderDetail(guide());

		const region = page.getByRole('region', { name: 'Test Log Indication' }).element();
		expect(region.querySelector('.log-reference-card')).not.toBeNull();
		expect(region.querySelector('.log-segmented-control')).not.toBeNull();
		expect(region.querySelector('pre')?.className).toContain('font-mono');
		expect(region.querySelector('pre')?.className).toContain('overflow-x-auto');
		expect(region.querySelector('pre')?.className).toContain('whitespace-pre');
		await expect.element(page.getByRole('button', { name: 'Copy' })).toBeVisible();
	});

	it('keeps long log lines scrolling inside the card on narrow layouts', async () => {
		renderDetail(guide({ test_log_normal: ` ${'x'.repeat(900)}`, test_log_debug: '' }));

		const article = document.querySelector('article');
		expect(article).not.toBeNull();
		article!.style.width = '320px';
		const card = document.querySelector('.log-reference-card');
		const output = card?.querySelector('pre');
		expect(card).not.toBeNull();
		expect(output).not.toBeNull();
		await expect.poll(() => card!.getBoundingClientRect().width).toBeLessThanOrEqual(320);
		expect(output!.scrollWidth).toBeGreaterThan(output!.clientWidth);
	});

	it('shows the debug log when no normal log is recorded', async () => {
		renderDetail(guide({ test_log_normal: '', test_log_debug: 'Debug detail' }));
		await expect.element(page.getByRole('radio', { name: 'Debug Log' })).toBeChecked();
		await expect
			.element(page.getByRole('region', { name: 'Test Log Indication' }))
			.toMatchTextContent('Debug detail');
		await expect.element(page.getByText('Check the fixture.')).toBeVisible();
	});
});
