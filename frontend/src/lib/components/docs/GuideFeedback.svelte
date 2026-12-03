<script lang="ts">
	import { toast } from 'svelte-sonner';
	import {
		postTroubleshootingFeedback,
		type TroubleshootingGuideDetail
	} from '#lib/troubleshooting.ts';
	import { createLatestRequestGuard } from '#lib/request-guard.ts';
	import Button from '#lib/components/ui/button.svelte';

	let { guide }: { guide: TroubleshootingGuideDetail } = $props();
	const storageKey = $derived(`mcf.troubleshooting.feedback.v1.${guide.id}`);
	const prior = $derived(
		typeof localStorage === 'undefined' ? null : localStorage.getItem(storageKey)
	);
	let feedbackVote = $derived<boolean | null>(
		prior === 'true' ? true : prior === 'false' ? false : null
	);
	let feedbackNote = $state('');
	let feedbackError = $state('');
	let feedbackCounts = $derived(guide.feedback ?? { helpful_count: 0, not_helpful_count: 0 });
	const feedbackRequestGuard = createLatestRequestGuard();

	async function submitFeedback() {
		const submittedVote = feedbackVote;
		if (submittedVote === null) return;
		if (feedbackNote.length > 500) {
			feedbackError = 'Note must be 500 characters or fewer.';
			return;
		}
		const submittedGuideId = guide.id;
		const submittedStorageKey = storageKey;
		const submittedNote = feedbackNote.trim();
		const requestId = feedbackRequestGuard.begin();
		feedbackError = '';
		try {
			const counts = await postTroubleshootingFeedback(submittedGuideId, {
				helpful: submittedVote,
				note: submittedNote
			});
			if (!feedbackRequestGuard.isCurrent(requestId) || submittedStorageKey !== storageKey) {
				return;
			}
			feedbackCounts = counts;
			localStorage.setItem(submittedStorageKey, String(submittedVote));
		} catch (error) {
			if (feedbackRequestGuard.isCurrent(requestId)) {
				toast.error(error instanceof Error ? error.message : String(error));
			}
		}
	}
</script>

<section class="doc-section guide-feedback" aria-label="Guide feedback">
	<div class="feedback-row">
		<p>Was this guide helpful?</p>
		<span>{feedbackCounts.helpful_count} helpful</span>
		<span>{feedbackCounts.not_helpful_count} not helpful</span>
		<Button
			variant={feedbackVote === true ? 'default' : 'secondary'}
			size="sm"
			onclick={() => (feedbackVote = true)}
		>
			Yes
		</Button>
		<Button
			variant={feedbackVote === false ? 'default' : 'secondary'}
			size="sm"
			onclick={() => (feedbackVote = false)}
		>
			No
		</Button>
	</div>
	{#if feedbackVote !== null}
		<label class="feedback-note">
			<span>Feedback note (optional)</span>
			<textarea bind:value={feedbackNote} rows="3"></textarea>
		</label>
		{#if feedbackError}<p class="feedback-error" role="alert">{feedbackError}</p>{/if}
		<Button variant="secondary" size="sm" onclick={submitFeedback}>Submit feedback</Button>
	{/if}
</section>

<style>
	.guide-feedback {
		padding: 12px;
	}
	.feedback-row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
	}
	.feedback-row p {
		margin: 0 8px 0 0;
		font-weight: 650;
	}
	.feedback-row span {
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.feedback-note {
		display: grid;
		gap: 5px;
		margin-top: 10px;
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.feedback-note textarea {
		width: 100%;
		border: 1px solid var(--border);
		border-radius: 7px;
		background: var(--background);
		color: var(--foreground);
		padding: 7px;
		font: inherit;
		resize: vertical;
	}
	.feedback-error {
		margin: 6px 0;
		color: var(--destructive);
		font-size: 11px;
	}
</style>
