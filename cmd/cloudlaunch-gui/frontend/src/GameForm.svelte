<script lang="ts">
  import { tick } from "svelte";
  import { router } from "svelte-spa-router";
  import { GameService } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type {
    FieldCheck,
    FormCheck,
    GameForm,
    LegacyView,
    LinkView,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { back, gamePath, guardBack, swap } from "./nav";

  // params.id があれば編集の画面にする。onEdited は、編集を保存できたときに呼ぶ
  let {
    params,
    onEdited,
  }: { params?: { id?: string | null }; onEdited?: (gameId: string) => void } = $props();
  let editGameId = $derived(params?.id ?? "");
  // 実行ファイルが見つからないエラーから開いたときは、その欄にフォーカスを置く
  const focusExe = new URLSearchParams(router.querystring).get("focus") === "exe";

  type PathField = "saveFolderPath" | "exePath" | "imagePath";
  type CheckField = keyof FormCheck;

  let form = $state<GameForm>({
    title: "",
    brand: "",
    saveFolderPath: "",
    exePath: "",
    imagePath: "",
    removeImage: false,
  });
  // 編集の画面の値を読み込む前は、空の欄で保存させない
  let loaded = $state(false);
  let ready = $derived(!editGameId || loaded);
  let loadError = $state("");
  // original は、読み込んだときの値。Go が変えた項目だけを書くために、保存のときにそのまま返す。表示に使わないので $state にしない
  let original: GameForm | null = null;
  let hasImage = $state(false);
  let imageUrl = $state("");
  let exeInput = $state<HTMLInputElement>();

  $effect(() => {
    if (!editGameId) return;
    GameService.LoadEdit(editGameId)
      .then(async (v) => {
        if (v.error) {
          loadError = v.error;
          return;
        }
        // v.form は Wails が生成したクラスのインスタンスで、$state の proxy はクラスを包まず、「参照…」で書いた値が欄に
        // 出ない。プレーンなオブジェクトに写す。original は、欄への入力で書き換わらないよう別に写す
        form = { ...v.form };
        original = { ...v.form };
        hasImage = v.hasImage;
        imageUrl = v.imageUrl;
        loaded = true;
        if (focusExe) {
          await tick();
          exeInput?.focus();
        }
      })
      .catch((e) => (loadError = String(e)));
  });
  let check = $state<FormCheck | null>(null);
  // Go はフォーム全体を検査するので、まだ触っていない空の欄に「入れてください」を出さないよう、触った欄の結果だけを出す
  let touched = $state<Partial<Record<CheckField, boolean>>>({});
  let checkError = $state("");
  let error = $state("");
  let busy = $state(false);
  // checkSeq は、検査を始めた順の番号。後から始めた検査や登録の後に届いた古い応答で、欄の文を戻さないために使う。
  // 表示に使わないので $state にしない
  let checkSeq = 0;

  let gameId = $state("");
  let warning = $state("");
  let legacy = $state<LegacyView | null>(null);
  let selectedLegacy = $state("");
  let linkResult = $state<LinkView | null>(null);
  // 取り込みに失敗しても、選び直すか取り込まずに済ませられるよう、選ぶ表示を残す
  let choosingLegacy = $derived(!!legacy && !linkResult?.status);
  $effect(() => guardBack(() => busy || choosingLegacy, close));

  // close は、登録できた後は、登録したゲームの詳細に置き換える。履歴に登録の画面を残すと、詳細から戻ったときにまた開くため
  function close() {
    if (gameId) swap(gamePath(gameId));
    else back();
  }

  // runCheck と pick は、登録の間は何もしない。番号を進めると、登録の応答の欄ごとのエラーを古い応答として捨ててしまう。
  // 欄を無効にするだけでは、フォーカスのある欄が無効になったときの blur で呼ばれうるので、ここでも止める
  async function runCheck(field: CheckField) {
    if (busy) return;
    touched[field] = true;
    const seq = ++checkSeq;
    try {
      const f = $state.snapshot(form);
      const c = await (editGameId ? GameService.CheckEdit(f) : GameService.CheckForm(f));
      if (seq !== checkSeq) return;
      check = c;
      checkError = "";
    } catch (e) {
      if (seq === checkSeq) checkError = "入力を確かめられませんでした: " + String(e);
    }
  }

  async function pick(field: PathField, checkField: CheckField, call: (current: string) => Promise<string>) {
    if (busy) return;
    try {
      const path = await call(form[field]);
      checkError = "";
      // ダイアログを開いている間に登録を押されたら、選んだパスで登録の後の欄を書き換えない
      if (!path || busy) return;
      form[field] = path;
      runCheck(checkField);
    } catch (e) {
      checkError = "選べませんでした: " + String(e);
    }
  }

  async function register() {
    busy = true;
    error = "";
    checkError = "";
    touched = { title: true, saveFolder: true, exe: true, image: true };
    const seq = ++checkSeq;
    try {
      const v = await GameService.Register($state.snapshot(form));
      if (seq === checkSeq) check = v.check;
      if (!v.gameId) {
        error = v.error;
        return;
      }
      // gameId を先に立てると、詳細へ移るまでの間に「登録しました」の表示が一瞬出る
      if (!v.legacy && !v.warning) {
        swap(gamePath(v.gameId));
        return;
      }
      gameId = v.gameId;
      warning = v.warning;
      legacy = v.legacy;
      selectedLegacy = v.legacy?.suggested?.id ?? "";
    } catch (e) {
      error = String(e);
    } finally {
      busy = false;
    }
  }

  async function save() {
    if (!original) return;
    busy = true;
    error = "";
    checkError = "";
    touched = { title: true, exe: true, image: true };
    const seq = ++checkSeq;
    try {
      const v = await GameService.SaveEdit(editGameId, original, $state.snapshot(form));
      if (v.saved) {
        onEdited?.(editGameId);
        back();
        return;
      }
      if (seq === checkSeq) check = v.check;
      error = v.error;
    } catch (e) {
      error = String(e);
    } finally {
      busy = false;
    }
  }

  async function link() {
    busy = true;
    try {
      linkResult = await GameService.LinkLegacy(gameId, selectedLegacy);
    } catch (e) {
      linkResult = { status: "", error: String(e) };
    } finally {
      busy = false;
    }
  }
</script>

{#snippet fieldNote(field: CheckField)}
  {@const c: FieldCheck | undefined = touched[field] ? check?.[field] : undefined}
  {#if c?.error}<span class="error">{c.error}</span>{/if}
{/snippet}

<main>
  <div class="top">
    <h1>{editGameId ? "ゲームを編集" : "ゲームを登録"}</h1>
    <!-- 登録した後は、旧履歴を取り込むかを選ぶまで戻らせない。戻ると 9-K1 の提案を見ないまま終わるため -->
    <button disabled={busy || choosingLegacy} onclick={close}>← 戻る</button>
  </div>
  {#if !editGameId && !gameId}
    <!-- push にすると、登録と取り込みの画面が履歴に積まれ、戻ったときに使っていないほうの画面が開く -->
    <p class="switch">
      <button disabled={busy} onclick={() => swap("/import")}>リモートにあるゲームを取り込む</button>
    </p>
  {/if}

  {#if loadError}
    <p class="error">{loadError}</p>
  {:else if !ready}
    <p>読み込み中…</p>
  {:else if !gameId}
    <section>
      <fieldset disabled={busy}>
      <label>
        タイトル
        <input bind:value={form.title} onblur={() => runCheck("title")} />
        {@render fieldNote("title")}
      </label>
      <label>
        ブランド（任意）
        <input bind:value={form.brand} />
      </label>
      {#if editGameId}
        <div class="field">
          セーブフォルダ
          <span class="readonly">{form.saveFolderPath}</span>
          <span class="hint">セーブフォルダは編集では変えられません</span>
        </div>
      {:else}
        <label>
          セーブフォルダ
          <span class="path">
            <input bind:value={form.saveFolderPath} onblur={() => runCheck("saveFolder")} />
            <button onclick={() => pick("saveFolderPath", "saveFolder", GameService.PickSaveFolder)}>参照…</button>
          </span>
          {@render fieldNote("saveFolder")}
        </label>
      {/if}
      <label>
        実行ファイル
        <span class="path">
          <input bind:this={exeInput} bind:value={form.exePath} onblur={() => runCheck("exe")} />
          <button onclick={() => pick("exePath", "exe", GameService.PickExe)}>参照…</button>
        </span>
        <span class="hint">
          ランチャーではなく、ゲーム本体の exe を選んでください。ランチャーを選ぶと、実行中かどうかを見分けられず、遊んでいる間のセーブを同期してしまうことがあります
        </span>
        {@render fieldNote("exe")}
      </label>
      {#if hasImage}
        <div class="field">
          今の画像
          {#if imageUrl}
            <img class="current" class:removed={form.removeImage} src={imageUrl} alt="" />
          {:else}
            <span class="hint">この PC にはまだ取得していません</span>
          {/if}
          <label class="choice">
            <input type="checkbox" bind:checked={form.removeImage} />
            画像を外す
          </label>
        </div>
      {/if}
      <label>
        {editGameId ? "新しい画像（任意）" : "画像（任意）"}
        <span class="path">
          <input bind:value={form.imagePath} onblur={() => runCheck("image")} />
          <button onclick={() => pick("imagePath", "image", GameService.PickImage)}>参照…</button>
        </span>
        <span class="hint">
          PNG・JPEG・WebP で、10 MiB まで{editGameId ? "。選ぶと今の画像と差し替えます。保存するまで表示しません" : ""}
        </span>
        {@render fieldNote("image")}
      </label>
      </fieldset>
      <div class="actions">
        {#if editGameId}
          <button class="primary" disabled={busy} onclick={save}>{busy ? "保存中…" : "保存"}</button>
        {:else}
          <button class="primary" disabled={busy} onclick={register}>{busy ? "登録中…" : "登録"}</button>
        {/if}
      </div>
      {#if checkError}<p class="error">{checkError}</p>{/if}
      {#if error}<p class="error">{error}</p>{/if}
    </section>
  {:else}
    <section>
      <p class="status">登録しました</p>
      {#if warning}<p class="error">{warning}</p>{/if}
      {#if choosingLegacy && legacy}
        <h2>旧版のプレイ履歴の取り込み</h2>
        {#if legacy.suggested}
          <p>旧版のプレイ履歴に、タイトルが一致するゲームがあります。取り込みますか？</p>
        {:else}
          <p>旧版のプレイ履歴に、タイトルが一致するゲームがないか、複数あります。取り込むゲームを選ぶか、取り込まずに済ませてください。</p>
        {/if}
        <ul class="legacy">
          {#each [...(legacy.suggested ? [legacy.suggested] : []), ...legacy.candidates] as g (g.id)}
            <li>
              <label class="choice">
                <input type="radio" name="legacy" value={g.id} bind:group={selectedLegacy} />
                <span>
                  <span class="title">{g.title}</span>
                  {#if g.id === legacy.suggested?.id}<span class="badge">一致</span>{/if}
                  <span class="hint">{g.summary}（旧版の gameId: {g.id}）</span>
                </span>
              </label>
            </li>
          {/each}
        </ul>
        <div class="actions">
          <button disabled={busy} onclick={close}>取り込まない</button>
          <button class="primary" disabled={busy || !selectedLegacy} onclick={link}>取り込む</button>
        </div>
      {/if}
      {#if linkResult?.status}<p class="status">{linkResult.status}</p>{/if}
      {#if linkResult?.error}<p class="error">{linkResult.error}</p>{/if}
    </section>
  {/if}
</main>

<style>
  main {
    padding: 16px 24px 80px;
    max-width: 720px;
  }
  .top {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .switch {
    margin: 0 0 12px;
  }
  section {
    display: grid;
    gap: 12px;
    padding: 12px 16px;
    background: #fff;
    border: 1px solid #e0e0e3;
    border-radius: 8px;
  }
  h2 {
    margin: 0;
    font-size: 1.05em;
  }
  fieldset {
    display: grid;
    gap: 12px;
    margin: 0;
    padding: 0;
    border: none;
  }
  label,
  .field {
    display: grid;
    gap: 4px;
  }
  .readonly {
    padding: 4px 0;
    word-break: break-all;
  }
  .current {
    max-width: 240px;
    max-height: 135px;
    object-fit: contain;
  }
  .removed {
    opacity: 0.3;
  }
  input {
    padding: 4px 6px;
  }
  .path {
    display: flex;
    gap: 8px;
  }
  .path input {
    flex: 1;
  }
  .hint,
  .status {
    font-size: 0.875em;
    color: #6e6e73;
  }
  .error {
    color: #b3261e;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
  .primary {
    font-weight: 600;
  }
  .legacy {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    gap: 8px;
  }
  .choice {
    display: flex;
    align-items: flex-start;
    gap: 8px;
  }
  .choice > span {
    display: grid;
    gap: 2px;
  }
  .title {
    font-weight: 600;
  }
  .badge {
    font-size: 0.75em;
    color: #1d5fbf;
  }
</style>
