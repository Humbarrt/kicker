<script lang="ts">
	import { t, type Key } from '#lib/i18n.svelte.ts';
	import { theme, themes, type Theme } from '#lib/theme.svelte.ts';
</script>

<select class="input w-auto" aria-label={t('theme.label')} data-testid="theme" value={theme.choice}
	onchange={(e) => theme.set(e.currentTarget.value as Theme)}>
	{#each themes as th (th)}<option value={th}>{t(('theme.' + th) as Key)}</option>{/each}
</select>
