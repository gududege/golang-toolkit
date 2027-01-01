package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

var version = "dev"

const (
	exitOK      = 0
	exitRuntime = 1
	exitUsage   = 2
)

type options struct {
	input    string
	output   string
	group    bool
	logFile  string
	logLevel string
	showHelp bool
	showVer  bool
}

func newFlagSet(opts *options) *pflag.FlagSet {
	fs := pflag.NewFlagSet("tia-program-split", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	fs.StringVarP(&opts.input, "input", "i", "", "Input source file to split")
	fs.StringVarP(&opts.output, "output", "o", "", "Output directory to save split files")
	fs.BoolVarP(&opts.group, "group", "g", true, "Group files by block type into subdirectories")
	fs.StringVarP(&opts.logFile, "log-file", "l", "", "Log file to save operation details")
	fs.StringVar(&opts.logLevel, "log-level", "info", "Log event level")
	fs.BoolVarP(&opts.showHelp, "help", "h", false, "Show this help message")
	fs.BoolVarP(&opts.showVer, "version", "v", false, "Show version")

	return fs
}

// normalizeArgs maps the original command line's single-dash options onto
// their new equivalents.
func normalizeArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		switch a {
		case "-ll":
			out[i] = "--log-level"
		case "-?":
			out[i] = "-h"
		default:
			out[i] = a
		}
	}
	return out
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage: tia-program-split [flags] [<input> [<output>]]

Description:
  Splits a combined TIA Portal source file into one file per block, grouped
  by block type (TYPE, DATA_BLOCK, FUNCTION, FUNCTION_BLOCK, ORGANIZATION_BLOCK).

Flags:
  -i, --input <file>       Input source file to split
  -o, --output <dir>       Output directory (default: <input name>_Split next to input)
  -g, --group              Group files by block type into subdirectories (default true;
                           use --group=false to write all files into one directory)
  -l, --log-file <file>    Log file to save operation details
      --log-level <level>  Log level: verbose|debug|info|warn|error|fatal (default "info")
  -v, --version            Show version
  -h, --help               Show this help message

Arguments:
  <input> [output]         Positional form accepted for compatibility with the
                           original TIAProgramSplit command line

Examples:
  tia-program-split -i blocks.scl
  tia-program-split -i blocks.scl -o blocks_Split --group=false
  tia-program-split blocks.scl blocks_Split -l split.log --log-level debug
`)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	var opts options
	fs := newFlagSet(&opts)
	if err := fs.Parse(normalizeArgs(args)); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n\n", err)
		printUsage(stderr)
		return exitUsage
	}

	if opts.showHelp {
		printUsage(stdout)
		return exitOK
	}
	if opts.showVer {
		fmt.Fprintf(stdout, "tia-program-split %s\n", version)
		return exitOK
	}

	rest := fs.Args()
	if len(rest) > 0 {
		if opts.input != "" {
			fmt.Fprintf(stderr, "Error: unexpected positional argument: %q\n\n", rest[0])
			printUsage(stderr)
			return exitUsage
		}
		opts.input = rest[0]
		rest = rest[1:]
		if len(rest) > 0 && opts.output == "" {
			opts.output = rest[0]
			rest = rest[1:]
		}
		if len(rest) > 0 {
			fmt.Fprintf(stderr, "Error: unexpected positional argument: %q\n\n", rest[0])
			printUsage(stderr)
			return exitUsage
		}
	}

	if opts.input == "" {
		fmt.Fprintln(stderr, "Error: input file is required (-i, --input)")
		fmt.Fprintln(stderr)
		printUsage(stderr)
		return exitUsage
	}

	level, err := parseLogLevel(opts.logLevel)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n\n", err)
		printUsage(stderr)
		return exitUsage
	}

	log, err := newLogger(stderr, opts.logFile, level)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return exitRuntime
	}
	defer log.Close()

	absInput, _ := filepath.Abs(opts.input)
	fi, statErr := os.Stat(opts.input)
	if statErr != nil || fi.IsDir() {
		log.Fatalf("Input file %s not found!", absInput)
		return exitRuntime
	}

	if opts.output == "" {
		base := filepath.Base(opts.input)
		base = strings.TrimSuffix(base, filepath.Ext(base))
		opts.output = filepath.Join(filepath.Dir(opts.input), base+"_Split")
	}
	absOutput, _ := filepath.Abs(opts.output)

	logFileDisplay := ""
	if opts.logFile != "" {
		if abs, err := filepath.Abs(opts.logFile); err == nil {
			logFileDisplay = abs
		} else {
			logFileDisplay = opts.logFile
		}
	}
	log.Verbosef("Received Parameters:\nInput file: %s\nOutput directory: %s\nLogfile: %s", absInput, absOutput, logFileDisplay)

	log.Debugf("-------------------------------------------------------------------")
	log.Debugf("Step1: Parse source file %s", absInput)
	sources, err := parseSourceFile(opts.input)
	if err != nil {
		log.Errorf("%v", err)
		return exitRuntime
	}
	log.Infof("Total parsed %d blocks from source file: %s", len(sources), absInput)
	if log.enabled(levelDebug) {
		names := make([]string, len(sources))
		for i, s := range sources {
			names[i] = s.Name
		}
		log.Debugf("%s", strings.Join(names, "\n"))
	}

	log.Debugf("-------------------------------------------------------------------")
	log.Debugf("Step2: Write blocks to directory %s", absOutput)
	if len(sources) == 0 {
		log.Warnf("No blocks found in source file: %s", absInput)
	}
	if err := splitFileToDir(opts.input, opts.output, opts.group, sources, log); err != nil {
		log.Errorf("%v", err)
		return exitRuntime
	}
	log.Debugf("-------------------------------------------------------------------")
	log.Debugf("Done")

	return exitOK
}

// ---------------------------------------------------------------------------
// Logging
// ---------------------------------------------------------------------------

type logLevel int

const (
	levelVerbose logLevel = iota
	levelDebug
	levelInfo
	levelWarn
	levelError
	levelFatal
)

func (l logLevel) abbr() string {
	switch l {
	case levelVerbose:
		return "VRB"
	case levelDebug:
		return "DBG"
	case levelInfo:
		return "INF"
	case levelWarn:
		return "WRN"
	case levelError:
		return "ERR"
	default:
		return "FTL"
	}
}

func parseLogLevel(s string) (logLevel, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "v", "verbose", "vrb":
		return levelVerbose, nil
	case "d", "debug", "dbg":
		return levelDebug, nil
	case "i", "info", "information", "inf":
		return levelInfo, nil
	case "w", "warn", "warning", "wrn":
		return levelWarn, nil
	case "e", "error", "err":
		return levelError, nil
	case "f", "fatal", "ftl":
		return levelFatal, nil
	default:
		return 0, fmt.Errorf("invalid log level %q (allowed: Verbose, Debug, Information, Warning, Error, Fatal)", s)
	}
}

type logger struct {
	level   logLevel
	console io.Writer
	file    *os.File
	now     func() time.Time
}

func newLogger(console io.Writer, logFilePath string, level logLevel) (*logger, error) {
	l := &logger{level: level, console: console, now: time.Now}
	if logFilePath == "" {
		return l, nil
	}

	abs, err := filepath.Abs(logFilePath)
	if err != nil {
		return nil, fmt.Errorf("resolve log file %q: %w", logFilePath, err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, fmt.Errorf("create log directory %q: %w", filepath.Dir(abs), err)
	}
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log file %q: %w", logFilePath, err)
	}
	l.file = f
	return l, nil
}

func (l *logger) Close() {
	if l.file != nil {
		_ = l.file.Close()
	}
}

func (l *logger) enabled(lv logLevel) bool {
	return lv >= l.level
}

func (l *logger) logf(lv logLevel, format string, args ...any) {
	if !l.enabled(lv) {
		return
	}
	msg := fmt.Sprintf(format, args...)
	t := l.now()
	for _, line := range strings.Split(msg, "\n") {
		if l.console != nil {
			fmt.Fprintf(l.console, "[%s %s] %s\n", t.Format("15:04:05"), lv.abbr(), line)
		}
		if l.file != nil {
			fmt.Fprintf(l.file, "%s [%s] %s\n", t.Format("2006-01-02 15:04:05.000 -07:00"), lv.abbr(), line)
		}
	}
}

func (l *logger) Verbosef(format string, args ...any) { l.logf(levelVerbose, format, args...) }
func (l *logger) Debugf(format string, args ...any)   { l.logf(levelDebug, format, args...) }
func (l *logger) Infof(format string, args ...any)    { l.logf(levelInfo, format, args...) }
func (l *logger) Warnf(format string, args ...any)    { l.logf(levelWarn, format, args...) }
func (l *logger) Errorf(format string, args ...any)   { l.logf(levelError, format, args...) }
func (l *logger) Fatalf(format string, args ...any)   { l.logf(levelFatal, format, args...) }
