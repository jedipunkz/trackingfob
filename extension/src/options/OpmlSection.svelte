<script lang="ts">
  import { ApiError, describeError } from '../api/errors';
  import { OPML_MAX_BYTES, type OpmlImportResponse } from '../api/types';
  import { api } from '../lib/rpc';

  let file = $state<File | null>(null);
  let busy = $state(false);
  let result = $state<OpmlImportResponse | null>(null);
  let message = $state('');

  function onFile(e: Event): void {
    file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
    result = null;
    message = '';
  }

  async function importOpml(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!file) return;
    if (file.size > OPML_MAX_BYTES) {
      message = 'ファイルが大きすぎます (上限 2 MiB)。';
      return;
    }
    busy = true;
    message = '';
    result = null;
    try {
      result = await api.importOpml(await file.text());
    } catch (err) {
      message = err instanceof ApiError && err.status === 413 ? 'ファイルが大きすぎます (上限 2 MiB)。' : describeError(err);
    } finally {
      busy = false;
    }
  }

  async function exportOpml(): Promise<void> {
    busy = true;
    message = '';
    try {
      const xml = await api.exportOpml();
      const blob = new Blob([xml], { type: 'text/x-opml' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `trackingfob-${new Date().toISOString().slice(0, 10)}.opml`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 10_000);
    } catch (err) {
      message = describeError(err);
    } finally {
      busy = false;
    }
  }
</script>

<section id="opml" aria-labelledby="opml-title">
  <h2 id="opml-title">OPML</h2>
  <form class="row wrap" onsubmit={importOpml}>
    <label for="opml-file">インポート</label>
    <input id="opml-file" type="file" accept=".opml,.xml,text/x-opml,application/xml,text/xml" onchange={onFile} />
    <button type="submit" disabled={busy || !file}>インポート</button>
  </form>
  <p class="muted small">フィードの初回取得はインポート後にサーバーで順次行われます (最大 2 MiB)。</p>
  {#if result}
    <div role="status">
      <p class="success">{result.imported} 件を追加、{result.skipped} 件をスキップしました。</p>
      {#if result.errors.length > 0}
        <details>
          <summary>{result.errors.length} 件のエラー</summary>
          <ul>
            {#each result.errors as err, i (i)}<li>{err}</li>{/each}
          </ul>
        </details>
      {/if}
    </div>
  {/if}
  <div class="row export">
    <span>エクスポート</span>
    <button onclick={exportOpml} disabled={busy}>OPML をダウンロード</button>
  </div>
  {#if message}<p class="error" role="alert">{message}</p>{/if}
</section>

<style>
  .wrap {
    flex-wrap: wrap;
  }
  .small {
    font-size: 12px;
  }
  .export {
    margin-top: 12px;
  }
</style>
