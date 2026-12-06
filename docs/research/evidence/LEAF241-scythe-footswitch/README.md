# Scythe Foot Switch

[![CI](https://github.com/LEAF241/scythe-footswitch/actions/workflows/ci.yml/badge.svg)](https://github.com/LEAF241/scythe-footswitch/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-55d6c2.svg)](LICENSE)
[![Windows 11](https://img.shields.io/badge/Windows-11-78a8ff.svg)](https://www.microsoft.com/windows/windows-11)

Windows 11から、初代Scythe USB 2FOOT SWITCHのキー／クリック割り当てを
変更する非公式ユーティリティです。Windows標準HIDドライバを使うため、
専用ドライバ、管理者権限、常駐サービスは必要ありません。

![Scythe Foot Switch GUI](docs/screenshot.png)

## 対応機器

| 項目 | 値 |
|---|---|
| 製品 | Scythe USB 2FOOT SWITCH（初代・2ペダル） |
| Vendor ID | `0426` |
| Product ID | `3011` |
| 設定インターフェース | `MI_01` |
| HID Usage Page | `FF00` |
| Feature Report | Report ID `06`、8バイト |

`VID_055A&PID_0998`の第二世代モデルはプロトコルが異なるため対象外です。

## 主な機能

- 左右ペダルの設定を個別に編集
- 英数字、F1～F12、編集キー、カーソルキー、テンキー
- Ctrl／Shift／Alt／Windowsとの組み合わせ
- 左・右・中央・ダブルクリック
- 本体から現在設定を読出し
- JSON形式のバックアップと復元
- 書込み前の自動バックアップ
- HIDインターフェースの能力情報による`MI_01`選別
- GUIとCLIの両方を提供

## 安全設計

過去の設定ソフトと異なり、VID/PIDだけで最初のHIDを開きません。キーボード／
マウス用の`MI_00`を避け、Feature Report長が8バイトの`MI_01`だけを開きます。

書込み時には次を必須としています。

1. 現在の左右両設定を読み取る
2. `%LOCALAPPDATA%\ScytheFootswitch\Backups`へ自動保存する
3. 左右両ペダルを1つのトランザクションとして送信する
4. 片側しかない書込み要求を拒否する

初代ファームウェアで正常動作しないF13～F24と任意の生HIDコードは、通常の
選択肢から除外しています。書込み後はUSBを一度抜き、再接続してください。

## GUIの使用方法

1. フットスイッチを接続して`ScytheFootswitch.exe`を起動します。
2. 左右のカードで「キーボード」または「マウス」を選択します。
3. キー／クリック動作を指定します。
4. 「設定を書き込む」を押して内容を確認します。
5. 完了後、USBを抜き差しします。

画面上の対応は次のとおりです。

- ペダル1：左ペダル
- ペダル2：右ペダル

## CLI

```powershell
# 接続状態とHIDインターフェース
footswitchctl.exe list

# 現在設定
footswitchctl.exe read

# 手動バックアップ
footswitchctl.exe backup settings.json

# ドライラン
footswitchctl.exe set --pedal 1 --mouse left

# 左ペダルを左クリックへ変更
footswitchctl.exe set --pedal 1 --mouse left --apply

# 右ペダルをCtrl+Sへ変更
footswitchctl.exe set --pedal 2 --modifier ctrl --key s --apply

# 復元（--applyなしはドライラン）
footswitchctl.exe restore settings.json
footswitchctl.exe restore settings.json --apply
```

## ソースからビルド

必要環境：

- Windows 11
- [.NET 8 SDK](https://dotnet.microsoft.com/download/dotnet/8.0)

```powershell
git clone https://github.com/LEAF241/scythe-footswitch.git
cd scythe-footswitch

dotnet build ScytheFootswitch.sln -c Release
dotnet run --project tests/Footswitch.Core.Tests -c Release
dotnet run --project src/Footswitch.Gui -c Release
```

自己完結版の発行：

```powershell
dotnet publish src/Footswitch.Gui `
  -c Release -r win-x64 --self-contained true `
  -p:PublishSingleFile=true -p:DebugType=None `
  -o artifacts/gui

dotnet publish src/Footswitch.Cli `
  -c Release -r win-x64 --self-contained true `
  -p:PublishSingleFile=true -p:DebugType=None `
  -o artifacts/cli
```

## プロジェクト構成

```text
src/
  Footswitch.Core/       Windows HID APIとScytheプロトコル
  Footswitch.Gui/        WPF GUI
  Footswitch.Cli/        コマンドライン版
tests/
  Footswitch.Core.Tests/ 依存パッケージ不要のプロトコルテスト
docs/
  protocol.md            USB/HID仕様と安全条件
```

## 注意事項

本ツールはScytheまたはサイズ社の公式ソフトウェアではありません。実機設定を
変更する前にバックアップを作成してください。配布バイナリへコード署名を
付けていない場合、Windows SmartScreenの警告が表示されることがあります。

## ライセンス

本プロジェクトは[MIT License](LICENSE)で公開します。Scythe Feature Report
プロトコルの定数とキー対応表は、MITライセンスの
[`rgerganov/footswitch`](https://github.com/rgerganov/footswitch)を参考にしています。
詳細は[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)を参照してください。
