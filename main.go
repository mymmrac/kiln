package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/mymmrac/kiln/pkg/logger"
	"github.com/mymmrac/kiln/pkg/version"
)

func main() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		select {
		case <-ctx.Done():
			return
		case <-signals:
			cancel() // Graceful shutdown
		}

		<-signals  // Force shutdown
		os.Exit(2) //revive:disable:deep-exit
	}()

	viper.AutomaticEnv()
	viper.SetEnvPrefix("KILN")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))

	rootCmd := &cobra.Command{
		Use:     "kiln [flags] file",
		Example: "  kiln script.kl",
		ValidArgsFunction: func(
			cmd *cobra.Command, args []string, toComplete string,
		) ([]cobra.Completion, cobra.ShellCompDirective) {
			return []cobra.Completion{"kl"}, cobra.ShellCompDirectiveFilterFileExt
		},
		DisableFlagsInUseLine: true,
		Version: fmt.Sprintf("%s (%s %s), built at %s",
			version.Version(), version.Revision(), version.Modified(), version.BuildTime(),
		),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Usage()
			}

			lvl := &slog.LevelVar{}
			slog.SetDefault(slog.New(logger.NewHandler(cmd.OutOrStdout(), lvl)))

			switch {
			case viper.GetBool("debug"):
				viper.Set("verbose", true)
				lvl.Set(slog.LevelDebug)
			case viper.GetBool("verbose"):
				lvl.Set(slog.LevelInfo)
			default:
				lvl.Set(slog.LevelWarn)
			}

			return run(cmd, args)
		},
	}

	rootCmd.InitDefaultHelpFlag()
	rootCmd.Flag("help").Usage = "Show this help message"

	rootCmd.Flags().String("dev", "", "Run in development mode with local source")
	rootCmd.Flags().BoolP("force", "f", false, "Force run from scratch")
	rootCmd.Flags().Bool("debug", false, "Debug output (even more verbose)")
	rootCmd.Flags().BoolP("verbose", "V", false, "Verbose output")
	rootCmd.Flags().BoolP("dry-run", "n", false, "Dry run mode (only compile)")
	rootCmd.Flags().StringP("dir", "C", "", "Working directory where to run script (defaults to current directory)")

	_ = rootCmd.Flags().MarkHidden("dev")

	if err := viper.BindPFlags(rootCmd.Flags()); err != nil {
		slog.ErrorContext(ctx, "Bind flags", "error", err)
		//nolint:gocritic
		//revive:disable:deep-exit
		os.Exit(1)
	}

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			os.Exit(exitErr.ExitCode()) //revive:disable:deep-exit
		}
		os.Exit(1) //revive:disable:deep-exit
	}
}

func run(cmd *cobra.Command, args []string) error {
	if len(args) <= 0 {
		return errors.New("no files provided")
	}
	if len(args) > 1 {
		return fmt.Errorf("too many arguments (expected one file path, but got %d args)", len(args))
	}

	ctx := cmd.Context()

	kilnFilePath := args[0]

	kilnFileAbsPath, err := filepath.Abs(kilnFilePath)
	if err != nil {
		return fmt.Errorf("get absolute path for Kiln file: %w", err)
	}

	kilnFileName := filepath.Base(kilnFilePath)

	fileName := strings.TrimSuffix(kilnFileName, filepath.Ext(kilnFileName))

	kilnFile, err := os.ReadFile(kilnFilePath)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	goFile, packageVersions, err := transformKilnToGo(kilnFile)
	if err != nil {
		return fmt.Errorf("transform Kiln to Go: %w", err)
	}

	tmpDir := filepath.Join(os.TempDir(), "kiln-"+hash(kilnFileAbsPath))

	if viper.GetBool("force") {
		err = os.RemoveAll(tmpDir)
		if err != nil {
			return fmt.Errorf("remove temp dir: %w", err)
		}
	}

	err = os.MkdirAll(tmpDir, 0o750)
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}

	_, err = os.Stat(filepath.Join(tmpDir, "go.mod"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat go.mod file: %w", err)
	}

	if viper.GetBool("force") || errors.Is(err, os.ErrNotExist) {
		err = runGoCmd(cmd, "-C", tmpDir, "mod", "init", "kiln-run")
		if err != nil {
			return fmt.Errorf("go mod init: %w", err)
		}
	}

	goFilePath := filepath.Join(tmpDir, fileName+".go")
	slog.InfoContext(ctx, "Writing Go file based on Kiln file", "input", kilnFilePath, "output", goFilePath)

	err = os.WriteFile(goFilePath, goFile, 0o644)
	if err != nil {
		return fmt.Errorf("write Go file: %w", err)
	}

	if localSource := viper.GetString("dev"); localSource != "" {
		err = runGoCmd(cmd, "-C", tmpDir, "mod", "edit", "-replace=github.com/mymmrac/kiln="+localSource)
		if err != nil {
			return fmt.Errorf("go mod edit: %w", err)
		}
	}
	err = resolvePackageVersions(cmd, tmpDir, packageVersions)
	if err != nil {
		return err
	}

	err = runGoCmd(cmd, "-C", tmpDir, "mod", "tidy")
	if err != nil {
		return fmt.Errorf("go mod tidy: %w", err)
	}

	err = runGoCmd(cmd, "-C", tmpDir, "fmt", ".")
	if err != nil {
		return fmt.Errorf("go fmt: %w", err)
	}

	outputBinaryPath := filepath.Join(tmpDir, "bin", "run")

	err = runGoCmd(cmd, "-C", tmpDir, "build", "-o", outputBinaryPath, ".")
	if err != nil {
		return fmt.Errorf("go build: %w", err)
	}

	if viper.GetBool("dry-run") {
		return nil
	}

	outputCmd := exec.CommandContext(ctx, outputBinaryPath)
	outputCmd.Stdin = cmd.InOrStdin()
	outputCmd.Stdout = cmd.OutOrStdout()
	outputCmd.Stderr = cmd.ErrOrStderr()
	outputCmd.Cancel = func() error {
		return outputCmd.Process.Signal(os.Interrupt)
	}
	if dir := viper.GetString("dir"); dir != "" {
		slog.DebugContext(ctx, "Setting working directory", "dir", dir)
		outputCmd.Dir = dir
	}

	slog.InfoContext(ctx, "Run", "cmd", outputCmd.Path, "args", outputCmd.Args)
	if err = outputCmd.Run(); err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); ok {
			cmd.SilenceErrors = true
		}
		return fmt.Errorf("run: %w", err)
	}

	return nil
}

func resolvePackageVersions(cmd *cobra.Command, tmpDir string, packageVersions []string) error {
	if len(packageVersions) == 0 {
		return nil
	}

	goGetArgs := append([]string{"-C", tmpDir, "get"}, packageVersions...)
	if err := runGoCmd(cmd, goGetArgs...); err != nil {
		return fmt.Errorf("go get: %w", err)
	}

	return nil
}

func transformKilnToGo(data []byte) ([]byte, []string, error) {
	buf := bytes.NewBuffer(make([]byte, 0, len(data)))

	imports, packageVersions, data := extractImports(data)

	buf.WriteString("package main\n")
	buf.WriteString("\n")
	if len(imports) > 0 {
		buf.WriteString("import (\n")
		for _, module := range imports {
			buf.WriteString("\t")
			buf.Write(module)
			buf.WriteString("\n")
		}
		buf.WriteString(")\n\n")
	}
	buf.WriteString("var _ = fmt.Sprint\n")
	buf.WriteString("var _ = kiln.RunCmd\n")
	buf.WriteString("\n")
	buf.WriteString("func main() {\n")
	buf.WriteString("defer kiln.HandleExit()\n")
	buf.WriteString("kiln.GlobalContextGraceful()\n")
	buf.WriteString("\n")

	data, err := transformOps(data)
	if err != nil {
		return nil, nil, err
	}

	buf.Write(data)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		if _, err = buf.WriteString("\n"); err != nil {
			return nil, nil, err
		}
	}

	buf.WriteString("}\n")

	return buf.Bytes(), packageVersions, nil
}

const (
	opRunCmd           = ">_!"
	opMustRunCmd       = ">_"
	opRunCmdOutput     = ">@!"
	opMustRunCmdOutput = ">@"

	opOperandTerminator = "_<"
)

var ops = []string{
	opRunCmd,
	opMustRunCmd,
	opRunCmdOutput,
	opMustRunCmdOutput,
}

func init() {
	// Sort ops by length, longest first
	slices.SortStableFunc(ops, func(a, b string) int {
		return len(b) - len(a)
	})
}

var importRegexp = regexp.MustCompile(`(?m)^import\s*(?:(?:(?:\w+|\.)\s*)?"[^"]*"|\([^)]*\))[ \t]*(?://[^\n]*)?$`)

func extractImports(data []byte) ([][]byte, []string, []byte) {
	var imports [][]byte
	var packageVersions []string
	buf := bytes.NewBuffer(make([]byte, 0, len(data)))

	for {
		ix := importRegexp.FindIndex(data)
		if len(ix) == 0 {
			buf.Write(data) // After import
			break
		}

		buf.Write(data[:ix[0]]) // Before import

		imp := data[ix[0]:ix[1]]

		moduleImports, versions := extractImportSpecs(imp)
		imports = append(imports, moduleImports...)
		packageVersions = append(packageVersions, versions...)

		data = data[ix[1]:]
	}

	imports = append(imports,
		[]byte(`"fmt"`),
		[]byte(`"github.com/mymmrac/kiln/pkg/kiln"`),
	)

	slices.SortFunc(imports, bytes.Compare)
	imports = slices.CompactFunc(imports, bytes.Equal)
	slices.Sort(packageVersions)
	packageVersions = slices.Compact(packageVersions)

	return imports, packageVersions, buf.Bytes()
}

func extractImportSpecs(declaration []byte) ([][]byte, []string) {
	declaration = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(declaration), []byte("import")))
	if len(declaration) > 0 && declaration[0] == '(' {
		declaration = declaration[1 : len(declaration)-1]
	}

	var importSpecs [][]byte
	var packageVersions []string
	var sourceScanner scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(declaration))
	sourceScanner.Init(file, declaration, nil, 0)

	var previousToken token.Token
	var previousLiteral string
	for {
		_, tok, literal := sourceScanner.Scan()
		if tok == token.EOF {
			break
		}

		if tok == token.STRING {
			importSpec, moduleVersion := normalizeImportSpec(literal, previousToken, previousLiteral)
			if importSpec != nil {
				importSpecs = append(importSpecs, importSpec)
				if moduleVersion != "" {
					packageVersions = append(packageVersions, moduleVersion)
				}
			}
		}

		previousToken = tok
		previousLiteral = literal
	}

	return importSpecs, packageVersions
}

func normalizeImportSpec(literal string, aliasToken token.Token, aliasLiteral string) ([]byte, string) {
	modulePath, err := strconv.Unquote(literal)
	if err != nil {
		return nil, ""
	}

	var alias string
	switch aliasToken {
	case token.IDENT:
		alias = aliasLiteral + " "
	case token.PERIOD:
		alias = ". "
	default:
	}

	moduleVersion := ""
	if versionIndex := strings.LastIndexByte(modulePath, '@'); versionIndex >= 0 {
		moduleVersion = modulePath
		modulePath = modulePath[:versionIndex]
	}

	return []byte(alias + strconv.Quote(modulePath)), moduleVersion
}

func transformOps(data []byte) ([]byte, error) {
	buf := bytes.NewBuffer(make([]byte, 0, len(data)))
	for {
		op, index := findNextOp(data)
		if index < 0 {
			buf.Write(data) // After op
			break
		} else {
			buf.Write(data[:index]) // Before op
			data = data[index+len(op):]

			operand, remaining := readOperand(data)
			data = remaining

			switch op {
			case opRunCmd:
				buf.WriteString("kiln.RunCmdWithOutput(")
			case opMustRunCmd:
				buf.WriteString("kiln.MustRunCmdWithOutput(")
			case opRunCmdOutput:
				buf.WriteString("kiln.RunCmdWithStdoutStderr(")
			case opMustRunCmdOutput:
				buf.WriteString("kiln.MustRunCmdWithStdoutStderr(")
			default:
				return nil, fmt.Errorf("unknown op: %q", op)
			}
			buf.WriteString(prepareOperand(operand))
			buf.WriteString(")")
		}
	}
	return buf.Bytes(), nil
}

func readOperand(data []byte) (operand []byte, remaining []byte) {
	operand = make([]byte, 0, len(data))
	for {
		endIndex := bytes.IndexByte(data, '\n')
		if endIndex < 0 {
			endIndex = len(data)
		}

		line := data[:endIndex]
		if inlineEndIndex := bytes.Index(line, []byte(opOperandTerminator)); inlineEndIndex >= 0 {
			operand = append(operand, line[:inlineEndIndex]...)
			return operand, data[inlineEndIndex+len(opOperandTerminator):]
		}

		if endIndex == len(data) {
			operand = append(operand, line...)
			return operand, data[endIndex:]
		}

		lineContent := line
		if len(lineContent) > 0 && lineContent[len(lineContent)-1] == '\r' {
			lineContent = lineContent[:len(lineContent)-1]
		}

		if continuationIndex := trailingBackslashIndex(lineContent); continuationIndex >= 0 {
			operand = append(operand, line[:continuationIndex]...)
			data = data[endIndex+1:]
			continue
		}

		operand = append(operand, line...)
		return operand, data[endIndex:]
	}
}

func trailingBackslashIndex(line []byte) int {
	count := 0
	for i := len(line) - 1; i >= 0 && line[i] == '\\'; i-- {
		count++
	}
	if count%2 == 1 {
		return len(line) - 1
	}
	return -1
}

func prepareOperand(operand []byte) string {
	sb := &strings.Builder{}
	literal := &strings.Builder{}
	for i := 0; i < len(operand); {
		if isEscapedDelimiter(operand, i) {
			_, _ = literal.Write(operand[i+1 : i+3])
			i += 3
			continue
		}

		if i+1 < len(operand) && operand[i] == '{' && operand[i+1] == '{' {
			end := findExpressionEnd(operand, i+2)
			if end < 0 {
				_, _ = literal.Write(operand[i : i+2])
				i += 2
				continue
			}

			writeOperandLiteral(sb, literal)
			if sb.Len() > 0 {
				_, _ = sb.WriteString(" + ")
			}

			_, _ = sb.WriteString("fmt.Sprint(")
			_, _ = sb.Write(unescapeDelimiters(operand[i+2 : end]))
			_, _ = sb.WriteString(")")
			i = end + 2
			continue
		}

		_ = literal.WriteByte(operand[i])
		i++
	}
	writeOperandLiteral(sb, literal)

	return sb.String()
}

func findExpressionEnd(operand []byte, start int) int {
	for i := start; i+1 < len(operand); i++ {
		if isEscapedDelimiter(operand, i) {
			i += 2
			continue
		}

		if operand[i] == '}' && operand[i+1] == '}' {
			return i
		}
	}
	return -1
}

func isEscapedDelimiter(operand []byte, index int) bool {
	return index+2 < len(operand) && operand[index] == '\\' &&
		((operand[index+1] == '{' && operand[index+2] == '{') ||
			(operand[index+1] == '}' && operand[index+2] == '}'))
}

func unescapeDelimiters(operand []byte) []byte {
	result := make([]byte, 0, len(operand))
	for i := 0; i < len(operand); i++ {
		if isEscapedDelimiter(operand, i) {
			i++
		}
		result = append(result, operand[i])
	}
	return result
}

func writeOperandLiteral(sb *strings.Builder, literal *strings.Builder) {
	if literal.Len() == 0 {
		return
	}

	if sb.Len() > 0 {
		_, _ = sb.WriteString(" + ")
	}
	_, _ = sb.WriteString(strconv.Quote(literal.String()))
	literal.Reset()
}

func findNextOp(data []byte) (string, int) {
	firstIndex, firstOp := -1, -1
	for i, op := range ops {
		if idx := bytes.Index(data, []byte(op)); idx >= 0 {
			if firstIndex < 0 || idx < firstIndex {
				firstIndex, firstOp = idx, i
			}
		}
	}
	if firstIndex < 0 {
		return "", -1
	}
	return ops[firstOp], firstIndex
}

func runGoCmd(cmd *cobra.Command, args ...string) error {
	// #nosec G204 -- The executable is fixed and its arguments are passed directly, never through a shell.
	command := exec.CommandContext(cmd.Context(), "go", args...)
	slog.DebugContext(cmd.Context(), "Run", "cmd", command.Path, "args", command.Args)

	if viper.GetBool("debug") {
		command.Stdout = cmd.OutOrStdout()
	} else {
		command.Stdout = io.Discard
	}

	if viper.GetBool("verbose") {
		command.Stderr = cmd.ErrOrStderr()
		return command.Run()
	}

	var stderr bytes.Buffer
	command.Stderr = &stderr
	err := command.Run()
	if err != nil && stderr.Len() > 0 {
		if _, writeErr := io.Copy(cmd.ErrOrStderr(), &stderr); writeErr != nil {
			return errors.Join(err, fmt.Errorf("write command stderr: %w", writeErr))
		}
	}

	return err
}

func hash(value string) string {
	h := sha256.Sum256([]byte(value))
	return hex.EncodeToString(h[:4])
}
