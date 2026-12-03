import { page, userEvent } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import TroubleshootingDialog from '../../src/lib/components/TroubleshootingDialog.svelte';
import { failureToGuideDraft } from '../../src/lib/test-log-draft';
import type { LogFailure } from '../../src/lib/test-log-parse';
import type { TroubleshootingGuideDetail } from '../../src/lib/troubleshooting';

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
			{
				device_name: 'WIFI_TEST',
				source: 'DLL',
				functions: 0,
				parameters: 0,
				criteria: 0,
				examples: 0
			}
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
			'Title *',
			'Problem Description *',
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
			'guide-final-solution',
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

	it('renders a live warning for an uncatalogued INI row function', async () => {
		const fetchMock = vi.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(
			async (input) => {
				if (String(input) === '/api/devices') {
					return Response.json({
						items: [
							{
								device_name: 'WIFI_TEST',
								source: 'DLL',
								functions: 1,
								parameters: 0,
								criteria: 0,
								examples: 0
							}
						],
						total: 1
					});
				}
				if (String(input).startsWith('/api/functions?')) {
					return Response.json({
						items: [
							{
								id: 1,
								source: 'DLL',
								interface: 'WIFI_TEST',
								name: 'TX_MULTI_VERIFICATION',
								description: '',
								convention: null,
								category: '',
								execution_role: '',
								execution_phase: '',
								created_at: '',
								updated_at: ''
							}
						],
						total: 1,
						page: 1,
						page_size: 500
					});
				}
				return Response.json({ items: [], total: 0, page: 1, page_size: 500 });
			}
		);
		vi.stubGlobal('fetch', fetchMock);
		await renderDialog();

		await page
			.getByRole('textbox', { name: /Script Line/ })
			.fill('DLLWIFI_TEST|TX_TYPO|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL');

		await expect
			.element(page.getByText("Line 1: 'TX_TYPO' is not catalogued on WIFI_TEST"))
			.toBeVisible();
		expect(fetchMock.mock.calls.some(([input]) => String(input) === '/api/devices')).toBe(true);
		expect(
			fetchMock.mock.calls.some(
				([input]) =>
					String(input).startsWith('/api/functions?') &&
					String(input).includes('interface=WIFI_TEST')
			)
		).toBe(true);
	});

	it('drops empty list items in prose but preserves the script snippet exactly', async () => {
		const fetchMock = vi.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(
			async () => Response.json({ id: 1 })
		);
		vi.stubGlobal('fetch', fetchMock);
		await renderDialog();
		await page.getByRole('textbox', { name: /^Title/ }).fill('Title');
		await page
			.getByRole('textbox', { name: /Problem Description/ })
			.fill('Concise operator summary');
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
			.getByRole('textbox', { name: /Possible Causes/ })
			.fill('- Check configuration\n- ');
		await page
			.getByRole('textbox', { name: /Final Solution/ })
			.fill('- Correct the tolerance\n- ');
		await page.getByRole('textbox', { name: /Detailed Instruction/ }).fill('Retry\n1.');
		await page
			.getByRole('textbox', { name: /Expected Verification Result/ })
			.fill('Confirm the result\n-');
		const snippet = '    RUN\n- ';
		await page.getByRole('textbox', { name: /Script Line/ }).fill(snippet);
		await page.getByRole('button', { name: 'Create Guide' }).click();
		await expect
			.poll(
				() =>
					fetchMock.mock.calls.filter(
						([input, init]) => String(input) === '/api/troubleshooting' && init?.method === 'POST'
					).length
			)
			.toBe(1);
		const saveCall = fetchMock.mock.calls.find(
			([input, init]) => String(input) === '/api/troubleshooting' && init?.method === 'POST'
		);
		expect(JSON.parse(String(saveCall?.[1]?.body))).toMatchObject({
			project_keys: ['critical'],
			description: 'Concise operator summary',
			test_log_normal: 'Normal log',
			test_log_debug: 'Debug log',
			notes: 'Notes',
			symptom: '1. Inspect logs',
			root_cause: '- Check configuration',
			final_solution: '- Correct the tolerance',
			steps: [{ instruction: 'Retry', verification: 'Confirm the result', script_snippet: snippet }]
		});
	});

	it('inserts only newlines after list-like script lines and saves the snippet as typed', async () => {
		const fetchMock = vi.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(
			async () => Response.json({ id: 1 })
		);
		vi.stubGlobal('fetch', fetchMock);
		await renderDialog();
		await page.getByRole('textbox', { name: /^Title/ }).fill('Title');
		await page.getByRole('textbox', { name: /Problem Description/ }).fill('Description');
		await page.getByRole('textbox', { name: /Observed Symptom/ }).fill('Symptom');
		await page.getByRole('textbox', { name: /Final Solution/ }).fill('Solution');
		await page.getByRole('textbox', { name: /Action Headline/ }).fill('Action');
		await page.getByRole('textbox', { name: /Detailed Instruction/ }).fill('Instruction');

		const script = page.getByRole('textbox', { name: /Script Line/ });
		await script.fill('    - foo');
		await userEvent.keyboard('{End}{Enter}1. x{Enter}');
		const snippet = '    - foo\n1. x\n';
		await expect.element(script).toHaveValue(snippet);

		await page.getByRole('button', { name: 'Create Guide' }).click();
		await expect
			.poll(
				() =>
					fetchMock.mock.calls.filter(
						([input, init]) => String(input) === '/api/troubleshooting' && init?.method === 'POST'
					).length
			)
			.toBe(1);
		const saveCall = fetchMock.mock.calls.find(
			([input, init]) => String(input) === '/api/troubleshooting' && init?.method === 'POST'
		);
		expect(JSON.parse(String(saveCall?.[1]?.body))).toMatchObject({
			steps: [{ script_snippet: snippet }]
		});
	});

	it('renders structured field errors and wires every invalid control to an exact error id', async () => {
		const fetchMock = vi.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(
			async () =>
				new Response(
					JSON.stringify({
						error: 'validation failed',
						fields: {
							title: 'Title server error',
							description: 'Description server error',
							category: 'Category server error',
							project_keys: 'Project server error',
							device_name: 'Device server error',
							symptom: 'Symptom server error',
							final_solution: 'Final solution server error',
							'steps.0.title': 'Step title server error',
							'steps.0.instruction': 'Instruction server error'
						}
					}),
					{ status: 422, headers: { 'content-type': 'application/json' } }
				)
		);
		vi.stubGlobal('fetch', fetchMock);
		await renderDialog();

		await page.getByRole('textbox', { name: /^Title/ }).fill('Valid title');
		await page.getByRole('textbox', { name: /Problem Description/ }).fill('Valid description');
		await page.getByRole('textbox', { name: /Observed Symptom/ }).fill('Valid symptom');
		await page.getByRole('textbox', { name: /Final Solution/ }).fill('Valid solution');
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
		await expect
			.poll(
				() =>
					fetchMock.mock.calls.filter(
						([input, init]) => String(input) === '/api/troubleshooting' && init?.method === 'POST'
					).length
			)
			.toBe(1);

		const expectations = [
			[page.getByRole('textbox', { name: /^Title/ }), 'guide-title-error'],
			[page.getByRole('textbox', { name: /Problem Description/ }), 'guide-description-error'],
			[page.getByRole('button', { name: /^Category:/ }), 'guide-category-error'],
			[page.getByRole('button', { name: /^Projects:/ }), 'guide-projects-error'],
			[page.getByRole('button', { name: /^Device \/ Interface Scope:/ }), 'guide-device-error'],
			[page.getByRole('textbox', { name: /Observed Symptom/ }), 'guide-symptom-error'],
			[page.getByRole('textbox', { name: /Final Solution/ }), 'guide-final-solution-error'],
			[page.getByRole('textbox', { name: /Action Headline/ }), 'step-title-error-0'],
			[page.getByRole('textbox', { name: /Detailed Instruction/ }), 'step-instruction-error-0']
		] as const;

		for (const [control, errorId] of expectations) {
			await expect.element(control).toHaveAttribute('aria-invalid', 'true');
			await expect.element(control).toHaveAttribute('aria-describedby', errorId);
			expect(document.getElementById(errorId)).not.toBeNull();
		}
	});

	const logFailure: LogFailure = {
		section: 'TX_2G',
		label: 'TX_VERIFY',
		device: 'DLLWIFI_TEST',
		functionName: 'TX_MULTI_VERIFICATION',
		params: 'ANT=1 FREQ=2437',
		criteria: 'POWER=-1.5~1.5',
		errcode: 'E00WF000012',
		row: 'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1 FREQ=2437|POWER=-1.5~1.5|120000|NEXT|FAIL|E00WF000012',
		message: 'POWER out of spec',
		timestamp: '11/25_05:40:14.0754',
		excerpt: 'Message : POWER out of spec\nTotal RunTime: 1.5000 sec\nResult  : FAIL'
	};

	async function renderDraftDialog(mode: 'create' | 'alternate') {
		const fetchMock = vi.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(
			async () => Response.json({ items: [], total: 0 })
		);
		vi.stubGlobal('fetch', fetchMock);
		const draft = failureToGuideDraft(logFailure) as TroubleshootingGuideDetail;
		await render(TroubleshootingDialog, {
			open: true,
			mode,
			initialGuide: draft,
			categories,
			projects,
			deviceSummaries: [
				{
					device_name: 'WIFI_TEST',
					source: 'DLL',
					functions: 0,
					parameters: 0,
					criteria: 0,
					examples: 0
				}
			],
			onOpenChange: vi.fn(),
			onSaved: vi.fn(),
			onRegistryChanged: vi.fn()
		});
	}

	it('prefills create mode from a test-log draft', async () => {
		await renderDraftDialog('create');
		await expect
			.element(page.getByRole('textbox', { name: /^Title/ }))
			.toHaveValue('TX_MULTI_VERIFICATION Failure in TX_2G');
		await expect
			.element(page.getByRole('textbox', { name: /Problem Description/ }))
			.toHaveValue('POWER out of spec');
		await expect
			.element(page.getByRole('textbox', { name: /Observed Symptom/ }))
			.toHaveValue('POWER out of spec');
		await expect
			.element(page.getByRole('textbox', { name: 'Debug Log' }))
			.toHaveValue('Message : POWER out of spec\nTotal RunTime: 1.5000 sec\nResult  : FAIL');
		await expect
			.element(page.getByRole('button', { name: 'Device / Interface Scope: WIFI_TEST' }))
			.toBeVisible();
		await expect
			.element(page.getByRole('textbox', { name: /Action Headline/ }))
			.toHaveValue('Reproduce the failure');
		await expect
			.element(page.getByRole('textbox', { name: /Script Line/ }))
			.toHaveValue(
				'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1 FREQ=2437|POWER=-1.5~1.5|120000|NEXT|FAIL'
			);
		// The draft leaves the authoring fields blank for the human.
		await expect.element(page.getByRole('textbox', { name: /Possible Causes/ })).toHaveValue('');
		await expect.element(page.getByRole('textbox', { name: /Final Solution/ })).toHaveValue('');
		await expect
			.element(page.getByRole('textbox', { name: /Detailed Instruction/ }))
			.toHaveValue('');
	});

	it('keeps alternate mode prose fields blank even with an initialGuide', async () => {
		await renderDraftDialog('alternate');
		await expect.element(page.getByRole('textbox', { name: /^Title/ })).toHaveValue('');
		await expect.element(page.getByRole('textbox', { name: /Observed Symptom/ })).toHaveValue('');
		await expect.element(page.getByRole('textbox', { name: 'Debug Log' })).toHaveValue('');
		await expect.element(page.getByRole('textbox', { name: /Action Headline/ })).toHaveValue('');
		// Ungated context fields still prefill in alternate mode.
		await expect
			.element(page.getByRole('button', { name: 'Device / Interface Scope: WIFI_TEST' }))
			.toBeVisible();
	});

	it('blocks saving when the problem description or final solution is blank', async () => {
		const fetchMock = vi.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(
			async () => Response.json({ id: 1 })
		);
		vi.stubGlobal('fetch', fetchMock);
		await renderDialog();
		await page.getByRole('textbox', { name: /^Title/ }).fill('Title');
		// Whitespace slips past native required validation but must fail client validation.
		await page.getByRole('textbox', { name: /Problem Description/ }).fill('  ');
		await page.getByRole('textbox', { name: /Observed Symptom/ }).fill('Symptom');
		await page.getByRole('textbox', { name: /Final Solution/ }).fill('  ');
		await page.getByRole('textbox', { name: /Action Headline/ }).fill('Action');
		await page.getByRole('textbox', { name: /Detailed Instruction/ }).fill('Instruction');

		await page.getByRole('button', { name: 'Create Guide' }).click();

		expect(
			fetchMock.mock.calls.some(
				([input, init]) => String(input) === '/api/troubleshooting' && init?.method === 'POST'
			)
		).toBe(false);
		await expect
			.element(page.getByText('Problem description is required'))
			.toBeVisible();
		await expect.element(page.getByText('Final solution is required')).toBeVisible();
	});
});
