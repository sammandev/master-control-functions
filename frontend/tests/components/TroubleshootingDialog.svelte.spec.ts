import { page, userEvent } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import TroubleshootingDialog from '../../src/lib/components/TroubleshootingDialog.svelte';

const categories = [
	{
		key: 'connection',
		label: 'Connection',
		description: '',
		sort_order: 1,
		built_in: true,
		guide_count: 1
	}
];
const projects = [
	{
		key: 'critical',
		label: 'Critical',
		description: '',
		sort_order: 1,
		built_in: true,
		guide_count: 1,
		tone: 'destructive'
	}
];

async function renderDialog() {
	await render(TroubleshootingDialog, {
		open: true,
		mode: 'create',
		initialGuide: null,
		categories,
		projects,
		deviceSummaries: [
			{ device_name: 'WIFI_TEST', functions: 0, parameters: 0, criteria: 0, examples: 0 }
		],
		onOpenChange: vi.fn(),
		onSaved: vi.fn(),
		onRegistryChanged: vi.fn()
	});
}

afterEach(() => vi.unstubAllGlobals());

describe('TroubleshootingDialog accessibility', () => {
	it('orders problem context fields for rapid triage', async () => {
		await renderDialog();
		expect(document.querySelectorAll('button[aria-label="Bulleted list"]')).toHaveLength(0);
		expect(document.querySelectorAll('button[aria-label="Numbered list"]')).toHaveLength(0);
		const section = document.querySelector('.form-section');
		const labels = Array.from(section?.querySelectorAll('label') ?? []).map((label) =>
			label.textContent?.replace(/\s+/g, ' ').trim()
		);
		expect(labels).toEqual([
			'Solution / Manifestation Title *',
			'Description',
			'Device / Interface Scope',
			'Related Function Name',
			'Testing Stage / Category',
			'Projects'
		]);
	});

	it('uses write-only rich prose fields without Write/Preview tabs', async () => {
		await renderDialog();
		for (const id of [
			'guide-symptom',
			'guide-root-cause',
			'guide-notes',
			'step-instruction-0',
			'step-verification-0'
		]) {
			const editor = document.getElementById(id)?.closest('.structured-text-editor');
			expect(editor?.querySelector('[role="tab"][aria-label="Write"]')).toBeNull();
			expect(editor?.querySelector('[role="tab"][aria-label="Preview"]')).toBeNull();
		}
		const source = '**Power loss** causes retries\n\n```sh\necho ok\n```';
		const symptom = page.getByRole('textbox', { name: /Observed Symptom/ });
		await symptom.fill(source);
		await expect.element(symptom).toHaveValue(source);
	});

	it('selects multiple projects from a searchable dropdown and creates missing projects inline', async () => {
		const fetchMock = vi.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(
			async (input, init) => {
				if (String(input) === '/api/troubleshooting/projects' && init?.method === 'POST') {
					return Response.json({
						key: 'new-project',
						label: 'New Project',
						description: '',
						sort_order: 2,
						built_in: false,
						guide_count: 0
					});
				}
				return Response.json({ id: 1 });
			}
		);
		vi.stubGlobal('fetch', fetchMock);
		await renderDialog();

		await page.getByRole('button', { name: /^Projects:/ }).click();
		await page.getByRole('option', { name: 'Critical' }).click();
		await page.getByRole('textbox', { name: 'Search projects' }).fill('New Project');
		await page.getByRole('button', { name: /Create.*New Project/ }).click();
		await expect.poll(() =>
			fetchMock.mock.calls.some(([input, init]) =>
				String(input) === '/api/troubleshooting/projects' && init?.method === 'POST'
			)
		).toBe(true);
		await expect
			.element(page.getByRole('button', { name: /^Projects:/ }))
			.toHaveTextContent('Critical, New Project');
	});

	it('drops empty list items in prose but preserves the script snippet exactly', async () => {
		const fetchMock = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () =>
			Response.json({ id: 1 })
		);
		vi.stubGlobal('fetch', fetchMock);
		await renderDialog();
		await page.getByRole('textbox', { name: /Solution \/ Manifestation Title/ }).fill('Title');
		await page.getByRole('textbox', { name: 'Description' }).fill('Concise operator summary');
		await page.getByRole('textbox', { name: /Action Headline/ }).fill('Action');
		await page.getByRole('button', { name: /^Projects:/ }).click();
		await page.getByRole('option', { name: 'Critical' }).click();
		await page.getByRole('button', { name: /^Projects:/ }).click();
		await page.getByRole('textbox', { name: 'Normal Log' }).fill('Normal log');
		await page.getByRole('textbox', { name: 'Debug Log' }).fill('Debug log');
		await page.getByRole('textbox', { name: 'Notes' }).fill('Notes');
		const symptom = page.getByRole('textbox', { name: /Observed Symptom/ });
		await symptom.click();
		await userEvent.keyboard('1. Inspect logs{Enter}');
		await expect.element(symptom).toHaveValue('1. Inspect logs\n2. ');
		await page
			.getByRole('textbox', { name: /Root Cause Explanation/ })
			.fill('- Check configuration\n- ');
		await page.getByRole('textbox', { name: /Detailed Instruction/ }).fill('Retry\n1.');
		await page
			.getByRole('textbox', { name: /Expected Verification Result/ })
			.fill('Confirm the result\n-');
		const snippet = '    RUN\n- ';
		await page.getByRole('textbox', { name: /Script Line/ }).fill(snippet);
		await page.getByRole('button', { name: 'Create Guide' }).click();
		await expect.poll(() => fetchMock.mock.calls.length).toBe(1);
		expect(JSON.parse(String(fetchMock.mock.calls[0][1].body))).toMatchObject({
			project_keys: ['critical'],
			description: 'Concise operator summary',
			test_log_normal: 'Normal log',
			test_log_debug: 'Debug log',
			notes: 'Notes',
			symptom: '1. Inspect logs',
			root_cause: '- Check configuration',
			steps: [{ instruction: 'Retry', verification: 'Confirm the result', script_snippet: snippet }]
		});
	});

	it('inserts only newlines after list-like script lines and saves the snippet as typed', async () => {
		const fetchMock = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () =>
			Response.json({ id: 1 })
		);
		vi.stubGlobal('fetch', fetchMock);
		await renderDialog();
		await page.getByRole('textbox', { name: /Solution \/ Manifestation Title/ }).fill('Title');
		await page.getByRole('textbox', { name: /Observed Symptom/ }).fill('Symptom');
		await page.getByRole('textbox', { name: /Action Headline/ }).fill('Action');
		await page.getByRole('textbox', { name: /Detailed Instruction/ }).fill('Instruction');

		const script = page.getByRole('textbox', { name: /Script Line/ });
		await script.fill('    - foo');
		await userEvent.keyboard('{End}{Enter}1. x{Enter}');
		const snippet = '    - foo\n1. x\n';
		await expect.element(script).toHaveValue(snippet);

		await page.getByRole('button', { name: 'Create Guide' }).click();
		await expect.poll(() => fetchMock.mock.calls.length).toBe(1);
		expect(JSON.parse(String(fetchMock.mock.calls[0][1].body))).toMatchObject({
			steps: [{ script_snippet: snippet }]
		});
	});

	it('renders structured field errors and wires every invalid control to an exact error id', async () => {
		const fetchMock = vi.fn(
			async () =>
				new Response(
					JSON.stringify({
						error: 'validation failed',
						fields: {
							title: 'Title server error',
							category: 'Category server error',
							project_keys: 'Project server error',
							device_name: 'Device server error',
							symptom: 'Symptom server error',
							'steps.0.title': 'Step title server error',
							'steps.0.instruction': 'Instruction server error'
						}
					}),
					{ status: 422, headers: { 'content-type': 'application/json' } }
				)
		);
		vi.stubGlobal('fetch', fetchMock);
		await renderDialog();

		await page
			.getByRole('textbox', { name: /Solution \/ Manifestation Title/ })
			.fill('Valid title');
		await page.getByRole('textbox', { name: /Observed Symptom/ }).fill('Valid symptom');
		await page.getByRole('textbox', { name: /Action Headline/ }).fill('Valid step');
		await page.getByRole('textbox', { name: /Detailed Instruction/ }).fill('Valid instruction');
		const invalidControls = Array.from(
			document.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>(':invalid')
		).map((control) => control.id || control.name || control.outerHTML.slice(0, 80));
		expect(invalidControls).toEqual([]);
		const submitButton = Array.from(document.querySelectorAll('button')).find(
			(button) => button.textContent?.trim() === 'Create Guide'
		);
		expect(submitButton?.type).toBe('submit');
		submitButton?.form?.requestSubmit(submitButton);
		await expect.poll(() => fetchMock.mock.calls.length).toBe(1);

		const expectations = [
			[page.getByRole('textbox', { name: /Solution \/ Manifestation Title/ }), 'guide-title-error'],
			[page.getByRole('button', { name: /^Category:/ }), 'guide-category-error'],
			[page.getByRole('button', { name: /^Projects:/ }), 'guide-projects-error'],
			[page.getByRole('button', { name: /^Device \/ Interface Scope:/ }), 'guide-device-error'],
			[page.getByRole('textbox', { name: /Observed Symptom/ }), 'guide-symptom-error'],
			[page.getByRole('textbox', { name: /Action Headline/ }), 'step-title-error-0'],
			[page.getByRole('textbox', { name: /Detailed Instruction/ }), 'step-instruction-error-0']
		] as const;

		for (const [control, errorId] of expectations) {
			await expect.element(control).toHaveAttribute('aria-invalid', 'true');
			await expect.element(control).toHaveAttribute('aria-describedby', errorId);
			expect(document.getElementById(errorId)).not.toBeNull();
		}
	});
});
