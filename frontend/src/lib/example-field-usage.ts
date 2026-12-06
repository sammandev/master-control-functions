export type SegmentUsage = { names: string[]; raw: string };

function describeSegment(segment: string, named: boolean): SegmentUsage {
	const value = segment.trim();
	if (!value || value.toUpperCase() === 'NULL') return { names: [], raw: '' };
	if (!named) return { names: [], raw: value };
	const names = new Set<string>();
	for (const assignment of value.split('&')) {
		const equals = assignment.indexOf('=');
		const name = equals > 0 ? assignment.slice(0, equals).trim() : '';
		if (name) names.add(name);
	}
	return { names: [...names], raw: names.size ? '' : value };
}

// Convention 1 Functions take raw positional values; every other row is read as KEY=value pairs.
export function exampleFieldUsage(script: string, convention: number | null) {
	const [, , parameters = '', criteria = ''] = script.split('|');
	const named = convention !== 1;
	return {
		parameters: describeSegment(parameters, named),
		criteria: describeSegment(criteria, named)
	};
}
