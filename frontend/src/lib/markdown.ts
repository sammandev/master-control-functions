import { marked } from 'marked';

export type MarkdownInline =
	| { kind: 'text'; text: string }
	| { kind: 'strong' | 'em'; children: MarkdownInline[] }
	| { kind: 'code'; text: string }
	| { kind: 'link'; text: string; href: string }
	| { kind: 'break' };

export type MarkdownBlock =
	| { kind: 'paragraph'; children: MarkdownInline[] }
	| { kind: 'heading'; level: 1 | 2 | 3 | 4; children: MarkdownInline[] }
	| {
			kind: 'list';
			ordered: boolean;
			items: MarkdownInline[][];
			children?: (MarkdownBlock[] | undefined)[];
			segments?: (
				| { kind: 'inline'; children: MarkdownInline[] }
				| { kind: 'blocks'; children: MarkdownBlock[] }
			)[][];
	  }
	| { kind: 'code'; language: string; text: string }
	| { kind: 'quote'; children: MarkdownBlock[] }
	| {
			kind: 'callout';
			variant: 'note' | 'tip' | 'important' | 'warning' | 'caution';
			children: MarkdownBlock[];
	  }
	| { kind: 'table'; header: MarkdownInline[][]; rows: MarkdownInline[][][] }
	| { kind: 'rule' };

const CALLOUT_VARIANTS = ['note', 'tip', 'important', 'warning', 'caution'] as const;
type CalloutVariant = (typeof CALLOUT_VARIANTS)[number];

export function safeMarkdownHref(href: string): string | null {
	const value = href.trim();
	if (!value || [...value].some((char) => char.charCodeAt(0) <= 32 || char.charCodeAt(0) === 127))
		return null;
	if (value.startsWith('#')) return value;
	if (value.startsWith('/') && !value.startsWith('//')) return value;
	if (!/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(value)) return value;
	try {
		const scheme = new URL(value).protocol.toLowerCase();
		return scheme === 'https:' || scheme === 'http:' || scheme === 'mailto:' ? value : null;
	} catch {
		return null;
	}
}

type MarkedInlineToken = {
	type?: string;
	raw?: string;
	text?: string;
	href?: string;
	tokens?: MarkedInlineToken[];
};

type MarkedBlockToken = {
	type?: string;
	raw?: string;
	text?: string;
	lang?: string;
	depth?: number;
	ordered?: boolean;
	items?: Array<{ tokens?: MarkedBlockToken[] }>;
	header?: Array<{ tokens?: MarkedInlineToken[] }>;
	rows?: Array<Array<{ tokens?: MarkedInlineToken[] }>>;
	tokens?: Array<MarkedBlockToken & MarkedInlineToken>;
};

function inlineTokens(tokens: MarkedInlineToken[] | undefined): MarkdownInline[] {
	const output: MarkdownInline[] = [];
	for (const token of tokens ?? []) {
		if (token.type === 'text' || token.type === 'escape') {
			if (token.text) output.push({ kind: 'text', text: token.text });
		} else if (token.type === 'strong' || token.type === 'em') {
			output.push({ kind: token.type, children: inlineTokens(token.tokens) });
		} else if (token.type === 'codespan') {
			output.push({ kind: 'code', text: token.text ?? '' });
		} else if (token.type === 'link') {
			const href = safeMarkdownHref(token.href ?? '');
			if (href) output.push({ kind: 'link', text: token.text ?? '', href });
			else output.push({ kind: 'text', text: token.text ?? '' });
		} else if (token.type === 'br') {
			output.push({ kind: 'break' });
		} else if (token.type === 'image') {
			if (token.text) output.push({ kind: 'text', text: token.text });
		} else if (token.raw) {
			output.push({ kind: 'text', text: token.raw });
		}
	}
	return output;
}

function itemContent(item: { tokens?: MarkedBlockToken[] }): {
	inline: MarkdownInline[];
	children: MarkdownBlock[];
	segments: (
		{ kind: 'inline'; children: MarkdownInline[] } | { kind: 'blocks'; children: MarkdownBlock[] }
	)[];
} {
	const inline: MarkdownInline[] = [];
	const children: MarkdownBlock[] = [];
	const segments: (
		{ kind: 'inline'; children: MarkdownInline[] } | { kind: 'blocks'; children: MarkdownBlock[] }
	)[] = [];
	let pendingInline: MarkdownInline[] = [];
	const flushInline = () => {
		if (!pendingInline.length) return;
		segments.push({ kind: 'inline', children: pendingInline });
		pendingInline = [];
	};
	for (const token of item.tokens ?? []) {
		if (token.type === 'text' || token.type === 'paragraph') {
			const tokens = inlineTokens(token.tokens as MarkedInlineToken[]);
			pendingInline.push(...tokens);
			inline.push(...tokens);
		} else if (token.type === 'list') {
			flushInline();
			const blocks = blockTokens([token]);
			children.push(...blocks);
			segments.push({ kind: 'blocks', children: blocks });
		} else if (token.text) {
			const text = { kind: 'text', text: token.text } as const;
			pendingInline.push(text);
			inline.push(text);
		}
	}
	flushInline();
	return { inline, children, segments };
}

function stripCalloutMarker(children: MarkdownBlock[], variant: string): MarkdownBlock[] {
	const [first, ...rest] = children;
	if (first?.kind !== 'paragraph') return children;
	const inline = [...first.children];
	const marker = new RegExp(`^\\[!${variant.toUpperCase()}\\]\\s*`);
	for (let index = 0; index < inline.length; index += 1) {
		const token = inline[index];
		if (token.kind !== 'text') break;
		if (!marker.test(token.text)) {
			if (token.text.trim()) return children;
			continue;
		}
		const text = token.text.replace(marker, '').replace(/^\n/, '');
		if (text) inline[index] = { kind: 'text', text };
		else inline.splice(index, 1);
		break;
	}
	const blocks = inline.length ? [{ ...first, children: inline }, ...rest] : rest;
	return blocks;
}

function blockTokens(tokens: MarkedBlockToken[] | undefined): MarkdownBlock[] {
	const output: MarkdownBlock[] = [];
	for (const token of tokens ?? []) {
		if (token.type === 'paragraph') {
			output.push({
				kind: 'paragraph',
				children: inlineTokens(token.tokens as MarkedInlineToken[])
			});
		} else if (token.type === 'heading') {
			const level = Math.min(4, Math.max(1, token.depth ?? 1)) as 1 | 2 | 3 | 4;
			output.push({
				kind: 'heading',
				level,
				children: inlineTokens(token.tokens as MarkedInlineToken[])
			});
		} else if (token.type === 'list') {
			const items = (token.items ?? []).map(itemContent);
			const children = items.map((item) => (item.children.length ? item.children : undefined));
			output.push({
				kind: 'list',
				ordered: Boolean(token.ordered),
				items: items.map((item) => item.inline),
				...(children.some(Boolean) ? { children } : {}),
				...(children.some(Boolean) ? { segments: items.map((item) => item.segments) } : {})
			});
		} else if (token.type === 'code') {
			output.push({ kind: 'code', language: token.lang ?? '', text: token.text ?? '' });
		} else if (token.type === 'blockquote') {
			const children = blockTokens(token.tokens as MarkedBlockToken[]);
			const first = children[0];
			let variant: CalloutVariant | undefined;
			if (first?.kind === 'paragraph') {
				const firstText = first.children.find((item) => item.kind === 'text');
				const match = firstText?.text.match(/^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]/i);
				if (match) variant = match[1].toLowerCase() as CalloutVariant;
			}
			if (variant && CALLOUT_VARIANTS.includes(variant)) {
				output.push({ kind: 'callout', variant, children: stripCalloutMarker(children, variant) });
			} else output.push({ kind: 'quote', children });
		} else if (token.type === 'table') {
			output.push({
				kind: 'table',
				header: (token.header ?? []).map((cell) => inlineTokens(cell.tokens)),
				rows: (token.rows ?? []).map((row) => row.map((cell) => inlineTokens(cell.tokens)))
			});
		} else if (token.type === 'hr') {
			output.push({ kind: 'rule' });
		} else if (token.type === 'html') {
			output.push({
				kind: 'paragraph',
				children: [{ kind: 'text', text: token.text ?? token.raw ?? '' }]
			});
		}
	}
	return output;
}

export function parseMarkdownDocument(source: string): MarkdownBlock[] {
	return blockTokens(marked.lexer(source) as unknown as MarkedBlockToken[]);
}
