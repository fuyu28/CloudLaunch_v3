<script lang="ts">
  // 登録・取り込みの後に、未紐付けの旧履歴から取り込むゲームを選ばせる（仕様書 9-K1・9-K2）。登録の画面と取り込みの結果の
  // 段階で、出し方を揃えるために分けた
  import { untrack } from "svelte";
  import { GameService } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type { LegacyView, LinkView } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";

  // legacy は、まとめて取り込んだときに、ほかのゲームへ取り込んだ旧ゲームを親が除いて渡し直す。busy は、取り込みの間に親が
  // 区画を閉じないよう、親に返す。section は、取り込みの結果の段階のように、モーダルの中に区画をいくつも並べるときに立てる。
  // 立てると、候補の一覧とボタンの列をモーダルの 3 段（modal-scroll・modal-actions）に載せず、親のスクロールの中に置く
  let {
    gameId,
    legacy,
    busy = $bindable(false),
    section = false,
    onSkip,
    onLinked,
  }: {
    gameId: string;
    legacy: LegacyView;
    busy?: boolean;
    section?: boolean;
    onSkip: () => void;
    onLinked: (legacyGameId: string) => void;
  } = $props();

  let options = $derived([...(legacy.suggested ? [legacy.suggested] : []), ...legacy.candidates]);
  // 提案は開いたときに選んでおき、その後に legacy が渡し直されても選び直さない
  let picked = $state(untrack(() => legacy.suggested?.id ?? ""));
  // 選んでいた旧ゲームが選択肢から除かれたら、選んでいないことにする
  let selected = $derived(options.some((o) => o.id === picked) ? picked : "");
  let linkResult = $state<LinkView | null>(null);
  // 取り込みに失敗しても、選び直すか取り込まずに済ませられるよう、選ぶ表示を残す
  let choosing = $derived(!linkResult?.status);

  async function link() {
    const legacyGameId = selected;
    busy = true;
    try {
      linkResult = await GameService.LinkLegacy(gameId, legacyGameId);
    } catch (e) {
      linkResult = { status: "", error: String(e) };
    } finally {
      busy = false;
    }
    if (linkResult.status) onLinked(legacyGameId);
  }
</script>

{#if choosing}
  {#if legacy.suggested}
    <p>旧版のプレイ履歴に、タイトルが一致するゲームがあります。取り込みますか？</p>
  {:else}
    <p>旧版のプレイ履歴に、タイトルが一致するゲームがないか、複数あります。取り込むゲームを選ぶか、取り込まずに済ませてください。</p>
  {/if}
  <!-- modal-scroll と modal-actions は、登録のモーダルで、候補の一覧だけをスクロールさせてボタンを下に固定する -->
  <ul class={["legacy", !section && "modal-scroll"]}>
    {#each options as g (g.id)}
      <li>
        <label class="choice">
          <input type="radio" name={`legacy-${gameId}`} value={g.id} bind:group={picked} />
          <span>
            <span class="title">{g.title}</span>
            {#if g.id === legacy.suggested?.id}<span class="badge">一致</span>{/if}
            <span class="hint">{g.summary}（旧版の gameId: {g.id}）</span>
          </span>
        </label>
      </li>
    {/each}
  </ul>
{/if}
{#if linkResult?.status}<p class="status">{linkResult.status}</p>{/if}
{#if linkResult?.error}<p class="error">{linkResult.error}</p>{/if}
{#if choosing}
  <div class={["actions", !section && "modal-actions"]}>
    <button disabled={busy} onclick={onSkip}>取り込まない</button>
    <button class="primary" disabled={busy || !selected} onclick={link}>取り込む</button>
  </div>
{/if}

<style>
  .legacy {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    gap: var(--space-2);
  }
  .choice {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
  }
  .choice > span {
    display: grid;
    gap: var(--space-1);
  }
  .title {
    font-weight: 600;
  }
  .badge {
    font-size: var(--text-xs);
    font-weight: 600;
  }
  .hint,
  .status {
    font-size: var(--text-xs);
    color: var(--color-muted);
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
  }
</style>
