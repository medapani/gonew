package main

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// アプリケーションのバージョン（Makefileで埋め込まれる）
var appVersion = ""

//go:embed templates/*
var templateFS embed.FS

const (
	projectNamePlaceholder = "{{PROJECT_NAME}}"
	projectUsage           = "usage: gonew [-workflows] [-goreleaser] <project_name>"
)

// Goのインポートパスに使えるASCII文字に絞り、生成するシェルコマンドや設定に構文を持ち込ませない。
var projectNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.+~-]+$`)

// main はCLIを実行し、失敗時にエラーを標準エラー出力に書き出す。
func main() {
	if err := run(os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

// run は引数に応じてバージョンを表示するか、プロジェクトを初期化する。
func run(args []string) error {
	if len(args) < 2 {
		return errors.New(projectUsage)
	}
	if len(args) == 2 && args[1] == "-v" {
		fmt.Println(appVersion)
		return nil
	}

	projectName, withRelease, err := parseProjectArgs(args[1:])
	if err != nil {
		return err
	}

	return createProject(projectName, withRelease)
}

// parseProjectArgs はプロジェクト名と、リリース関連ファイルの生成に必要なフラグの組み合わせを読み取る。
func parseProjectArgs(args []string) (string, bool, error) {
	var projectName string
	var hasProjectName, workflows, goreleaser bool

	for _, arg := range args {
		switch arg {
		case "-workflows":
			workflows = true
		case "-goreleaser":
			goreleaser = true
		default:
			if hasProjectName || strings.HasPrefix(arg, "-") {
				return "", false, errors.New(projectUsage)
			}

			projectName = strings.TrimSpace(arg)
			hasProjectName = true
		}
	}

	if !hasProjectName {
		return "", false, errors.New(projectUsage)
	}
	if projectName == "" {
		return "", false, errors.New("project name must not be empty")
	}

	// ディレクトリ名、Goのモジュール名、各テンプレートに同じ値を使う。
	// 区切り文字やシェル、YAMLの構文に使われる文字はファイルを作成する前に拒否する。
	if !projectNamePattern.MatchString(projectName) || strings.HasSuffix(projectName, ".") || strings.HasPrefix(projectName, "-") {
		return "", false, fmt.Errorf("invalid project name: %q", projectName)
	}

	return projectName, workflows && goreleaser, nil
}

// createProject は標準テンプレートを配置し、GoモジュールとGitリポジトリを初期化する。
func createProject(projectName string, withRelease bool) error {
	projectDir := filepath.Join(".", projectName)
	if _, err := os.Stat(projectDir); err == nil {
		return fmt.Errorf("directory already exists: %s", projectDir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	mainTemplate, err := readTemplate("t_main.go")
	if err != nil {
		return fmt.Errorf("read main template: %w", err)
	}
	gitignoreTemplate, err := readTemplate("t_gitignore")
	if err != nil {
		return fmt.Errorf("read gitignore template: %w", err)
	}
	golangCITemplate, err := readTemplate("t_golangci.yml")
	if err != nil {
		return fmt.Errorf("read golangci template: %w", err)
	}
	makefileTemplate, err := readTemplate("t_Makefile")
	if err != nil {
		return fmt.Errorf("read makefile template: %w", err)
	}
	makefileTemplate = renderTemplate(makefileTemplate, projectName)
	taskfileTemplate, err := readTemplate("t_Taskfile.yml")
	if err != nil {
		return fmt.Errorf("read taskfile template: %w", err)
	}
	taskfileTemplate = renderTemplate(taskfileTemplate, projectName)
	readmeTemplate, err := readTemplate("t_README.md")
	if err != nil {
		return fmt.Errorf("read README template: %w", err)
	}
	dockerfileTemplate, err := readTemplate("t_Dockerfile")
	if err != nil {
		return fmt.Errorf("read Dockerfile template: %w", err)
	}
	dockerfileTemplate = renderTemplate(dockerfileTemplate, projectName)
	composeTemplate, err := readTemplate("t_docker-compose.yml")
	if err != nil {
		return fmt.Errorf("read docker-compose template: %w", err)
	}

	if err := os.Mkdir(projectDir, 0o755); err != nil {
		return fmt.Errorf("create project directory: %w", err)
	}
	if err := os.Mkdir(filepath.Join(projectDir, "internal"), 0o755); err != nil {
		return fmt.Errorf("create internal directory: %w", err)
	}
	if err := os.Mkdir(filepath.Join(projectDir, "cmd"), 0o755); err != nil {
		return fmt.Errorf("create cmd directory: %w", err)
	}

	if err := writeFile(filepath.Join(projectDir, "main.go"), string(mainTemplate)); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(projectDir, ".gitignore"), gitignoreTemplate); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(projectDir, ".golangci.yml"), golangCITemplate); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(projectDir, "Makefile"), makefileTemplate); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(projectDir, "Taskfile.yml"), taskfileTemplate); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(projectDir, "README.md"), readmeTemplate); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(projectDir, "Dockerfile"), dockerfileTemplate); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(projectDir, "docker-compose.yml"), composeTemplate); err != nil {
		return err
	}

	if err := runCommand(projectDir, "go", "mod", "init", projectName); err != nil {
		return fmt.Errorf("go mod init failed: %w", err)
	}

	gitArgs := []string{"init"}
	if withRelease {
		// ワークフローが起動するブランチに初期ブランチを合わせる。
		gitArgs = append(gitArgs, "-b", "main")
	}
	if err := runCommand(projectDir, "git", gitArgs...); err != nil {
		return fmt.Errorf("git init failed: %w", err)
	}

	if withRelease {
		if err := writeReleaseFiles(projectDir, projectName); err != nil {
			return err
		}
	}

	fmt.Printf("project created: %s\n", projectDir)
	return nil
}

// writeReleaseFiles はGitHub Actions、Release Please、GoReleaserの設定を配置する。
func writeReleaseFiles(projectDir string, projectName string) error {
	files := []struct {
		source      string
		destination string
	}{
		{"t_goreleaser.yaml", ".goreleaser.yaml"},
		{"t_release-please-config.json", "release-please-config.json"},
		{"t_release-please-manifest.json", ".release-please-manifest.json"},
		{"t_github/workflows/t_release-with-goreleaser.yml", ".github/workflows/release-with-goreleaser.yml"},
	}

	replacer := strings.NewReplacer(
		projectNamePlaceholder, projectName,
		"{{BINARY_NAME}}", projectName,
	)

	workflowDir := filepath.Join(projectDir, ".github", "workflows")
	if err := os.MkdirAll(workflowDir, 0o755); err != nil {
		return fmt.Errorf("create workflows directory: %w", err)
	}

	for _, file := range files {
		content, err := readTemplate(file.source)
		if err != nil {
			return fmt.Errorf("read release template %s: %w", file.source, err)
		}
		if file.source == "t_goreleaser.yaml" {
			// GoReleaser自身が展開する {{ .Tag }} は残し、名前の差し込み箇所だけを置き換える。
			content = replacer.Replace(content)
		}

		if err := writeFile(filepath.Join(projectDir, file.destination), content); err != nil {
			return err
		}
	}

	return nil
}

// writeFile は生成した内容を指定のファイルに保存する。
func writeFile(path string, content string) error {
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// readTemplate はバイナリに埋め込んだテンプレートを読み込む。
func readTemplate(name string) (string, error) {
	content, err := templateFS.ReadFile(path.Join("templates", name))
	if err != nil {
		return "", err
	}
	return string(content), nil
}

// renderTemplate は標準テンプレートのプロジェクト名を置き換える。
func renderTemplate(content string, projectName string) string {
	return strings.ReplaceAll(content, projectNamePlaceholder, projectName)
}

// runCommand はシェルを経由せず引数を個別に渡し、指定したディレクトリでコマンドを実行する。
func runCommand(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
