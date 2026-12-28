package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/app"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/defs"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/template"
)

// version is set at build time via -ldflags, e.g.:
//
//	go build -ldflags="-X main.version=1.0.0"
var version = "dev"

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	if strings.TrimSpace(v) == "" {
		return errors.New("empty path")
	}
	*s = append(*s, v)
	return nil
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "init":
		return runInit(args[1:])
	case "update":
		return runUpdate(args[1:])
	case "generate":
		return runGenerate(args[1:])
	case "-v", "--version", "version":
		fmt.Printf("hmi-alarm %s\n", version)
		return 0
	case "-h", "--help", "help":
		usage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `Usage:
  hmi-alarm init     --db FILE --out FILE.xlsx [options]
  hmi-alarm update   --db FILE --defs FILE.xlsx --out FILE.xlsx [options]
  hmi-alarm generate --db FILE --defs FILE.xlsx --template FILE.xlsx --out FILE.xlsx [options]

Run "hmi-alarm <command> -h" for the full option list.
Run "hmi-alarm -v" to print the version.
`)
}

func runInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var dbs, udts stringList
	var outPath, logPath string
	var overwrite, strict, verbose bool
	fs.Var(&dbs, "db", "TIA data block export; repeatable (required)")
	fs.Var(&udts, "udt", "TIA UDT export; repeatable")
	fs.StringVar(&outPath, "out", "", "initial definition workbook (.xlsx) (required)")
	fs.StringVar(&logPath, "log", "init-log.json", "JSON log path")
	fs.BoolVar(&overwrite, "overwrite", false, "allow replacing existing output files")
	fs.BoolVar(&strict, "strict", false, "treat warnings as errors")
	fs.BoolVar(&verbose, "verbose", false, "print progress to stderr")
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, `Usage: hmi-alarm init --db FILE --out FILE.xlsx [options]

Options:
  --db FILE       TIA data block export; repeatable (required)
  --udt FILE      TIA UDT export; repeatable
  --out FILE      initial definition workbook, .xlsx (required)
  --log FILE      JSON log path (default: init-log.json)
  --overwrite     allow replacing existing output files
  --strict        treat warnings as errors
  --verbose       print progress to stderr
`)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments:", strings.Join(fs.Args(), " "))
		return 2
	}
	if len(dbs) == 0 || outPath == "" {
		fmt.Fprintln(os.Stderr, "--db and --out are required")
		return 2
	}
	if !hasExt(outPath, ".xlsx") {
		fmt.Fprintln(os.Stderr, "--out must end with .xlsx")
		return 2
	}
	inputs := append(append([]string{}, dbs...), udts...)
	if err := validatePaths(outPath, logPath, inputs, overwrite); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	err := app.RunInit(app.InitOptions{
		DBFiles: dbs, UDTFiles: udts, OutPath: outPath, LogPath: logPath,
		Strict: strict, Verbose: verbose,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func runUpdate(args []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var dbs, udts stringList
	var defsPath, defsSheet, outPath, logPath string
	var overwrite, strict, verbose bool
	fs.Var(&dbs, "db", "TIA data block export; repeatable (required)")
	fs.Var(&udts, "udt", "TIA UDT export; repeatable")
	fs.StringVar(&defsPath, "defs", "", "existing definition workbook (.xlsx/.xlsm) (required)")
	fs.StringVar(&defsSheet, "defs-sheet", defs.SheetName, "definition worksheet name")
	fs.StringVar(&outPath, "out", "", "updated definition workbook (.xlsx) (required)")
	fs.StringVar(&logPath, "log", "update-log.json", "JSON log path")
	fs.BoolVar(&overwrite, "overwrite", false, "allow replacing existing output files")
	fs.BoolVar(&strict, "strict", false, "treat warnings as errors")
	fs.BoolVar(&verbose, "verbose", false, "print progress to stderr")
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, `Usage: hmi-alarm update --db FILE --defs FILE.xlsx --out FILE.xlsx [options]

Options:
  --db FILE             TIA data block export; repeatable (required)
  --udt FILE            TIA UDT export; repeatable
  --defs FILE           existing definition workbook, .xlsx or .xlsm (required)
  --defs-sheet NAME     definition worksheet name (default: Alarm_UDT)
  --out FILE            updated definition workbook, .xlsx (required)
  --log FILE            JSON log path (default: update-log.json)
  --overwrite           allow replacing existing output files
  --strict              treat warnings as errors
  --verbose             print progress to stderr
`)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments:", strings.Join(fs.Args(), " "))
		return 2
	}
	if len(dbs) == 0 || defsPath == "" || outPath == "" {
		fmt.Fprintln(os.Stderr, "--db, --defs and --out are required")
		return 2
	}
	if !hasExt(outPath, ".xlsx") {
		fmt.Fprintln(os.Stderr, "--out must end with .xlsx")
		return 2
	}
	if !hasExt(defsPath, ".xlsx", ".xlsm") {
		fmt.Fprintln(os.Stderr, "--defs must be .xlsx or .xlsm")
		return 2
	}
	inputs := append(append([]string{}, dbs...), udts...)
	inputs = append(inputs, defsPath)
	if err := validatePaths(outPath, logPath, inputs, overwrite); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	err := app.RunUpdate(app.UpdateOptions{
		DBFiles: dbs, UDTFiles: udts, DefsPath: defsPath, DefsSheet: defsSheet,
		OutPath: outPath, LogPath: logPath, Strict: strict, Verbose: verbose,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func runGenerate(args []string) int {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var dbs, udts stringList
	var defsPath, defsSheet, tplPath, tplSheet, outPath, logPath string
	var overwrite, strict, verbose bool
	fs.Var(&dbs, "db", "TIA data block export; repeatable (required)")
	fs.Var(&udts, "udt", "TIA UDT export; repeatable")
	fs.StringVar(&defsPath, "defs", "", "definition workbook (.xlsx/.xlsm) (required)")
	fs.StringVar(&defsSheet, "defs-sheet", defs.SheetName, "definition worksheet name")
	fs.StringVar(&tplPath, "template", "", "WinCC template workbook (.xlsx/.xlsm) (required)")
	fs.StringVar(&tplSheet, "template-sheet", template.DefaultSheet, "template worksheet name")
	fs.StringVar(&outPath, "out", "", "HMI alarm workbook (.xlsx) (required)")
	fs.StringVar(&logPath, "log", "", "JSON log path (default: <out>.log.json)")
	fs.BoolVar(&overwrite, "overwrite", false, "allow replacing existing output files")
	fs.BoolVar(&strict, "strict", false, "treat warnings as errors")
	fs.BoolVar(&verbose, "verbose", false, "print progress to stderr")
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, `Usage: hmi-alarm generate --db FILE --defs FILE.xlsx --template FILE.xlsx --out FILE.xlsx [options]

Options:
  --db FILE             TIA data block export; repeatable (required)
  --udt FILE            TIA UDT export; repeatable
  --defs FILE           definition workbook, .xlsx or .xlsm (required)
  --defs-sheet NAME     definition worksheet name (default: Alarm_UDT)
  --template FILE       WinCC template workbook, .xlsx or .xlsm (required)
  --template-sheet NAME template worksheet name (default: CFG-DiscreteAlarms)
  --out FILE            HMI alarm workbook, .xlsx (required)
  --log FILE            JSON log path (default: <out>.log.json)
  --overwrite           allow replacing existing output files
  --strict              treat warnings as errors
  --verbose             print progress to stderr
`)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments:", strings.Join(fs.Args(), " "))
		return 2
	}
	if len(dbs) == 0 || defsPath == "" || tplPath == "" || outPath == "" {
		fmt.Fprintln(os.Stderr, "--db, --defs, --template and --out are required")
		return 2
	}
	if !hasExt(outPath, ".xlsx") {
		fmt.Fprintln(os.Stderr, "--out must end with .xlsx")
		return 2
	}
	if !hasExt(defsPath, ".xlsx", ".xlsm") {
		fmt.Fprintln(os.Stderr, "--defs must be .xlsx or .xlsm")
		return 2
	}
	if !hasExt(tplPath, ".xlsx", ".xlsm") {
		fmt.Fprintln(os.Stderr, "--template must be .xlsx or .xlsm")
		return 2
	}
	if logPath == "" {
		ext := filepath.Ext(outPath)
		logPath = strings.TrimSuffix(outPath, ext) + ".log.json"
	}
	inputs := append(append([]string{}, dbs...), udts...)
	inputs = append(inputs, defsPath, tplPath)
	if err := validatePaths(outPath, logPath, inputs, overwrite); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	err := app.RunGenerate(app.GenerateOptions{
		DBFiles: dbs, UDTFiles: udts, DefsPath: defsPath, DefsSheet: defsSheet,
		TemplatePath: tplPath, TemplateSheet: tplSheet, OutPath: outPath,
		LogPath: logPath, Strict: strict, Verbose: verbose,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func hasExt(path string, exts ...string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range exts {
		if ext == e {
			return true
		}
	}
	return false
}

func validatePaths(outPath, logPath string, inputs []string, overwrite bool) error {
	outs := []string{outPath, logPath}
	for _, out := range outs {
		for _, in := range inputs {
			same, _ := samePath(out, in)
			if same {
				return fmt.Errorf("output path %s is also an input path", out)
			}
		}
	}
	same, _ := samePath(outPath, logPath)
	if same {
		return fmt.Errorf("--out and --log must be different files")
	}
	if !overwrite {
		for _, out := range outs {
			if _, err := os.Stat(out); err == nil {
				return fmt.Errorf("output %s already exists; pass --overwrite to replace it", out)
			}
		}
	}
	return nil
}

func samePath(a, b string) (bool, error) {
	aa, err := filepath.Abs(a)
	if err != nil {
		return false, err
	}
	bb, err := filepath.Abs(b)
	if err != nil {
		return false, err
	}
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb)), nil
}
