import { expect, it } from 'vitest';
import { trimEmptyListItems } from '../../src/lib/structured-text';

it('preserves opening indentation for Markdown code blocks while dropping empty list markers', () => {
	expect(trimEmptyListItems('    indentedCode()\n- \n')).toBe('    indentedCode()');
});
