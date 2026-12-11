# gonew

Goプロジェクトのテンプレートを作成するCLIツールです。

## ビルド

```bash
# Makefile
make build

# Taskfile
task build
```

## インストール

```bash
# Makefile
make install

# Taskfile
task install
```

## 実行

```bash
./gonew myproject
```

## バージョン表示

```bash
./gonew -v
```

これを実行すると、`myproject/` 配下に以下が作成されます。

- `main.go` (`main.go_` のテンプレート)
- `go.mod` (`go mod init` で生成)
- `.git/` (`git init` で生成)
- `.gitignore` (`.DS_Store`)
- `.golangci.yml`
- `Makefile`
- `Taskfile.yml`
- `Dockerfile`
- `docker-compose.yml`
- `README.md`
- `internal/`
- `cmd/`

## リリース設定付きで生成

```bash
./gonew -workflows -goreleaser myproject
```

両方のオプションを指定した場合に、次のファイルを追加します。どちらか一方だけの場合は標準のプロジェクトを生成します。

- `.github/workflows/release-with-goreleaser.yml`
- `.goreleaser.yaml`
- `release-please-config.json`
- `.release-please-manifest.json`

`.goreleaser.yaml` の `project_name` と `builds[].binary` には、指定したプロジェクト名が入ります。
リリース設定付きのプロジェクトは `main` ブランチで初期化され、GitHub の `main` への push でワークフローが起動します。
Release Please でリリース PR を作成するには、リポジトリ側で GitHub Actions に PR の作成を許可する設定が必要な場合があります。[Release Please の権限設定](https://github.com/googleapis/release-please-action/blob/main/README.md#workflow-permissions)

Release Please がリリースを作成した後に GoReleaser が失敗した場合は、作成済みタグをチェックアウトして GoReleaser の公開処理を再実行します。GitHub のリリースの不変性を有効にしている場合は、公開後のリリースに成果物を追加できないため、このワークフロー構成では公開処理を完了できません。[GitHub のリリース管理](https://docs.github.com/en/repositories/releasing-projects-on-github/managing-releases-in-a-repository)

## 生成したプロジェクトのDocker実行

```bash
cd myproject
task build-linux
docker compose up --build
```

`make build-linux`でもLinux用バイナリを生成できます。Dockerfileは`FROM scratch`を使用し、`bin/myproject-linux-amd64`を`/myproject`へコピーして起動します。Composeの実行プラットフォームも`linux/amd64`に設定します。

Docker内ではGoのビルドを行わないため、ソースを変更した場合は先に`task build-linux`を再実行してください。

Buildx未導入の旧ビルダー（Classic Builder）でプラットフォーム不一致になる場合は、次のように明示的にイメージを作成してから起動してください。

```bash
docker build --platform linux/amd64 -t myproject-app .
docker compose up --no-build
```

`myproject-app`はComposeのデフォルトのイメージ名です。ディレクトリ名やComposeのプロジェクト名を変更した場合は、`docker compose config --images`で確認してください。

```bash
docker compose down --rmi all --volumes --remove-orphans
```

docker compose で作成したリソースをすべて削除します。
