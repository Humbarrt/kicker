<script lang="ts">
	// Table settings (spec 02 §13, D17) and the texts of the side displays (spec 12 §3.2). Admins only.
	import { t } from '#lib/i18n.svelte.ts';
	import TableSettingsForm from '#lib/components/TableSettingsForm.svelte';
	import DisplayTextsForm from '#lib/components/DisplayTextsForm.svelte';
</script>

<h1 class="h1 mb-4">{t('set.title')}</h1>
<TableSettingsForm />
<div class="mt-6"><DisplayTextsForm /></div>
