<script lang="ts">
  // 登録・編集の中身。入れ物（モーダル）は呼ぶ側が持ち、onClose で外す。閉じると入力を下書きに残す
  import { onDestroy, onMount, tick, untrack, type Snippet } from "svelte";
  import { GameService } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type {
    FieldCheck,
    FormCheck,
    GameForm,
    LegacyView,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { clearDraft, failedChecks, formFailures, formPending, loadDraft, registerKey, saveDraft } from "./draft.svelte";
  import LegacyChooser from "./LegacyChooser.svelte";
  import PathField from "./PathField.svelte";

  // editGameId があれば編集にする。onRegistered と onSaved は、閉じた後に届いた応答でも呼ぶ。閉じた後に届いた失敗は、この中に
  // 出せないので formFailures に書き、開いた画面が出す。switcher は、登録のモーダルのほかの中身への入口の列で、入力の段階の
  // 上にだけ出す。引数は、登録の応答を待っているか。onLinked は、旧版のプレイ履歴を取り込んだときに呼び、詳細の総プレイ時間を
  // 読み直させる
  let {
    editGameId = "",
    focusExe = false,
    onClose,
    onSaved,
    onRegistered,
    onLinked,
    switcher,
  }: {
    editGameId?: string;
    focusExe?: boolean;
    onClose: () => void;
    onSaved?: (gameId: string) => void;
    onRegistered?: (gameId: string) => void;
    onLinked?: () => void;
    switcher?: Snippet<[boolean]>;
  } = $props();

  type PathKey = "saveFolderPath" | "exePath" | "imagePath";
  type CheckField = keyof FormCheck;

  // key は、下書き・待ち・失敗の鍵。呼ぶ側は、別のゲームを編集するときにこの部品を外して作り直すので、開いたときの値に固定する。
  // 閉じた後に届いた応答でも、呼ぶ側の状態を読まずに済む
  const key = untrack(() => editGameId);
  const isEdit = key !== registerKey;
  const draft = loadDraft(key);
  const emptyForm: GameForm = { title: "", brand: "", saveFolderPath: "", exePath: "", imagePath: "", removeImage: false };
  let form = $state<GameForm>({ ...(draft?.form ?? emptyForm) });
  // 編集の値を読み込む前は、空の欄で保存させない
  let loaded = $state(false);
  let ready = $derived(!isEdit || loaded);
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

  onMount(() => {
    if (!isEdit) return;
    GameService.LoadEdit(key)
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
    if (sameForm(f, original ?? emptyForm)) clearDraft(key);
    else saveDraft(key, { form: f, original });
    // 登録・保存のエラーを開いている間に欄を直していれば、その後の検査の結果で置き換える
    if (failedChecks.has(key) && check) failedChecks.set(key, $state.snapshot(check));
  });

  function sameForm(a: GameForm, b: GameForm): boolean {
    return (Object.keys(a) as (keyof GameForm)[]).every((k) => a[k] === b[k]);
  }

  const allTouched = { title: true, saveFolder: true, exe: true, image: true };
  const failedCheck = failedChecks.get(key);
  let check = $state<FormCheck | null>(failedCheck ?? null);
  // Go はフォーム全体を検査するので、まだ触っていない空の欄に「入れてください」を出さないよう、触った欄の結果だけを出す
  let touched = $state<Partial<Record<CheckField, boolean>>>(failedCheck ? { ...allTouched } : {});
  let checkError = $state("");
  let error = $state("");
  let busy = $state(false);

  function fieldError(field: CheckField): string {
    const c: FieldCheck | undefined = touched[field] ? check?.[field] : undefined;
    return c?.error ?? "";
  }
  // checkSeq は、検査を始めた順の番号。後から始めた検査や登録の後に届いた古い応答で、欄の文を戻さないために使う。
  // 表示に使わないので $state にしない
  let checkSeq = 0;
  // waiting は、離れたが、まだ最新の検査の応答で touched に移していない欄。古い応答として捨てた検査や失敗した検査の欄も
  // 残し、次に届いた最新の応答でまとめて出す。表示に使わないので $state にしない
  const waiting = new Set<CheckField>();

  let gameId = $state("");
  // confirm は、リモートに同じタイトルの未取り込みのゲームがあるときに Go が返した確認の文。あれば、入力の欄の代わりに出す
  let confirm = $state("");
  let backButton = $state<HTMLButtonElement>();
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
    failedChecks.delete(key);
    onClose();
  }

  // startSubmit と finishSubmit は、登録・保存の前後で、待ちと、前の登録・保存の欄ごとのエラーを入れ替える
  function startSubmit() {
    busy = true;
    formPending[key] = true;
    failedChecks.delete(key);
    error = "";
    checkError = "";
    waiting.clear();
  }

  function finishSubmit() {
    busy = false;
    delete formPending[key];
  }

  // failSubmit は、欄ごとのエラー（c）を開き直したときにも出すよう残し、閉じた後なら失敗を開いた画面（ホームの帯、詳細）に出す
  function failSubmit(message: string, c?: FormCheck) {
    if (c) failedChecks.set(key, c);
    if (closed) formFailures[key] = message;
  }

  // runCheck と pick は、登録の間は何もしない。番号を進めると、登録の応答の欄ごとのエラーを古い応答として捨ててしまう。
  // 欄を無効にするだけでは、フォーカスのある欄が無効になったときの blur で呼ばれうるので、ここでも止める
  async function runCheck(field: CheckField) {
    if (busy) return;
    waiting.add(field);
    const seq = ++checkSeq;
    try {
      const f = $state.snapshot(form);
      const c = await (isEdit ? GameService.CheckEdit(f) : GameService.CheckForm(f));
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

  async function pick(field: PathKey, checkField: CheckField, call: (current: string) => Promise<string>) {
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

  // register は、閉じた後に応答が届いても、旧版の履歴の提案とリモートの同名の確認を出さない
  // （docs/adr/2026-12-07_01-44_gui-look-and-screens.md「処理を待っている間に閉じたとき」）。confirmed は、リモートの同名の
  // 確認で「新しく登録する」を押したか
  async function register(confirmed: boolean) {
    startSubmit();
    touched = { ...allTouched };
    const seq = ++checkSeq;
    try {
      const v = await GameService.Register($state.snapshot(form), confirmed);
      if (seq === checkSeq) check = v.check;
      // 確認の後の登録が欄のエラーで止まったときは、入力の欄に戻して出す
      confirm = "";
      if (v.confirm) {
        if (closed) {
          failSubmit("リモートに同じタイトルのゲームがあるので、登録していません。「ゲームを登録」を開き直して確かめてください");
          return;
        }
        confirm = v.confirm;
        // 押した「登録」が消えてフォーカスが外れるので、取り消す側のボタンに当てる。Enter の押し直しで登録まで進まないため。
        // 無効のボタンには当たらないので、待ちを先に解く
        finishSubmit();
        await tick();
        backButton?.focus();
        return;
      }
      if (!v.gameId) {
        error = v.error;
        // 欄ごとのエラーだけのときは v.error が空なので、開き直して欄を直すよう文で伝える
        failSubmit(v.error || "登録できませんでした。「ゲームを登録」を開き直して、入力を直してください", v.check);
        if (confirmed && !closed) {
          // 確認の段階から入力の欄に戻ると、押したボタンが消えてフォーカスが外れるので、タイトルの欄に当てる
          finishSubmit();
          await tick();
          titleInput?.focus();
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
      // 旧版の履歴を選ぶ部品と「閉じる」は .after の外に並ぶので、モーダルの中身の全体から探す
      after?.parentElement?.querySelector<HTMLElement>("input, button")?.focus();
    } catch (e) {
      confirm = "";
      error = String(e);
      failSubmit("登録できませんでした: " + error);
    } finally {
      finishSubmit();
    }
  }

  // backToForm は、押した「戻る」が消えてフォーカスが外れるので、タイトルの欄に当てる
  async function backToForm() {
    confirm = "";
    await tick();
    titleInput?.focus();
  }

  async function save() {
    if (!original) return;
    startSubmit();
    touched = { title: true, exe: true, image: true };
    const seq = ++checkSeq;
    try {
      const v = await GameService.SaveEdit(key, original, $state.snapshot(form));
      if (v.saved) {
        discarded = true;
        clearDraft(key);
        onSaved?.(key);
        if (!closed) onClose();
        return;
      }
      if (seq === checkSeq) check = v.check;
      error = v.error;
      failSubmit(v.error || "保存できませんでした。「編集」を開き直して、入力を直してください", v.check);
    } catch (e) {
      error = String(e);
      failSubmit("保存できませんでした: " + error);
    } finally {
      finishSubmit();
    }
  }
</script>

{#snippet fieldNote(field?: CheckField)}
  <!-- 文がなくても 1 行分の場所を取る。検査の応答で文が出入りして、押している間にボタンがずれないため（#201）。
       この行が欄どうしの間隔を兼ねるので、検査のない欄にも置き、欄の間隔を揃える -->
  {#if field}<span class="note error">{fieldError(field)}</span>{:else}<span class="note"></span>{/if}
{/snippet}

{#if loadError}
  <p class="error">{loadError}</p>
  <div class="modal-actions"><button onclick={onClose}>閉じる</button></div>
{:else if !ready}
  <p class="hint">読み込み中…</p>
{:else if confirm}
  {@render switcher?.(busy)}
  <div class="modal-scroll">
    <p class="confirm">{confirm}</p>
  </div>
  <div class="modal-actions">
    <button bind:this={backButton} disabled={busy} onclick={backToForm}>戻る</button>
    <button class="primary" disabled={busy} onclick={() => register(true)}>{busy ? "登録中…" : "新しく登録する"}</button>
  </div>
{:else if !gameId}
  {@render switcher?.(busy)}
  <div class="modal-scroll">
    <fieldset disabled={busy}>
      <label>
        タイトル
        <!-- svelte-ignore a11y_autofocus -->
        <input bind:this={titleInput} bind:value={form.title} autofocus={!isEdit} onblur={() => runCheck("title")} />
        {@render fieldNote("title")}
      </label>
      <label>
        ブランド（任意）
        <input bind:value={form.brand} />
        {@render fieldNote()}
      </label>
      {#if isEdit}
        <div class="field">
          セーブフォルダ
          <span class="readonly">{form.saveFolderPath}</span>
          <span class="hint">セーブフォルダは編集では変えられません</span>
          {@render fieldNote()}
        </div>
      {:else}
        <PathField
          label="セーブフォルダ"
          bind:value={form.saveFolderPath}
          error={fieldError("saveFolder")}
          onblur={() => runCheck("saveFolder")}
          onpick={() => pick("saveFolderPath", "saveFolder", GameService.PickSaveFolder)}
        />
      {/if}
      <PathField
        label="実行ファイル"
        bind:value={form.exePath}
        bind:input={exeInput}
        error={fieldError("exe")}
        onblur={() => runCheck("exe")}
        onpick={() => pick("exePath", "exe", GameService.PickExe)}
      />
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
          {@render fieldNote()}
        </div>
      {/if}
      <PathField
        label={isEdit ? "新しい画像（任意）" : "画像（任意）"}
        bind:value={form.imagePath}
        hint={`PNG・JPEG・WebP で、10 MiB まで${isEdit ? "。選ぶと今の画像と差し替えます。保存するまで表示しません" : ""}`}
        error={fieldError("image")}
        onblur={() => runCheck("image")}
        onpick={() => pick("imagePath", "image", GameService.PickImage)}
      />
    </fieldset>
    {#if checkError}<p class="error">{checkError}</p>{/if}
    {#if error}<p class="error">{error}</p>{/if}
  </div>
  <div class="modal-actions">
    <button disabled={busy} onclick={cancel}>やめる</button>
    {#if isEdit}
      <button class="primary" disabled={busy} onclick={save}>{busy ? "保存中…" : "保存"}</button>
    {:else}
      <button class="primary" disabled={busy} onclick={() => register(false)}>{busy ? "登録中…" : "登録"}</button>
    {/if}
  </div>
{:else}
  <!-- 旧版の履歴を選ぶ部品は、候補の一覧（modal-scroll）とボタンの列（modal-actions）をモーダルの中身に直に並べるので、
       ここで包まない -->
  <div class="after" bind:this={after}>
    <p class="hint">登録しました</p>
    {#if warning}<p class="error">{warning}</p>{/if}
    {#if legacy && choosingLegacy}<h3>旧版のプレイ履歴の取り込み</h3>{/if}
  </div>
  {#if legacy}
    <!-- 閉じ方によらず、選んでいない分は取り込まない（仕様書 9-K1） -->
    <LegacyChooser {gameId} {legacy} onSkip={onClose} onLinked={() => {
        onLinked?.();
        showClose();
      }}
    />
  {/if}
  {#if !choosingLegacy}
    <div class="modal-actions"><button bind:this={closeButton} onclick={onClose}>閉じる</button></div>
  {/if}
{/if}

<style>
  /* 欄の下の 1 行分の予約（.note）が欄どうしの間隔を兼ねるので、gap は詰める */
  fieldset {
    display: grid;
    gap: var(--space-1);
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
  .readonly,
  .confirm {
    overflow-wrap: anywhere;
  }
  .confirm {
    margin: var(--space-3) 0 0;
  }
  .current {
    max-width: 240px;
    max-height: 135px;
    object-fit: contain;
  }
  .removed {
    opacity: 0.3;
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
  .after {
    display: grid;
    flex: none;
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
