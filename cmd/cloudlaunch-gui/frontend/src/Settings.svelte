<script lang="ts">
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import { SettingsService } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type { SaveView, SettingsView } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { back, guardBack } from "./nav";
  import PageHeader from "./PageHeader.svelte";

  // onSaved は、保存できるたびに呼ぶ。保存すると Go は確認済みの plan を捨てる
  let { onSaved }: { onSaved: () => void } = $props();

  type Section = "remote" | "device";

  let view = $state<SettingsView | null>(null);
  let loadError = $state("");
  let remote = $state({ endpoint: "", region: "", bucket: "", accessKeyId: "", secretAccessKey: "" });
  let deviceName = $state("");
  let remoteResult = $state<SaveView | null>(null);
  let deviceResult = $state<SaveView | null>(null);
  let saving = $state(false);
  $effect(() => guardBack(() => saving));
  let openingLogs = $state(false);
  let logsError = $state("");

  async function openLogs() {
    openingLogs = true;
    logsError = "";
    try {
      logsError = (await SettingsService.OpenLogs()).error;
    } catch (e) {
      logsError = String(e);
    } finally {
      openingLogs = false;
    }
  }

  // load は、入力欄のうち sections の欄だけを読んだ値に揃える。片方を保存した後に、もう片方の入力中の値を消さないため。
  // 読めなければ、そのエラーを投げる
  async function load(sections: Section[]) {
    const v = await SettingsService.Load();
    view = v;
    if (sections.includes("remote")) {
      remote = { endpoint: v.endpoint, region: v.region, bucket: v.bucket, accessKeyId: v.accessKeyId, secretAccessKey: "" };
    }
    if (sections.includes("device")) deviceName = v.deviceName;
  }
  load(["remote", "device"]).catch((e) => (loadError = String(e)));

  async function save(section: Section, call: () => Promise<SaveView>, setResult: (r: SaveView) => void) {
    saving = true;
    let r: SaveView;
    try {
      r = await call();
      if (!r.error) {
        onSaved();
        // 読み直せなくても保存はできているので、フォームを残して、結果の下に出す
        await load([section]).catch((e) => (r = { ...r, error: "保存した値を読み直せませんでした: " + String(e) }));
      }
    } catch (e) {
      r = { status: "", error: String(e) };
    } finally {
      saving = false;
    }
    setResult(r);
  }
</script>

<PageHeader>
  {#snippet start()}
    <!-- 保存中に戻ると、保存で捨てられる途中の plan のダイアログを詳細の「同期…」で開けるので、終わるまで待たせる -->
    <button class="ghost icon" aria-label="戻る" aria-disabled={saving} onclick={() => saving || back()}>
      <ArrowLeft size={20} />
    </button>
    <h1>設定</h1>
  {/snippet}
</PageHeader>

<main>
  {#if loadError}
    <p class="error">設定を読み込めませんでした: {loadError}</p>
  {:else if view === null}
    <p class="hint">読み込み中…</p>
  {:else}
    <section>
      <h2>R2 の接続情報</h2>
      {#if view.remoteError}<p class="error">{view.remoteError}</p>{/if}
      <!-- 保存の後に読み直した値で欄を置き換えるので、保存中に打った値が黙って消えないよう、欄を止める -->
      <fieldset disabled={saving}>
        <label>
          エンドポイント
          <input bind:value={remote.endpoint} placeholder="https://<アカウント ID>.r2.cloudflarestorage.com" />
        </label>
        <label>
          バケット
          <input bind:value={remote.bucket} />
        </label>
        <label>
          Region
          <input bind:value={remote.region} placeholder="auto" />
          <span class="hint">通常は空（auto）のままでかまいません</span>
        </label>
        <label>
          アクセスキー ID
          <input bind:value={remote.accessKeyId} autocomplete="off" />
        </label>
        <label>
          シークレットアクセスキー
          <input
            type="password"
            bind:value={remote.secretAccessKey}
            autocomplete="off"
            placeholder={view.secretSaved ? "保存済み（変えるときだけ入れる）" : ""}
          />
          {#if view.secretSaved}
            <span class="hint">アクセスキー ID を変えるときは、シークレットも入れてください</span>
          {/if}
        </label>
      </fieldset>
      <div class="actions">
        {@render result(remoteResult)}
        <!-- disabled にすると、押したボタンからフォーカスが外れ、保存の後に Tab が文書の先頭からになる -->
        <button
          class="primary"
          aria-disabled={saving}
          onclick={() =>
            saving || save("remote", () => SettingsService.SaveRemote($state.snapshot(remote)), (r) => (remoteResult = r))}
        >
          接続情報を保存
        </button>
      </div>
    </section>

    <section>
      <h2>この PC の名前（deviceName）</h2>
      {#if view.deviceError}<p class="error">{view.deviceError}</p>{/if}
      <fieldset disabled={saving}>
        <label>
          deviceName
          <input bind:value={deviceName} />
          <span class="hint">確認ダイアログで、どの PC が保存したセーブかを表すのに使います</span>
        </label>
      </fieldset>
      <div class="actions">
        {@render result(deviceResult)}
        <button
          class="primary"
          aria-disabled={saving}
          onclick={() => saving || save("device", () => SettingsService.SaveDeviceName(deviceName), (r) => (deviceResult = r))}
        >
          deviceName を保存
        </button>
      </div>
    </section>
  {/if}

  <!-- 設定を読み込めなかったときこそログを見たいので、読み込みの成否によらず出す。開く操作は読み込みに頼らない -->
  <section aria-labelledby="logs-heading">
    <h2 id="logs-heading">ログ</h2>
    {#if view}<p class="log-path">{view.logPath}</p>{/if}
    <span class="hint">不具合を報告するときは、このファイルを添えてください</span>
    <div class="actions">
      <button disabled={openingLogs} onclick={openLogs}>ログのフォルダを開く</button>
    </div>
    {#if logsError}<p class="error">{logsError}</p>{/if}
  </section>
</main>

{#snippet result(r: SaveView | null)}
  <div class="result" role="status">
    {#if r?.status}<p class="hint">{r.status}</p>{/if}
    {#if r?.error}<p class="error">{r.error}</p>{/if}
  </div>
{/snippet}

<style>
  main {
    display: grid;
    gap: var(--space-5);
    max-width: 640px;
    margin: 0 auto;
    padding: var(--space-5) var(--space-6);
  }
  .icon {
    flex-shrink: 0;
    width: 36px;
    padding: 0;
  }
  section {
    display: grid;
    gap: var(--space-3);
    padding: var(--space-5);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-box);
    box-shadow: var(--shadow-sm);
  }
  h2 {
    margin: 0;
    font-size: var(--text-md);
  }
  p {
    margin: 0;
  }
  fieldset {
    display: grid;
    gap: var(--space-5);
    min-width: 0;
    margin: 0;
    padding: 0;
    border: none;
  }
  label {
    display: grid;
    gap: var(--space-1);
    min-width: 0;
  }
  .hint {
    font-size: var(--text-xs);
    color: var(--color-muted);
  }
  .actions {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }
  .result {
    flex: 1;
    min-width: 0;
  }
  .actions button {
    flex-shrink: 0;
  }
  .log-path {
    margin: 0;
    font-size: var(--text-sm);
    overflow-wrap: anywhere;
  }
</style>
