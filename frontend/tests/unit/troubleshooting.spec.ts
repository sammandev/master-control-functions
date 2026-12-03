import { expect, test } from 'vitest';
import { createLatestRequestGuard } from '../../src/lib/request-guard';
import {
	categoryLabel,
	findRelatedGuides,
	formatTroubleshootingAiContext,
	moveDraftStep,
	validateTroubleshootingDraftSteps,
	type TroubleshootingGuideDetail,
	type TroubleshootingGuideListItem
} from '../../src/lib/troubleshooting';
import type { TroubleshootingCategory } from '../../src/lib/troubleshooting-registry';

const baseGuide: TroubleshootingGuideDetail = {
	id: 4,
	title: 'TX_MULTI_VERIFICATION Power Out of Spec Due to Tolerance vs Absolute Bounds',
	description: 'Resolve tolerance-versus-absolute POWER criterion failures.',
	category: 'measurement',
	project_keys: ['alpha'],
	device_name: 'WIFI_TEST',
	function_name: 'TX_MULTI_VERIFICATION',
	function_source: 'DLL',
	symptom: 'TX power fails criteria check immediately even though measured dBm is near target.',
	root_cause: 'POWER criterion was entered as absolute bounds instead of relative tolerance.',
	final_solution: 'Corrected POWER criterion to relative tolerance -1.5~1.5 dB.',
	test_log_normal: 'ERRCODE:104',
	test_log_debug: '',
	notes: '',
	steps: [
		{
			id: 10,
			position: 1,
			title: 'Check TX_TARGET_POWER and POWER criterion',
			instruction: 'Verify POWER in TEST_SPEC.ini uses relative dB delta (e.g. -1.5~1.5).',
			script_snippet:
				'DLL:WIFI_TEST,TX_MULTI_VERIFICATION,ANT=1 TX_TARGET_POWER=17,POWER=-1.5~1.5,10000,NEXT,FAIL',
			verification: 'Pass window evaluates to 15.5 dBm .. 18.5 dBm.'
		}
	],
	created_at: '2026-11-19T00:00:00Z',
	updated_at: '2026-11-19T00:00:00Z'
};

const catalogItems: TroubleshootingGuideListItem[] = [
	{
		...baseGuide,
		step_count: 1,
		related_count: 2
	},
	{
		id: 5,
		title: 'TX_MULTI_VERIFICATION Power Low Across All Channels Due to RF Path Loss Table',
		description: 'Correct station RF path-loss compensation.',
		category: 'measurement',
		project_keys: ['alpha'],
		device_name: 'WIFI_TEST',
		function_name: 'TX_MULTI_VERIFICATION',
		symptom: 'Measured TX power is 4 dB lower across all frequencies on a station.',
		root_cause: 'Station RF cable loss compensation table is stale.',
		final_solution: 'Re-measured the station RF path loss and refreshed the compensation table.',
		test_log_normal: '',
		test_log_debug: '',
		notes: '',
		step_count: 2,
		related_count: 2,
		created_at: '2026-11-19T00:00:00Z',
		updated_at: '2026-11-19T00:00:00Z'
	},
	{
		id: 8,
		title: 'TX_MULTI_VERIFICATION EVM Degrades at High Target Power',
		description: 'Address PA compression at high power.',
		category: 'measurement',
		project_keys: [],
		device_name: 'WIFI_TEST',
		function_name: 'TX_MULTI_VERIFICATION',
		symptom: 'EVM fails on MCS11 while power passes.',
		root_cause: 'PA compression at high target power.',
		final_solution: 'Lowered TX_TARGET_POWER to keep the PA in its linear region.',
		test_log_normal: '',
		test_log_debug: '',
		notes: '',
		step_count: 1,
		related_count: 2,
		created_at: '2026-11-19T00:00:00Z',
		updated_at: '2026-11-19T00:00:00Z'
	},
	{
		id: 1,
		title: 'SSH Prompt Timeout Due to RD_SETTING Prompt Mismatch',
		description: 'Align RD_SETTING prompt text with the DUT shell.',
		category: 'connection',
		project_keys: [],
		device_name: 'SSH',
		function_name: 'SENDSTR_AND_WAITSTR',
		symptom: 'Timeout waiting for shell prompt.',
		root_cause: 'Prompt mismatch.',
		final_solution: 'Aligned RD_SETTING prompt text with the DUT shell prompt.',
		test_log_normal: '',
		test_log_debug: '',
		notes: '',
		step_count: 2,
		related_count: 0,
		created_at: '2026-11-19T00:00:00Z',
		updated_at: '2026-11-19T00:00:00Z'
	}
];

test('findRelatedGuides groups sibling solutions by device, function, and category', () => {
	const related = findRelatedGuides(baseGuide, catalogItems);
	expect(related.map((item) => item.id)).toEqual([5, 8]);
});

test('findRelatedGuides excludes guides from another device or category', () => {
	const items = catalogItems.map((item) =>
		item.id === 8 ? { ...item, device_name: 'SSH' } : item
	);
	expect(findRelatedGuides(baseGuide, items).map((item) => item.id)).toEqual([5]);
});

test('formatTroubleshootingAiContext includes problem tags, steps, script snippets, and sibling solutions', () => {
	const related = findRelatedGuides(baseGuide, catalogItems);
	const context = formatTroubleshootingAiContext(baseGuide, related);
	expect(context).toContain(
		'# MCV2 Troubleshooting Guide: TX_MULTI_VERIFICATION Power Out of Spec'
	);
	expect(context).toContain('## Possible Causes / Hypothesis');
	expect(context).toContain('## Final Solution');
	expect(context).toContain('Corrected POWER criterion to relative tolerance -1.5~1.5 dB.');
	expect(context).toContain('ERRCODE:104');
	expect(context).toContain('- **Device/Function**: DLLWIFI_TEST|TX_MULTI_VERIFICATION');
	const builtin = { ...baseGuide, device_name: 'SSH', function_name: 'SENDSTR_AND_WAITSTR', function_source: 'BUILT-IN' };
	expect(formatTroubleshootingAiContext(builtin, [])).toContain(
		'- **Device/Function**: SSH|SENDSTR_AND_WAITSTR'
	);
	expect(context).toContain('Step 1: Check TX_TARGET_POWER and POWER criterion');
	expect(context).toContain('DLL:WIFI_TEST,TX_MULTI_VERIFICATION');
	expect(context).toContain('Alternative Solutions (2)');
	expect(context).toContain(
		'TX_MULTI_VERIFICATION Power Low Across All Channels Due to RF Path Loss Table'
	);
});

test('categoryLabel uses registry metadata and preserves legacy one-argument calls', () => {
	const categories: TroubleshootingCategory[] = [
		{
			key: 'measurement-plus',
			label: 'Advanced Measurement',
			sort_order: 1,
			built_in: false,
			guide_count: 0
		}
	];

	expect(categoryLabel('measurement-plus', categories)).toBe('Advanced Measurement');
	expect(categoryLabel('measurement')).toBe('Measurement & Criteria');
	expect(categoryLabel('signal_quality')).toBe('Signal Quality');
	expect(categoryLabel('')).toBe('');
});

test('latest request guard rejects older asynchronous responses', () => {
	const guard = createLatestRequestGuard();
	const first = guard.begin();
	const second = guard.begin();

	expect(guard.isCurrent(first)).toBe(false);
	expect(guard.isCurrent(second)).toBe(true);
});

test('validateTroubleshootingDraftSteps identifies only the invalid step', () => {
	const errors = validateTroubleshootingDraftSteps([
		{
			client_id: 'draft-a',
			title: 'Valid step',
			instruction: 'Valid instruction',
			script_snippet: '',
			verification: ''
		},
		{
			client_id: 'draft-b',
			title: '',
			instruction: ' ',
			script_snippet: '',
			verification: ''
		}
	]);

	expect(errors).toEqual({
		'steps.1.title': 'Step 2: step title is required',
		'steps.1.instruction': 'Step 2: instruction is required'
	});
});

test('moveDraftStep moves a complete stable record without rekeying fields', () => {
	const first = {
		client_id: 'draft-a',
		title: 'First',
		instruction: 'Inspect first',
		script_snippet: 'FIRST=1',
		verification: 'first verified'
	};
	const second = {
		client_id: 'draft-b',
		title: 'Second',
		instruction: 'Inspect second',
		script_snippet: 'SECOND=2',
		verification: 'second verified'
	};
	const steps = [first, second];

	const moved = moveDraftStep(steps, 1, -1);

	expect(moved).toEqual([second, first]);
	expect(moved[0]).toBe(second);
	expect(steps).toEqual([first, second]);
});
