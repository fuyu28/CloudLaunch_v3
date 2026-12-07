<script lang="ts">
  // 登録・編集の中身。入れ物（モーダル）は呼ぶ側が持ち、onClose で外す。閉じると入力を下書きに残す
  import { onDestroy, onMount, tick, untrack } from "svelte";
  import { GameService } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type {
    FieldCheck,
    FormCheck,
    GameForm,
    LegacyView,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { clearDraft, formFailures, loadDraft, formPending, saveDraft } from "./draft.svelte";
  import LegacyChooser from "./LegacyChooser.svelte";

  // editGameId があれば編集にする。onRegistered と onSaved は、閉じた後に届いた応答でも呼ぶ。閉じた後に届いた失敗は、この中に
  // 出せないので formFailures に書き、開いた画面が出す
  let {
    editGameId = "",
    focusExe = false,
    onClose,
    onSaved,
    onRegistered,
    onImport,
  }: {
    editGameId?: string;
    focusExe?: boolean;
    onClose: () => void;
    onSaved?: (gameId: string) => void;
    onRegistered?: (gameId: string) => void;
    onImport?: () => void;
  } = $props();

  type PathField = "saveFolderPath" | "exePath" | "imagePath";
  type CheckField = keyof FormCheck;

  // key は、下書き・待ち・失敗の鍵。呼ぶ側は、別のゲームを編集するときにこの部品を外して作り直すので、開いたときの値に固定する。
  // 閉じた後に届いた応答でも、呼ぶ側の状態を読まずに済む
  const key = untrack(() => editGameId);
  const draft = loadDraft(key);
  const emptyForm: GameForm = { title: "", brand: "", saveFolderPath: "", exePath: "", imagePath: "", removeImage: false };
  let form = $state<GameForm>({ ...(draft?.form ?? emptyForm) });
  // 編集の値を読み込む前は、空の欄で保存させない
  let loaded = $state(false);
  let ready = $derived(!editGameId || loaded);
  let loadError = $state("");
  // original は、読み込んだときの値。Go が変えた項目だけを書くために、保存のときにそのまま返す。表示に使わないので $state にしない
  let original: GameForm | null = draft?.original ?? null;
  let hasImage = $state(false);
  let imageUrl = $state("");
  let titleInput = $state<HTMLInputElement>();
  let exeInput = $state<HTMLInputElement>();
  // discarded は、下書きを残さないか。やめたときと、登録・保存が終わったときに立てる。表示に使わないので $state にしない
  let discarded = false;
  // closed は、外された後か。登録・保存の応答が閉じた後に届いたら、この中に出さずに呼ぶ側へ渡す
  let closed = false;
  // keepCheck は、登録・保存で返った欄ごとのエラーを、閉じても下書きに残すか。入力を変えずに閉じても、直していない欄のエラーを
  // 次に開いたときに出す。表示に使わないので $state にしない
  let keepCheck = !!draft?.check;

  onMount(() => {
    if (!editGameId) return;
    GameService.LoadEdit(editGameId)
      .then(async (v) => {
        if (v.error) {
          loadError = v.error;
          return;
        }
        // v.form は Wails が生成したクラスのインスタンスで、$state の proxy はクラスを包まず、「参照…」で書いた値が欄に
        // 出ない。プレーンなオブジェクトに写す。下書きがあれば、下書きの入力と、そのとき読み込んだ original を使う
        if (!draft) {
          form = { ...v.form };
          original = { ...v.form };
        }
        hasImage = v.hasImage;
        imageUrl = v.imageUrl;
        loaded = true;
        // 開いた時点では欄がなく、モーダルの最初の操作へのフォーカスが当たっていないので、読み込んでから当てる
        await tick();
        (focusExe ? exeInput : titleInput)?.focus();
      })
      .catch((e) => (loadError = String(e)));
  });

  // 何も変えずに閉じたときは、下書きを残さない。残すと、次に開いたときに、読み込んだ新しい値ではなく古い値と original を使い、
  // ほかの PC から同期された値が欄に出ないため
  onDestroy(() => {
    closed = true;
    if (discarded || !ready) return;
    const f = $state.snapshot(form);
    if (keepCheck && check) saveDraft(key, { form: f, original, check: $state.snapshot(check) });
    else if (sameForm(f, original ?? emptyForm)) clearDraft(key);
    else saveDraft(key, { form: f, original });
  });

  function sameForm(a: GameForm, b: GameForm): boolean {
    return (Object.keys(a) as (keyof GameForm)[]).every((k) => a[k] === b[k]);
  }

  // failAfterClose は、閉じた後に届いた失敗を、開いた画面に出し、欄ごとのエラーは開き直したときに出すよう下書きに残す。
  // sent は送った入力で、何も変えずに閉じて下書きがないときに、それを下書きにする
  function failAfterClose(message: string, sent: GameForm, c?: FormCheck) {
    formFailures[key] = message;
    if (!c) return;
    saveDraft(key, { ...(loadDraft(key) ?? { form: sent, original }), check: c });
  }

  const allTouched = { title: true, saveFolder: true, exe: true, image: true };
  let check = $state<FormCheck | null>(draft?.check ?? null);
  // Go はフォーム全体を検査するので、まだ触っていない空の欄に「入れてください」を出さないよう、触った欄の結果だけを出す
  let touched = $state<Partial<Record<CheckField, boolean>>>(draft?.check ? { ...allTouched } : {});
  let checkError = $state("");
  let error = $state("");
  let busy = $state(false);
  // checkSeq は、検査を始めた順の番号。後から始めた検査や登録の後に届いた古い応答で、欄の文を戻さないために使う。
  // 表示に使わないので $state にしない
  let checkSeq = 0;
  // waiting は、離れたが、まだ最新の検査の応答で touched に移していない欄。古い応答として捨てた検査や失敗した検査の欄も
  // 残し、次に届いた最新の応答でまとめて出す。表示に使わないので $state にしない
  const waiting = new Set<CheckField>();

  let gameId = $state("");
  let warning = $state("");
  let legacy = $state<LegacyView | null>(null);
  let linked = $state(false);
  let choosingLegacy = $derived(!!legacy && !linked);
  let after = $state<HTMLElement>();
  let closeButton = $state<HTMLButtonElement>();

  // 押した「取り込む」が消えてフォーカスが外れるので、「閉じる」に当てる
  async function showClose() {
    linked = true;
    await tick();
    closeButton?.focus();
  }

  function cancel() {
    discarded = true;
    clearDraft(key);
    onClose();
  }

  // runCheck と pick は、登録の間は何もしない。番号を進めると、登録の応答の欄ごとのエラーを古い応答として捨ててしまう。
  // 欄を無効にするだけでは、フォーカスのある欄が無効になったときの blur で呼ばれうるので、ここでも止める
  async function runCheck(field: CheckField) {
    if (busy) return;
    waiting.add(field);
    const seq = ++checkSeq;
    try {
      const f = $state.snapshot(form);
      const c = await (editGameId ? GameService.CheckEdit(f) : GameService.CheckForm(f));
      if (seq !== checkSeq) return;
      // touched は応答と一緒に立てる。呼ぶ前に立てると、前の検査の古い結果が離れた瞬間に出て画面の高さが変わり、
      // 押しているボタンがずれて押下が失われる（#201）
      for (const w of waiting) touched[w] = true;
      waiting.clear();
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

  // register は、閉じた後に応答が届いても、旧版の履歴の提案を出さない
  // （docs/adr/2026-12-07_01-44_gui-look-and-screens.md「処理を待っている間に閉じたとき」）
  async function register() {
    busy = true;
    formPending[key] = true;
    error = "";
    checkError = "";
    touched = { ...allTouched };
    waiting.clear();
    const seq = ++checkSeq;
    const sent = $state.snapshot(form);
    try {
      const v = await GameService.Register(sent);
      if (seq === checkSeq) check = v.check;
      if (!v.gameId) {
        error = v.error;
        keepCheck = true;
        // 欄ごとのエラーだけのときは v.error が空なので、開き直して欄を直すよう文で伝える
        if (closed) {
          failAfterClose(v.error || "登録できませんでした。「ゲームを登録」を開き直して、入力を直してください", sent, v.check);
        }
        return;
      }
      discarded = true;
      clearDraft(key);
      onRegistered?.(v.gameId);
      if (closed) return;
      if (!v.legacy && !v.warning) {
        onClose();
        return;
      }
      gameId = v.gameId;
      warning = v.warning;
      legacy = v.legacy;
      // 押した「登録」が消えてフォーカスが外れるので、次の段階の最初の操作に当てる
      await tick();
      after?.querySelector<HTMLElement>("input, button")?.focus();
    } catch (e) {
      error = String(e);
      if (closed) failAfterClose("登録できませんでした: " + error, sent);
    } finally {
      busy = false;
      delete formPending[key];
    }
  }

  async function save() {
    if (!original) return;
    busy = true;
    formPending[key] = true;
    error = "";
    checkError = "";
    touched = { title: true, exe: true, image: true };
    waiting.clear();
    const seq = ++checkSeq;
    const sent = $state.snapshot(form);
    try {
      const v = await GameService.SaveEdit(key, original, sent);
      if (v.saved) {
        discarded = true;
        clearDraft(key);
        onSaved?.(key);
        if (!closed) onClose();
        return;
      }
      if (seq === checkSeq) check = v.check;
      error = v.error;
      keepCheck = true;
      if (closed) {
        failAfterClose(v.error || "保存できませんでした。「編集」を開き直して、入力を直してください", sent, v.check);
      }
    } catch (e) {
      error = String(e);
      if (closed) failAfterClose("保存できませんでした: " + error, sent);
    } finally {
      busy = false;
      delete formPending[key];
    }
  }
</script>

{#snippet fieldNote(field: CheckField)}
  {@const c: FieldCheck | undefined = touched[field] ? check?.[field] : undefined}
  <!-- 文がなくても 1 行分の場所を取る。検査の応答で文が出入りして、押している間にボタンがずれないため（#201） -->
  <span class="note error">{c?.error ?? ""}</span>
{/snippet}

{#if loadError}
  <p class="error">{loadError}</p>
  <div class="actions"><button onclick={onClose}>閉じる</button></div>
{:else if !ready}
  <p class="hint">読み込み中…</p>
{:else if !gameId}
  {#if !editGameId}
    <!-- 取り込みがページのままの間は、モーダルを閉じて（下書きは残す）取り込みのページへ移る -->
    <p class="switch">
      <button class="ghost" disabled={busy} onclick={onImport}>リモートにあるゲームを取り込む</button>
    </p>
  {/if}
  <fieldset disabled={busy}>
    <label>
      タイトル
      <!-- svelte-ignore a11y_autofocus -->
      <input bind:this={titleInput} bind:value={form.title} autofocus={!editGameId} onblur={() => runCheck("title")} />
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
  {#if checkError}<p class="error">{checkError}</p>{/if}
  {#if error}<p class="error">{error}</p>{/if}
  <div class="actions">
    <button disabled={busy} onclick={cancel}>やめる</button>
    {#if editGameId}
      <button class="primary" disabled={busy} onclick={save}>{busy ? "保存中…" : "保存"}</button>
    {:else}
      <button class="primary" disabled={busy} onclick={register}>{busy ? "登録中…" : "登録"}</button>
    {/if}
  </div>
{:else}
  <div class="after" bind:this={after}>
    <p class="hint">登録しました</p>
    {#if warning}<p class="error">{warning}</p>{/if}
    {#if legacy}
      {#if choosingLegacy}<h3>旧版のプレイ履歴の取り込み</h3>{/if}
      <!-- 閉じ方によらず、選んでいない分は取り込まない（仕様書 9-K1） -->
      <LegacyChooser {gameId} {legacy} onSkip={onClose} onLinked={showClose} />
    {/if}
    {#if !choosingLegacy}
      <div class="actions"><button bind:this={closeButton} onclick={onClose}>閉じる</button></div>
    {/if}
  </div>
{/if}

<style>
  .switch {
    margin: 0;
  }
  .switch button {
    padding-inline: 0;
  }
  fieldset {
    display: grid;
    gap: var(--space-3);
    min-width: 0;
    margin: var(--space-3) 0 0;
    padding: 0;
    border: none;
  }
  label,
  .field {
    display: grid;
    gap: var(--space-1);
    min-width: 0;
  }
  .readonly {
    overflow-wrap: anywhere;
  }
  .current {
    max-width: 240px;
    max-height: 135px;
    object-fit: contain;
  }
  .removed {
    opacity: 0.3;
  }
  .path {
    display: flex;
    gap: var(--space-2);
  }
  .path input {
    flex: 1;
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
  .choice {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
    margin-top: var(--space-4);
  }
  .after {
    display: grid;
    gap: var(--space-3);
  }
  .after p,
  h3 {
    margin: 0;
  }
  h3 {
    font-size: var(--text-md);
  }
</style>
