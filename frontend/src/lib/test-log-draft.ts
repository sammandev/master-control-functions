/**
 * Maps an extracted test-log failure onto a troubleshooting-guide draft so
 * the New Guide dialog opens prefilled and the author only writes the
 * hypothesis and solution. The draft intentionally omits server-owned
 * fields (id, timestamps); the caller casts it onto the dialog's
 * TroubleshootingGuideDetail prop.
 */
import { failureDeviceCatalogName, type LogFailure } from './test-log-parse';
import type { TroubleshootingGuideDetail, TroubleshootingStepInput } from './troubleshooting';

export type TestLogGuideDraft = Omit<
	TroubleshootingGuideDetail,
	'id' | 'created_at' | 'updated_at' | 'steps' | 'function_source' | 'feedback'
> & {
	steps: TroubleshootingStepInput[];
};

const TITLE_LIMIT = 120;

/**
 * Source INI rows are written with 7 columns; the engine logs the executed
 * row again with the resolved errcode appended as an 8th column. A draft
 * reproduction snippet must drop that trailing column so it reads like the
 * row the engineer would write. Rows already at 7 columns (or any other
 * shape) pass through unchanged.
 */
export function stripRowErrcode(row: string): string {
	const columns = row.split('|');
	if (columns.length === 8) return columns.slice(0, 7).join('|');
	return row;
}

export function failureToGuideDraft(failure: LogFailure): TestLogGuideDraft {
	const rawTitle = `${failure.functionName} Failure in ${failure.section}`;
	const title = rawTitle.length > TITLE_LIMIT ? rawTitle.slice(0, TITLE_LIMIT).trimEnd() : rawTitle;
	const message = failure.message;
	const firstLine = (message.split(/\r?\n/)[0] ?? '').trim();
	return {
		title,
		description: firstLine,
		symptom: message,
		root_cause: '',
		final_solution: '',
		category: 'execution',
		project_keys: [],
		device_name: failureDeviceCatalogName(failure.device),
		function_name: failure.functionName,
		test_log_normal: '',
		test_log_debug: failure.excerpt,
		notes: '',
		steps: [
			{
				title: 'Reproduce the failure',
				instruction: '',
				script_snippet: stripRowErrcode(failure.row),
				verification: ''
			}
		]
	};
}
