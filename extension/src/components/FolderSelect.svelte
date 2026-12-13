<script lang="ts">
  // Folder picker (select element). value "" = unfiled.
  import type { Menu } from '../api/types';

  let { menu, value = $bindable(''), label = 'フォルダ', id }: { menu: Menu | null; value?: string; label?: string; id?: string } =
    $props();
</script>

<select {id} bind:value aria-label={label}>
  <option value="">未分類</option>
  {#each menu?.folders ?? [] as f (f.id)}
    <option value={f.id}>{f.name}</option>
  {/each}
</select>
