import { describe, expect, it } from 'vitest';
import { exampleFieldUsage } from '../../src/lib/example-field-usage';

describe('exampleFieldUsage', () => {
	it('keeps a convention-1 payload raw even when it contains key=value text', () => {
		expect(exampleFieldUsage('SSH|OPEN|DUT@echo a=b&c=d|root#|5000|NEXT|FAIL', 1)).toEqual({
			parameters: { names: [], raw: 'DUT@echo a=b&c=d' },
			criteria: { names: [], raw: 'root#' }
		});
	});

	it('lists the named keys of a convention-2 row', () => {
		expect(
			exampleFieldUsage(
				'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1&BW=20&ANT=2|POWER=[1..2]|10|N|F',
				2
			)
		).toEqual({
			parameters: { names: ['ANT', 'BW'], raw: '' },
			criteria: { names: ['POWER'], raw: '' }
		});
	});

	it('does not infer the encoding from the column count', () => {
		expect(exampleFieldUsage('DLLX|F|A=1|NULL|10', 2).parameters.names).toEqual(['A']);
		expect(exampleFieldUsage('DLLX|F|A=1|NULL|10', null).parameters.names).toEqual(['A']);
	});

	it('reports nothing for NULL or empty segments', () => {
		expect(exampleFieldUsage('SSH|CLOSE|NULL||5|N|F', 1)).toEqual({
			parameters: { names: [], raw: '' },
			criteria: { names: [], raw: '' }
		});
	});
});
