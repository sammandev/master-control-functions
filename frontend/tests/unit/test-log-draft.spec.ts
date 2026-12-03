import { expect, test } from 'vitest';
import { failureToGuideDraft, stripRowErrcode } from '../../src/lib/test-log-draft';
import type { LogFailure } from '../../src/lib/test-log-parse';

function makeFailure(overrides: Partial<LogFailure> = {}): LogFailure {
	return {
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
		excerpt: 'Message : POWER out of spec\nTotal RunTime: 1.5000 sec\nResult  : FAIL',
		...overrides
	};
}

test('strips the trailing errcode column from an 8-column row', () => {
	expect(
		stripRowErrcode(
			'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|120000|NEXT|FAIL|E00WF000012'
		)
	).toBe('DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|120000|NEXT|FAIL');
});

test('keeps a 7-column row unchanged', () => {
	const row = 'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|120000|NEXT|FAIL';
	expect(stripRowErrcode(row)).toBe(row);
});

test('draft snippet carries the source row without the engine errcode', () => {
	const draft = failureToGuideDraft(makeFailure());
	expect(draft.steps).toHaveLength(1);
	expect(draft.steps[0].script_snippet).toBe(
		'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1 FREQ=2437|POWER=-1.5~1.5|120000|NEXT|FAIL'
	);
	expect(draft.steps[0].script_snippet).not.toContain('E00WF000012');
});

test('draft strips the DLL prefix so device_name matches the catalog', () => {
	expect(failureToGuideDraft(makeFailure()).device_name).toBe('WIFI_TEST');
	expect(failureToGuideDraft(makeFailure({ device: 'SSH' })).device_name).toBe('SSH');
});

test('draft title names the function and section', () => {
	expect(failureToGuideDraft(makeFailure()).title).toBe('TX_MULTI_VERIFICATION Failure in TX_2G');
});

test('draft title is capped at roughly 120 characters', () => {
	const failure = makeFailure({
		functionName: 'F'.repeat(100),
		section: 'S'.repeat(80)
	});
	const title = failureToGuideDraft(failure).title;
	expect(title.length).toBeLessThanOrEqual(120);
	expect(title.startsWith('F'.repeat(100))).toBe(true);
	expect(title).not.toContain('S'.repeat(80));
});

test('description is the first message line and symptom the full message', () => {
	const draft = failureToGuideDraft(makeFailure({ message: 'first line\nsecond line' }));
	expect(draft.description).toBe('first line');
	expect(draft.symptom).toBe('first line\nsecond line');
});

test('empty message yields empty description and symptom', () => {
	const draft = failureToGuideDraft(makeFailure({ message: '' }));
	expect(draft.description).toBe('');
	expect(draft.symptom).toBe('');
});

test('draft defaults target execution category with empty authoring fields', () => {
	const draft = failureToGuideDraft(makeFailure());
	expect(draft.category).toBe('execution');
	expect(draft.function_name).toBe('TX_MULTI_VERIFICATION');
	expect(draft.project_keys).toEqual([]);
	expect(draft.root_cause).toBe('');
	expect(draft.final_solution).toBe('');
	expect(draft.notes).toBe('');
	expect(draft.test_log_normal).toBe('');
	expect(draft.test_log_debug).toBe(makeFailure().excerpt);
	expect(draft.steps[0]).toMatchObject({
		title: 'Reproduce the failure',
		instruction: '',
		verification: ''
	});
});
