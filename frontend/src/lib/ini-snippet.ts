export type SnippetIssue = {
	line: number;
	severity: 'error' | 'warning';
	message: string;
};

export type DeviceInfo = {
	name: string;
	source: string;
};

export type DeviceTokenResolution =
	| { kind: 'bare'; device: DeviceInfo }
	| { kind: 'prefixed'; device: DeviceInfo }
	| { kind: 'unknown' };

function stripLine(line: string): string {
	let value = line.trim();
	if (value.length >= 2 && value.startsWith('"') && value.endsWith('"')) {
		value = value.slice(1, -1).trim();
	}
	return value;
}

// Parses one INI-looking line into pipe-separated tokens. Lines without a
// pipe (legacy comma rows, prose, and INI spec blocks) and commented lines
// are deliberately outside this validator's scope. The comment prefixes match
// the backend's validateTroubleshootingScriptSnippet.
export function parseRow(line: string): string[] | null {
	const stripped = stripLine(line);
	if (!stripped || !stripped.includes('|') || /^(;|\/\/|#)/.test(stripped)) return null;
	return stripped.split('|').map((token) => token.trim());
}

function findDevice(devices: DeviceInfo[], name: string): DeviceInfo | undefined {
	return (
		devices.find((device) => device.name === name) ??
		devices.find((device) => device.name.toLowerCase() === name.toLowerCase())
	);
}

// Bare catalog matches win before the DLL-prefix interpretation so a device
// whose real name starts with "DLL" is not misread as a prefixed row.
export function resolveDeviceToken(token: string, devices: DeviceInfo[]): DeviceTokenResolution {
	// Scripts write the control device both as 'Test Program' and 'TESTPROGRAM'.
	const normalized = token.toLowerCase() === 'testprogram' ? 'TEST PROGRAM' : token;
	const bare = findDevice(devices, normalized);
	if (bare) return { kind: 'bare', device: bare };
	if (token.length > 3 && token.slice(0, 3).toLowerCase() === 'dll') {
		const stripped = findDevice(devices, token.slice(3));
		if (stripped) return { kind: 'prefixed', device: stripped };
	}
	return { kind: 'unknown' };
}

function sourceIs(device: DeviceInfo, source: 'DLL' | 'BUILT-IN'): boolean {
	return device.source.trim().toLowerCase() === source.toLowerCase();
}

export function validateSnippet(
	text: string,
	devices: DeviceInfo[],
	functionsByDevice: ReadonlyMap<string, readonly string[]>
): SnippetIssue[] {
	const issues: SnippetIssue[] = [];
	const lines = text.split(/\r\n|\r|\n/);

	lines.forEach((rawLine, index) => {
		const tokens = parseRow(rawLine);
		if (!tokens) return;
		const line = index + 1;

		if (tokens.length !== 7 && tokens.length !== 8) {
			issues.push({
				line,
				severity: 'error',
				message: `Expected 7–8 columns (DEVICE|FUNCTION|PARAM|CRITERIA|WAIT|PASS|FAIL[|ERRCODE]), got ${tokens.length}`
			});
			return;
		}

		const [deviceToken, functionToken] = tokens;
		const resolution = resolveDeviceToken(deviceToken, devices);
		let cataloguedDevice: DeviceInfo | undefined;

		if (resolution.kind === 'unknown') {
			issues.push({
				line,
				severity: 'warning',
				message: `Device '${deviceToken}' not in catalog`
			});
		} else {
			cataloguedDevice = resolution.device;
			if (resolution.kind === 'prefixed' && sourceIs(resolution.device, 'BUILT-IN')) {
				issues.push({
					line,
					severity: 'warning',
					message: `'${resolution.device.name}' is a BUILT-IN device — write it without the DLL prefix ('${resolution.device.name}')`
				});
			} else if (resolution.kind === 'bare' && sourceIs(resolution.device, 'DLL')) {
				issues.push({
					line,
					severity: 'warning',
					message: `'${resolution.device.name}' is a DLL device — INI rows write it as 'DLL${resolution.device.name}'`
				});
			}
		}

		if (!functionToken) {
			issues.push({
				line,
				severity: 'error',
				message: 'Missing function name (column 2)'
			});
			return;
		}

		if (!cataloguedDevice || !functionsByDevice.has(cataloguedDevice.name)) return;
		const cataloguedFunctions = functionsByDevice.get(cataloguedDevice.name) ?? [];
		if (!cataloguedFunctions.length) return;
		if (!cataloguedFunctions.some((name) => name.toLowerCase() === functionToken.toLowerCase())) {
			issues.push({
				line,
				severity: 'warning',
				message: `'${functionToken}' is not catalogued on ${cataloguedDevice.name}`
			});
		}
	});

	return issues;
}
