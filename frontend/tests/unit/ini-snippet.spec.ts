import { describe, expect, it } from 'vitest';
import { parseRow, validateSnippet, type DeviceInfo } from '../../src/lib/ini-snippet';

const devices: DeviceInfo[] = [
	{ name: 'WIFI_TEST', source: 'DLL' },
	{ name: 'SSH', source: 'BUILT-IN' },
	{ name: 'DLLINK', source: 'BUILT-IN' },
	{ name: 'INK', source: 'BUILT-IN' },
	{ name: 'TEST PROGRAM', source: 'BUILT-IN' },
	{ name: 'MACRO', source: 'BUILT-IN' }
];

const functionsByDevice: ReadonlyMap<string, readonly string[]> = new Map([
	['WIFI_TEST', ['TX_MULTI_VERIFICATION', 'RX_MULTI_VERIFICATION']],
	['SSH', ['SENDSTR_AND_WAITSTR']],
	['TEST PROGRAM', ['Delay', 'CMD_PING', 'LABEL_COMPARE']],
	['MACRO', ['FIXTURE_VERIFICATION']]
]);

describe('validateSnippet', () => {
	it('accepts a valid seven-column row for a correctly prefixed DLL device', () => {
		expect(
			validateSnippet(
				'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL',
				devices,
				functionsByDevice
			)
		).toEqual([]);
	});

	it('accepts a valid eight-column row with an errcode', () => {
		expect(
			validateSnippet(
				'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL|E00OT002034',
				devices,
				functionsByDevice
			)
		).toEqual([]);
	});

	it.each([
		['DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|10000|NEXT', 6],
		['DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL|E00OT002034|EXTRA', 9]
	])('rejects invalid column counts: %s', (row, count) => {
		expect(validateSnippet(row, devices, functionsByDevice)).toEqual([
			{
				line: 1,
				severity: 'error',
				message: `Expected 7–8 columns (DEVICE|FUNCTION|PARAM|CRITERIA|WAIT|PASS|FAIL[|ERRCODE]), got ${count}`
			}
		]);
	});

	it('warns when a DLL device is written bare and suggests the exact INI form', () => {
		expect(
			validateSnippet(
				'WIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL',
				devices,
				functionsByDevice
			)
		).toEqual([
			{
				line: 1,
				severity: 'warning',
				message: "'WIFI_TEST' is a DLL device — INI rows write it as 'DLLWIFI_TEST'"
			}
		]);
	});

	it('warns when a built-in device is written with a DLL prefix', () => {
		expect(
			validateSnippet(
				'DLLSSH|SENDSTR_AND_WAITSTR|CMD=1|READY|10000|NEXT|FAIL',
				devices,
				functionsByDevice
			)
		).toEqual([
			{
				line: 1,
				severity: 'warning',
				message: "'SSH' is a BUILT-IN device — write it without the DLL prefix ('SSH')"
			}
		]);
	});

	it('accepts a bare built-in device', () => {
		expect(
			validateSnippet(
				'SSH|SENDSTR_AND_WAITSTR|CMD=1|READY|10000|NEXT|FAIL',
				devices,
				functionsByDevice
			)
		).toEqual([]);
	});

	it('warns for an unknown device without checking its function catalog', () => {
		expect(
			validateSnippet(
				'NO_SUCH_DEVICE|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL',
				devices,
				functionsByDevice
			)
		).toEqual([
			{
				line: 1,
				severity: 'warning',
				message: "Device 'NO_SUCH_DEVICE' not in catalog"
			}
		]);
	});

	it('warns for a function missing from the resolved device catalog', () => {
		expect(
			validateSnippet(
				'DLLWIFI_TEST|TX_TYPO|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL',
				devices,
				functionsByDevice
			)
		).toEqual([
			{
				line: 1,
				severity: 'warning',
				message: "'TX_TYPO' is not catalogued on WIFI_TEST"
			}
		]);
	});

	it('matches devices and catalogued functions case-insensitively', () => {
		expect(
			validateSnippet(
				'dllwifi_test|tx_multi_verification|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL',
				devices,
				functionsByDevice
			)
		).toEqual([]);
	});

	it('prefers a bare device that itself starts with DLL over prefix stripping', () => {
		expect(
			validateSnippet('DLLINK|SENDSTR_AND_WAITSTR|CMD=1|READY|10000|NEXT|FAIL', devices, new Map())
		).toEqual([]);
	});

	it('validates MACRO rows against cataloged macro definitions', () => {
		expect(
			validateSnippet('MACRO|FIXTURE_VERIFICATION|BAND=2.4G|Criteria=X|120000|QUIT|FAIL', devices, functionsByDevice)
		).toEqual([]);
		const issues = validateSnippet(
			'MACRO|NOPE_MACRO|BAND=2.4G|Criteria=X|120000|QUIT|FAIL',
			devices,
			functionsByDevice
		);
		expect(issues).toHaveLength(1);
		expect(issues[0].message).toContain('not catalogued');
	});

	it.each(['Test Program', 'TEST PROGRAM', 'TESTPROGRAM', 'testprogram'])(
		'validates %s control rows against the TEST PROGRAM catalog device',
		(firstToken) => {
			expect(
				validateSnippet(`${firstToken}|Delay|500|NULL|10000|NEXT|FAIL`, devices, functionsByDevice)
			).toEqual([]);
			const issues = validateSnippet(
				`${firstToken}|NOPE_FN|500|NULL|10000|NEXT|FAIL`,
				devices,
				functionsByDevice
			);
			expect(issues).toHaveLength(1);
			expect(issues[0].message).toContain('not catalogued');
		}
	);

	it('silently skips legacy comma rows, prose, and INI spec blocks', () => {
		expect(
			validateSnippet(
				[
					'DLL:WIFI_TEST,TX_MULTI_VERIFICATION,ANT=1,POWER=-1.5~1.5,10000,NEXT,FAIL',
					'Edit TEST_SPEC.ini and rerun the measurement.',
					'[TX_5G_HE20]',
					'POWER=-1.5~1.5'
				].join('\n'),
				devices,
				functionsByDevice
			)
		).toEqual([]);
	});

	it('reports correct one-based line numbers in a multiline snippet', () => {
		expect(
			validateSnippet(
				[
					'[TX_5G_HE20]',
					'DLLWIFI_TEST|TX_TYPO|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL',
					'',
					'SSH|SENDSTR_AND_WAITSTR|CMD=1|READY|10000|NEXT'
				].join('\n'),
				devices,
				functionsByDevice
			)
		).toEqual([
			{
				line: 2,
				severity: 'warning',
				message: "'TX_TYPO' is not catalogued on WIFI_TEST"
			},
			{
				line: 4,
				severity: 'error',
				message:
					'Expected 7–8 columns (DEVICE|FUNCTION|PARAM|CRITERIA|WAIT|PASS|FAIL[|ERRCODE]), got 6'
			}
		]);
	});

	it('handles one surrounding layer of double quotes', () => {
		expect(
			parseRow('"DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL"')
		).toEqual([
			'DLLWIFI_TEST',
			'TX_MULTI_VERIFICATION',
			'ANT=1',
			'POWER=-1.5~1.5',
			'10000',
			'NEXT',
			'FAIL'
		]);
		expect(
			validateSnippet(
				'  "DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL"  ',
				devices,
				functionsByDevice
			)
		).toEqual([]);
	});

	it('reports an empty function column as an error', () => {
		expect(
			validateSnippet(
				'DLLWIFI_TEST||ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL',
				devices,
				functionsByDevice
			)
		).toEqual([
			{
				line: 1,
				severity: 'error',
				message: 'Missing function name (column 2)'
			}
		]);
	});

	it('does not warn about functions when the device function list is missing or empty', () => {
		const row = 'DLLWIFI_TEST|UNCATALOGUED_BUT_UNKNOWN|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL';
		expect(validateSnippet(row, devices, new Map())).toEqual([]);
		expect(validateSnippet(row, devices, new Map([['WIFI_TEST', []]]))).toEqual([]);
	});

	it('never validates parameter, criteria, wait, pass, fail, or errcode contents', () => {
		expect(
			validateSnippet('DLLWIFI_TEST|TX_MULTI_VERIFICATION|||||', devices, functionsByDevice)
		).toEqual([]);
	});
});

describe('validateSnippet comments', () => {
	it.each(['; SSH|a|b', '// SSH|a|b', '# ping | grep ttl', '  ;DLLWIFI_TEST|NOPE'])(
		'ignores the commented line %s',
		(line) => {
			expect(validateSnippet(line, devices, functionsByDevice)).toEqual([]);
		}
	);
});
