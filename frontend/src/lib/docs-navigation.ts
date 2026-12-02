export interface BreadcrumbItem {
	label: string;
	href?: string;
}

export interface OutlineItem {
	id: string;
	label: string;
	level?: 2 | 3;
}

export interface DocumentMetaItem {
	label: string;
	value: string;
	tone?: 'default' | 'ok' | 'warn';
}

export function createOutline(items: OutlineItem[]): OutlineItem[] {
	return items.map((item) => ({ level: 2, ...item }));
}
