<script lang="ts">
  // 登録・取り込みの後に、未紐付けの旧履歴から取り込むゲームを選ばせる（仕様書 9-K1・9-K2）。登録の画面と取り込みの結果の
  // 段階で、出し方を揃えるために分けた
  import { untrack } from "svelte";
  import { GameService } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type { LegacyView, LinkView } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";

  let {
    gameId,
    legacy,
    onSkip,
    onLinked,
  }: { gameId: string; legacy: LegacyView; onSkip: () => void; onLinked: () => void } = $props();

  // 選択肢は開いたときから変わらないので、初めの値だけを使う
  let selected = $state(untrack(() => legacy.suggested?.id ?? ""));
  let busy = $state(false);
  let linkResult = $state<LinkView | null>(null);
  // 取り込みに失敗しても、選び直すか取り込まずに済ませられるよう、選ぶ表示を残す
  let choosing = $derived(!linkResult?.status);

  async function link() {
    busy = true;
    try {
      linkResult = await GameService.LinkLegacy(gameId, selected);
    } catch (e) {
      linkResult = { status: "", error: String(e) };
    } finally {
      busy = false;
    }
    if (linkResult.status) onLinked();
  }
</script>

{#if choosing}
  {#if legacy.suggested}
    <p>旧版のプレイ履歴に、タイトルが一致するゲームがあります。取り込みますか？</p>
  {:else}
    <p>旧版のプレイ履歴に、タイトルが一致するゲームがないか、複数あります。取り込むゲームを選ぶか、取り込まずに済ませてください。</p>
  {/if}
  <ul class="legacy">
    {#each [...(legacy.suggested ? [legacy.suggested] : []), ...legacy.candidates] as g (g.id)}
      <li>
        <label class="choice">
          <input type="radio" name={`legacy-${gameId}`} value={g.id} bind:group={selected} />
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
    <button disabled={busy} onclick={onSkip}>取り込まない</button>
    <button class="primary" disabled={busy || !selected} onclick={link}>取り込む</button>
  </div>
{/if}
{#if linkResult?.status}<p class="status">{linkResult.status}</p>{/if}
{#if linkResult?.error}<p class="error">{linkResult.error}</p>{/if}

<style>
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
</style>
