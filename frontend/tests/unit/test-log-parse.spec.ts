import { existsSync, readFileSync } from 'node:fs';
import { expect, test } from 'vitest';
import {
	failureDeviceCatalogName,
	parseTestLog
} from '../../src/lib/test-log-parse';

const FIXTURE = `11/25_05:39:49.6784,CMD       ,"SET_IPLAS_INFO_WIRELESS_1,Check_Flag,Test Program|LABEL_COMPARE|iPLAS Flag,*V:TestInfo-iPLAS_Enable#|iPLAS default,1|2000|SET_IPLAS_INFO|Delay_QUIT"
11/25_05:39:49.6784,CMD       ,"SET_IPLAS_INFO_WIRELESS_1,Check_Flag,Test Program|LABEL_COMPARE|iPLAS Flag,1|iPLAS default,1|2000|SET_IPLAS_INFO|Delay_QUIT|E00OT002034"
11/25_05:39:49.6784,Echo      ,"Color [Green]
input :
Message : [iPLAS Flag]:1 is the same
Total RunTime: 0.0200 sec
Result  : PASS
"
11/25_05:40:13.8455,CMD       ,"TSP_CheckRoute,Check_Flag,TEST PROGRAM|LABEL_COMPARE|SFIS Flag,*V:TestInfo-SFIS_Enable#|SFIS default,0|NULL|QUIT|CR"
11/25_05:40:13.8455,CMD       ,"TSP_CheckRoute,Check_Flag,TEST PROGRAM|LABEL_COMPARE|SFIS Flag,1|SFIS default,0|10000|QUIT|CR|E00SF000049"
11/25_05:40:13.8455,Echo      ,"Color [Firebrick]
input :
Message : [SFIS Flag]:1
[SFIS default]:0 isn't the same
Total RunTime: 0.0400 sec
Result  : FAIL
"
11/25_05:40:13.8455,Warning   ,"input :
Message : [SFIS Flag]:1
[SFIS default]:0 isn't the same
Total RunTime: 0.0400 sec
Result  : FAIL
"
11/25_05:40:14.0754,CMD       ,"TX_2G,TX_VERIFY,DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1 FREQ=2437|POWER=-1.5~1.5|120000|NEXT|FAIL"
11/25_05:40:14.0754,CMD       ,"TX_2G,TX_VERIFY,DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1 FREQ=2437|POWER=-1.5~1.5|120000|NEXT|FAIL|E00WF000012"
11/25_05:40:14.0754,Echo      ,"Color [Firebrick]
input :
name,value,upper,lower,unit,result:
POWER,17.9,18.5,15.5,dBm,FAIL
Message : POWER out of spec
Total RunTime: 1.5000 sec
Result  : FAIL
"
11/25_05:40:15.8055,Script    ,"End,TX_2G_11N_BW20_MCS0_FIXTURE : 37.0902 sec , result False"
11/25_05:40:16.8055,Script    ,"End,GET_SERIAL_NUMBER : 1.0294 sec , result True"
`;

test('extracts failures with row, errcode and message', () => {
	const { failures } = parseTestLog(FIXTURE);
	expect(failures).toHaveLength(2);
	const tx = failures[1];
	expect(tx.device).toBe('DLLWIFI_TEST');
	expect(tx.functionName).toBe('TX_MULTI_VERIFICATION');
	expect(tx.errcode).toBe('E00WF000012');
	expect(tx.section).toBe('TX_2G');
	expect(tx.label).toBe('TX_VERIFY');
	expect(tx.message).toContain('POWER out of spec');
	expect(tx.row).toContain('DLLWIFI_TEST|TX_MULTI_VERIFICATION');
});

test('dedupes echo/warning repeats of the same failure', () => {
	const { failures } = parseTestLog(FIXTURE);
	const sfis = failures.filter((f) => f.section === 'TSP_CheckRoute');
	expect(sfis).toHaveLength(1);
	expect(sfis[0].errcode).toBe('E00SF000049');
});

test('parses script item results', () => {
	const { itemResults } = parseTestLog(FIXTURE);
	expect(itemResults).toContainEqual({ name: 'TX_2G_11N_BW20_MCS0_FIXTURE', seconds: 37.0902, passed: false });
	expect(itemResults).toContainEqual({ name: 'GET_SERIAL_NUMBER', seconds: 1.0294, passed: true });
});

test('passing logs yield no failures', () => {
	expect(parseTestLog('11/25_05:39:49.6784,Echo      ,"Result  : PASS"').failures).toHaveLength(0);
});

test('strips DLL prefix for catalog matching', () => {
	expect(failureDeviceCatalogName('DLLWIFI_TEST')).toBe('WIFI_TEST');
	expect(failureDeviceCatalogName('SSH')).toBe('SSH');
	expect(failureDeviceCatalogName('TELNET')).toBe('TELNET');
});

// .dev-reference/ is git-ignored, so this log exists only on a workstation that has the workbook.
const REAL_LOG = new URL(
	'../../../.dev-reference/HH5K-Examples/DM2626970009621/Debug_DUT_2026_11_25_053948888.txt',
	import.meta.url
);

test.skipIf(!existsSync(REAL_LOG))(
	'real HH5K debug log extracts the fixture-verification failure',
	() => {
	const log = readFileSync(REAL_LOG, 'utf-8');
	const { failures, itemResults } = parseTestLog(log);
	expect(failures.length).toBeGreaterThan(0);
	expect(failures.every((f) => f.row.includes('|'))).toBe(true);
	const failed = itemResults.filter((i) => !i.passed);
	expect(failed.map((i) => i.name)).toContain('TX_2G_11N_BW20_MCS0_FIXTURE$FIXTURE_VERIFICATION');
	}
);
