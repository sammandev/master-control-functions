/**
 * Parser for Master Control debug test logs (Debug_DUT_*.txt format).
 *
 * Log records are CSV-ish lines: `MM/DD_HH:MM:SS.ffff,Channel,"payload"`.
 * Payloads may span multiple physical lines (quoted blocks). CMD channel
 * records carry the executed INI row as `SECTION,LABEL,DEVICE|FUNCTION|...`;
 * each row is logged twice — first without the resolved error code, then with
 * it appended as the optional 8th column. Echo/Warning channels carry the
 * human-readable result blocks ending in `Result  : PASS` or `Result  : FAIL`.
 */

export interface LogFailure {
	section: string;
	label: string;
	device: string;
	functionName: string;
	params: string;
	criteria: string;
	errcode: string;
	row: string;
	message: string;
	timestamp: string;
	excerpt: string;
}

export interface LogItemResult {
	name: string;
	passed: boolean;
	seconds: number;
}

export interface ParsedTestLog {
	failures: LogFailure[];
	itemResults: LogItemResult[];
}

const RECORD_START = /^(\d{2}\/\d{2}_\d{2}:\d{2}:\d{2}\.\d+),([A-Za-z]+)\s*,/;

interface LogRecord {
	timestamp: string;
	channel: string;
	payload: string;
}

function splitRecords(text: string): LogRecord[] {
	const records: LogRecord[] = [];
	for (const line of text.split(/\r?\n/)) {
		const m = RECORD_START.exec(line);
		if (m) {
			records.push({ timestamp: m[1], channel: m[2], payload: line.slice(m[0].length) });
		} else if (records.length > 0) {
			const last = records[records.length - 1];
			last.payload += '\n' + line;
		}
	}
	return records;
}

function unquote(payload: string): string {
	let p = payload.trim();
	if (p.startsWith('"')) p = p.slice(1);
	if (p.endsWith('"')) p = p.slice(0, -1);
	return p;
}

interface CmdRow {
	section: string;
	label: string;
	row: string;
	device: string;
	functionName: string;
	params: string;
	criteria: string;
	errcode: string;
	columns: number;
}

function parseCmd(payload: string): CmdRow | null {
	const text = unquote(payload);
	const firstComma = text.indexOf(',');
	if (firstComma < 0) return null;
	const secondComma = text.indexOf(',', firstComma + 1);
	if (secondComma < 0) return null;
	const section = text.slice(0, firstComma).trim();
	const label = text.slice(firstComma + 1, secondComma).trim();
	const row = text.slice(secondComma + 1).trim();
	if (!row.includes('|')) return null;
	const cols = row.split('|');
	if (cols.length < 7) return null;
	return {
		section,
		label,
		row,
		device: cols[0].trim(),
		functionName: cols[1].trim(),
		params: cols[2].trim(),
		criteria: cols[3].trim(),
		errcode: cols.length >= 8 ? cols[7].trim() : '',
		columns: cols.length
	};
}

function extractMessage(block: string): string {
	const m = /Message\s*:\s*([\s\S]*?)Total RunTime/.exec(block);
	if (!m) return '';
	return m[1].replace(/\s+/g, ' ').trim();
}

const EXCERPT_CAP = 1500;

export function parseTestLog(text: string): ParsedTestLog {
	const records = splitRecords(text);
	const failures: LogFailure[] = [];
	const itemResults: LogItemResult[] = [];
	const seen = new Set<string>();
	let lastCmd: CmdRow | null = null;

	for (const rec of records) {
		if (rec.channel === 'CMD') {
			const cmd = parseCmd(rec.payload);
			if (!cmd) continue;
			// Rows are logged twice: bare first, then with the resolved errcode.
			// Keep the richer (more columns) variant of the same row.
			if (
				lastCmd &&
				lastCmd.section === cmd.section &&
				lastCmd.label === cmd.label &&
				cmd.row.startsWith(lastCmd.row) &&
				cmd.columns >= lastCmd.columns
			) {
				lastCmd = cmd;
				continue;
			}
			if (
				lastCmd &&
				lastCmd.section === cmd.section &&
				lastCmd.label === cmd.label &&
				lastCmd.row.startsWith(cmd.row) &&
				lastCmd.columns >= cmd.columns
			) {
				continue;
			}
			lastCmd = cmd;
			continue;
		}

		if (rec.channel === 'Script') {
			const end = /^"?End,\s*(.+?)\s*:\s*([\d.]+)\s*sec\s*,\s*result\s+(True|False)/.exec(
				rec.payload.trim()
			);
			if (end) {
				itemResults.push({
					name: end[1],
					seconds: parseFloat(end[2]),
					passed: end[3] === 'True'
				});
			}
			continue;
		}

		if (rec.channel !== 'Echo' && rec.channel !== 'Warning') continue;
		const block = unquote(rec.payload);
		if (!/Result\s*:\s*FAIL/.test(block)) continue;
		if (!lastCmd) continue;
		const key = `${lastCmd.section}|${lastCmd.label}|${lastCmd.row}|${extractMessage(block)}`;
		if (seen.has(key)) continue;
		seen.add(key);
		failures.push({
			section: lastCmd.section,
			label: lastCmd.label,
			device: lastCmd.device,
			functionName: lastCmd.functionName,
			params: lastCmd.params,
			criteria: lastCmd.criteria,
			errcode: lastCmd.errcode,
			row: lastCmd.row,
			message: extractMessage(block),
			timestamp: rec.timestamp,
			excerpt: block.length > EXCERPT_CAP ? block.slice(0, EXCERPT_CAP) + '\n…' : block
		});
	}

	return { failures, itemResults };
}

/**
 * Maps a parsed failure onto troubleshooting-guide draft values.
 * Device names are stripped of the DLL prefix so they match catalog devices
 * (DLLWIFI_TEST -> WIFI_TEST); the caller decides whether the device exists.
 */
export function failureDeviceCatalogName(device: string): string {
	if (/^dll/i.test(device) && device.length > 3) return device.slice(3);
	return device;
}
