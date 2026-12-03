import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

describe('GuideFeedback test hygiene', () => {
	it('uses targeted feedback storage cleanup', () => {
		const source = readFileSync(
			new URL('../components/GuideFeedback.svelte.spec.ts', import.meta.url),
			'utf8'
		);
		expect(source).not.toContain('localStorage.clear()');
	});
});
