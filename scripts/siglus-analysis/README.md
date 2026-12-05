# Siglus のセーブ比較（調査用）

[Issue #203](https://github.com/fuyu28/CloudLaunch_v3/issues/203) の再検証用。製品には組み込まない。

対象は Summer Pockets REFLECTION BLUE の SiglusEngine.exe（FileVersion 1.1.134.0）と global.sav（version 2 / revision 0）。EXE内のXOR表を読み、セーブを展開して比較する。ゲームの起動、ファイルの生成・変更、R2への接続は行わない。

```powershell
uv run --no-project python scripts/siglus-analysis/compare.py --exe 'C:\Games\SiglusEngine.exe' --before 'C:\Snapshots\before\global.sav' --after 'C:\Snapshots\after\global.sav'
uv run --no-project python -m unittest discover -s scripts/siglus-analysis
```

ゲームを終了して各状態を別フォルダに退避する。EXE・ISO・セーブ・認証済み値・資格情報をGitに追加しない。出力にも差分のバイト値が含まれる。

## 実機の結果

ISOを取り出して起動した。

| データ | ディスクチェック |
|---|---|
| リモート版94ファイル | 出た |
| キャンセル後の状態に認証済みglobal.savだけを復元 | 出なかった |
| リモート版にローカルの認証済み値だけを引き継ぐ | 出なかった |

最後の検証では、生成物を再展開し、認証済み値の4バイト枠以外の全データがリモート版と一致することを確認した。検証後は普段のセーブ94ファイルを検証前へ復元し、バイト一致を確認した。

## 根拠と制限

対象EXEはPE32、ImageBaseは0x400000。

- 0x620d80付近でCPU情報由来の値と保存済み値を比較し、一致すれば確認を省略する。0x62109eで確認成功後の値を保存する。
- 0x65460a → 0x65a180 → 0x5be8e0でglobal.savから当該フィールドを復元する。
- 0x654150でXOR処理、0x71e270で展開する。5状態すべてが89,180バイトへ展開された。
- 通常起動・認証キャンセルでは先頭の値だけが変わった。認証済み状態との差は、それに加えて展開後0xba74から4バイトの枠内の2バイトだった。

EXEの表の位置とフィールドの位置は調査対象専用。別作品・別バージョン・別進行状態への互換性は未検証。サイズ・ヘッダ検査は互換性を保証しない。この位置を汎用の書き換え位置として使ってはいけない。書き換える処理はツールに含めない。

製品に対応するなら、形式の識別、フィールドの構造、未知・破損データ、未認証PC、Status・Push・Pull・base・manifestの扱いを先に決める。global.sav全体の除外はゲーム情報まで取り残す可能性があり、Pull後の書き換えだけでは不要な差分が残る。
