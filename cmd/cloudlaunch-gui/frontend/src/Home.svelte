<script lang="ts">
  import Play from "@lucide/svelte/icons/play";
  import Plus from "@lucide/svelte/icons/plus";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import Settings from "@lucide/svelte/icons/settings";
  import X from "@lucide/svelte/icons/x";
  import { formFailures, formPending, importStatus, registerKey } from "./draft.svelte";
  import { getHome } from "./home";
  import { gamePath, go } from "./nav";
  import PageHeader from "./PageHeader.svelte";
  import StatusBadge from "./StatusBadge.svelte";

  const app = getHome();
</script>

<PageHeader>
  {#snippet start()}<h1>CloudLaunch</h1>{/snippet}
  {#snippet end()}
    <button disabled={app.refreshing || !app.view} onclick={app.checkAll}>
      <RefreshCw size={16} />{app.refreshing ? "更新中…" : "更新"}
    </button>
    <!-- 登録の応答を待つ間は押せなくするが、閉じたモーダルからフォーカスを戻す先なので、disabled にしない -->
    <button class="primary" aria-disabled={!!formPending[registerKey]} onclick={app.openRegister}><Plus size={16} />ゲームを登録</button>
    <button onclick={() => go("/settings")}><Settings size={16} />設定</button>
  {/snippet}
</PageHeader>

<main>

  {#if app.view?.banner}
    <div class="banner" role="alert">{app.view.banner}</div>
  {/if}
  {#if app.removedNotice}
    <div class="banner" role="alert">{app.removedNotice}</div>
  {/if}
  <!-- 削除したゲームの分は、もう消える契機がないので出さない -->
  {#each Object.entries(app.recordErrors).filter(([id]) => app.view?.games.some((g) => g.id === id)) as [gameId, message] (gameId)}
    <div class="banner failure error" role="alert"><X size={16} /><span>{message}</span></div>
  {/each}
  {#if formFailures[registerKey]}
    <div class="banner failure error" role="alert"><X size={16} /><span>{formFailures[registerKey]}</span></div>
  {/if}
  {#if importStatus.failure}
    <div class="banner failure error" role="alert"><X size={16} /><span>{importStatus.failure}</span></div>
  {/if}
  {#if app.view?.settingsNotice}
    <div class="banner settings-notice" role="alert">
      <span>{app.view.settingsNotice}</span>
      <button onclick={() => go("/settings")}>設定を開く</button>
    </div>
  {/if}

  {#if app.refreshError}<p class="error">{app.refreshError}</p>{/if}
  {#if app.loadError}
    <p class="error">一覧を読み込めませんでした: {app.loadError}</p>
  {:else if app.view === null}
    <p>読み込み中…</p>
  {:else if app.view.games.length === 0}
    <p>登録したゲームはありません</p>
  {:else}
    <ul class="games">
      {#each app.view.games as game (game.id)}
        {@const card = app.cards[game.id]}
        {@const transfer = app.transfers[game.id]}
        {@const playing = app.isPlaying(game.id)}
        {@const checking = app.isChecking(game.id)}
        <li>
          <!-- button の中に置けるのは phrasing content だけなので、div ではなく span を使う -->
          <button class="card" onclick={() => go(gamePath(game.id))}>
            <span class="art">
              {#if game.imageUrl}
                <img class="thumb" src={game.imageUrl} alt="" />
              {:else}
                <span class="thumb"></span>
              {/if}
              {#if transfer}<progress max="100" value={transfer.progress?.percent ?? 0}></progress>{/if}
            </span>
            <span class="body">
              <span class="title">{game.title}</span>
              <!-- 判定の説明・エラーの文言・ファイルの数は詳細と転送の帯に出し、カードには出さない -->
              <span class="foot">
                <span class="brand">{game.brand}</span>
                <StatusBadge badge={card?.badge} {checking} {playing} {transfer} />
              </span>
            </span>
          </button>
          <!-- button の中に button は置けないので、カードの外に置いて画像の全体に重ねる。押しても受け付けない間は出さず、
               画像を押すと詳細へ移る。全ゲームの確認を待つ間は、起動がその確認を打ち切るので出す -->
          {#if !playing && !transfer && !app.checking[game.id]}
            <button
              class="launch"
              aria-label={`${game.title} を起動`}
              aria-disabled={!!app.launching[game.id] || app.isLaunching(game.id)}
              onclick={() => app.launch(game.id)}><span class="launch-icon"><Play size={28} fill="currentColor" /></span></button
            >
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</main>

<style>
  main {
    padding: var(--space-5) var(--space-6);
  }
  .banner {
    margin-bottom: var(--space-4);
    padding: var(--space-3) var(--space-4);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-field);
  }
  /* アイコンは 1 行目の文字の高さに揃える。失敗の文は長く、折り返すことがあるため */
  .failure {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
  }
  .failure :global(svg) {
    flex-shrink: 0;
    margin-top: calc((1lh - 16px) / 2);
  }
  .settings-notice {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .games {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: var(--space-5);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .games li {
    position: relative;
  }
  /* 当たり判定は画像の全体にする。カードの枠の内側に、画像と同じ縦横比で重ねる。
     ポインタを載せるか、キーボードで当てたときだけ、画像を暗くして中央に半透明の再生のアイコンを出す。
     画像の上に主ボタンの色の面を置くと、絵より目立って浮くので、文字も primary も使わない */
  .launch {
    position: absolute;
    top: 1px;
    left: 1px;
    right: 1px;
    aspect-ratio: 11 / 8;
    min-height: 0;
    padding: 0;
    background: transparent;
    border: none;
    border-radius: var(--radius-box) var(--radius-box) 0 0;
    box-shadow: none;
  }
  .launch:hover:not([aria-disabled="true"]),
  .launch:focus-visible {
    background: var(--color-backdrop);
  }
  .launch:focus-visible {
    outline-offset: -2px;
  }
  .launch-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 56px;
    height: 56px;
    color: var(--color-text);
    background: color-mix(in oklch, var(--color-surface) 75%, transparent);
    border-radius: var(--radius-full);
    box-shadow: var(--shadow-md);
    opacity: 0;
    transition: opacity 0.15s;
  }
  /* 再生の三角は重心が左に寄って見えるので、少し右へずらす。
     半透明の色で塗ると線と塗りの重なりが濃くなって輪郭が出るので、不透明の色で描いて全体を薄くする */
  .launch-icon :global(svg) {
    margin-left: 3px;
    opacity: 0.55;
  }
  .launch:hover .launch-icon,
  .launch:focus-visible .launch-icon {
    opacity: 1;
  }
  /* 画像に載せている間も、カードに載せたときの見た目を保つ */
  .games li:has(.launch:hover) .card {
    background: var(--color-surface);
    border-color: var(--color-border);
    box-shadow: var(--shadow-md);
  }
  .card {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    justify-content: flex-start;
    gap: 0;
    width: 100%;
    height: 100%;
    padding: 0;
    text-align: left;
    border-radius: var(--radius-box);
    overflow: hidden;
  }
  .card:hover:not(:disabled) {
    background: var(--color-surface);
    border-color: var(--color-border);
    box-shadow: var(--shadow-md);
  }
  .art {
    position: relative;
    display: block;
  }
  /* カードが列の幅に合わせて伸びても、画像の縦横比は変えない */
  .thumb {
    display: block;
    width: 100%;
    aspect-ratio: 11 / 8;
    object-fit: cover;
    background: var(--color-bg);
  }
  /* 転送中は、カードの高さを変えないよう、画像の下の縁に重ねる */
  progress {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    width: 100%;
    height: 3px;
    border-radius: 0;
  }
  .body {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: var(--space-1);
    min-width: 0;
    padding: var(--space-3);
    overflow-wrap: anywhere;
  }
  .title {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    font-weight: 600;
  }
  /* バッジの有無でカードの高さが変わらないよう、行の高さをバッジに合わせて取っておく。
     タイトルの行数が違っても同じ段のカードで揃うよう、カードの下端に寄せる */
  .foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    min-height: 24px;
    margin-top: auto;
  }
  .brand {
    min-width: 0;
    overflow: hidden;
    font-size: var(--text-xs);
    color: var(--color-muted);
    white-space: nowrap;
    text-overflow: ellipsis;
  }
</style>
