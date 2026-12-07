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
    <!-- 保存中に戻ると、保存で捨てられる途中の plan のダイアログを詳細の「同期…」で開けるので、終わるまで待たせる。
         disabled にすると押した後にフォーカスが外れるので、aria-disabled にする -->
    <button class="ghost icon" aria-label="戻る" aria-disabled={saving} onclick={() => saving || back()}>
      <ArrowLeft size={20} />
    </button>
    <h1>設定</h1>
  {/snippet}
  {#snippet end()}{/snippet}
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
      <div class="fields">
        <label>
          エンドポイント
          <input bind:value={remote.endpoint} placeholder="https://<アカウント ID>.r2.cloudflarestorage.com" />
          <span class="note"></span>
        </label>
        <label>
          バケット
          <input bind:value={remote.bucket} />
          <span class="note"></span>
        </label>
        <label>
          Region
          <input bind:value={remote.region} placeholder="auto" />
          <span class="hint">通常は空（auto）のままでかまいません</span>
          <span class="note"></span>
        </label>
        <label>
          アクセスキー ID
          <input bind:value={remote.accessKeyId} autocomplete="off" />
          <span class="note"></span>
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
          <span class="note"></span>
        </label>
      </div>
      <div class="actions">
        {@render result(remoteResult)}
        <button
          class="primary"
          disabled={saving}
          onclick={() => save("remote", () => SettingsService.SaveRemote($state.snapshot(remote)), (r) => (remoteResult = r))}
        >
          接続情報を保存
        </button>
      </div>
    </section>

    <section>
      <h2>この PC の名前（deviceName）</h2>
      {#if view.deviceError}<p class="error">{view.deviceError}</p>{/if}
      <div class="fields">
        <label>
          deviceName
          <input bind:value={deviceName} />
          <span class="hint">確認ダイアログで、どの PC が保存したセーブかを表すのに使います</span>
          <span class="note"></span>
        </label>
      </div>
      <div class="actions">
        {@render result(deviceResult)}
        <button
          class="primary"
          disabled={saving}
          onclick={() => save("device", () => SettingsService.SaveDeviceName(deviceName), (r) => (deviceResult = r))}
        >
          deviceName を保存
        </button>
      </div>
    </section>
  {/if}
</main>

{#snippet result(r: SaveView | null)}
  <div class="result">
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
  /* 欄の下の 1 行分の予約（.note）が欄どうしの間隔を兼ねるので、gap は詰める。登録のフォームと揃える */
  .fields {
    display: grid;
    gap: var(--space-1);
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
  .note {
    min-height: 1lh;
    font-size: var(--text-xs);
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
</style>
