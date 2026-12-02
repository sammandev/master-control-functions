export function createScrollSpy(
	ids: string[],
	onActive: (id: string) => void
): {
	start(): void;
	stop(): void;
} {
	let observer: IntersectionObserver | undefined;
	let visible = new Map<string, number>();

	function chooseActive() {
		const entries = [...visible.entries()].sort((a, b) => b[1] - a[1]);
		if (entries[0]) onActive(entries[0][0]);
	}

	return {
		start() {
			if (typeof IntersectionObserver === 'undefined') return;
			stop();
			observer = new IntersectionObserver(
				(entries) => {
					for (const entry of entries) {
						if (entry.isIntersecting) visible.set(entry.target.id, entry.intersectionRatio);
						else visible.delete(entry.target.id);
					}
					chooseActive();
				},
				{ rootMargin: '-15% 0px -70% 0px', threshold: [0, 0.2, 1] }
			);
			for (const id of ids) {
				const element = document.getElementById(id);
				if (element) observer.observe(element);
			}
		},
		stop() {
			observer?.disconnect();
			observer = undefined;
			visible = new Map();
		}
	};
}
