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
	scanPaths  []string
	outputFile string
	logFile    string
	logLevel   string
	showHelp   bool
	showVer    bool
}

func newFlagSet(opts *options) *pflag.FlagSet {
	fs := pflag.NewFlagSet("tia-program-merge", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	fs.StringSliceVarP(&opts.scanPaths, "scan-path", "p", nil, "Directory to scan (can be specified multiple times)")
	fs.StringVarP(&opts.outputFile, "output-file", "o", "", "Path to the merged output file")
	fs.StringVarP(&opts.logFile, "log-file", "l", "", "Log file to save operation details")
	fs.StringVar(&opts.logLevel, "log-level", "info", "Log event level")
	fs.BoolVarP(&opts.showHelp, "help", "h", false, "Show this help message")
	fs.BoolVarP(&opts.showVer, "version", "v", false, "Show version")

	return fs
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage: tia-program-merge [flags]

Description:
  Recursively scans one or more directories for TIA Portal source files
  (.scl, .awl, .udt, .db), extracts all program blocks, orders them by block
  references and block type, and merges them into a single source file.

Flags:
  -p, --scan-path <dir>     Directory to scan (can be specified multiple times)
  -o, --output-file <file>  Path to the merged output file
  -l, --log-file <file>     Log file to save operation details
      --log-level <level>   Log level: verbose|debug|info|warn|error|fatal (default "info")
  -v, --version             Show version
  -h, --help                Show this help message

Examples:
  tia-program-merge -p ./blocks -o merged.scl
  tia-program-merge -p ./base -p ./overrides -o merged.scl -l merge.log --log-level debug
`)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	var opts options
	fs := newFlagSet(&opts)
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n\n", err)
		printUsage(stderr)
		return exitUsage
	}

	if opts.showHelp {
		printUsage(stdout)
		return exitOK
	}
	if opts.showVer {
		fmt.Fprintf(stdout, "tia-program-merge %s\n", version)
		return exitOK
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(stderr, "Error: unexpected positional argument: %q\n\n", fs.Args()[0])
		printUsage(stderr)
		return exitUsage
	}
	if len(opts.scanPaths) == 0 {
		fmt.Fprintln(stderr, "Error: at least one scan path is required (-p, --scan-path)")
		fmt.Fprintln(stderr)
		printUsage(stderr)
		return exitUsage
	}
	if opts.outputFile == "" {
		fmt.Fprintln(stderr, "Error: output file is required (-o, --output-file)")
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

	absOutput, _ := filepath.Abs(opts.outputFile)
	logFileDisplay := ""
	if opts.logFile != "" {
		if abs, err := filepath.Abs(opts.logFile); err == nil {
			logFileDisplay = abs
		} else {
			logFileDisplay = opts.logFile
		}
	}
	log.Verbosef("Received Parameters:\nScan paths: %s\nOutput file: %s\nLogfile: %s",
		strings.Join(opts.scanPaths, "; "), absOutput, logFileDisplay)

	log.Debugf("-------------------------------------------------------------------")
	log.Debugf("Step1: Scan source files")
	sourceBlocks, stats, err := scanSourceBlocks(opts.scanPaths, log)
	if err != nil {
		log.Errorf("%v", err)
		return exitRuntime
	}
	log.Infof("Scanned %d candidate files: %d block occurrences parsed, %d non-text skipped, %d unparseable skipped, %d without blocks",
		stats.CandidateFiles, len(sourceBlocks), stats.NonTextSkipped, stats.ParseFailed, stats.EmptyFiles)

	if len(sourceBlocks) == 0 {
		log.Errorf("no source blocks found in the specified directories")
		return exitRuntime
	}

	merged := mergeBlocks(sourceBlocks, log)
	if len(merged) == 0 {
		log.Errorf("no source blocks found after merging")
		return exitRuntime
	}

	cats := classifyBlocks(merged)
	ordered := orderBlocks(merged, cats, log)

	counts := make(map[blockCategory]int)
	names := make([]string, 0, len(ordered))
	for _, b := range ordered {
		counts[cats[b.Name]]++
		names = append(names, b.Name)
	}
	for _, c := range categoryOrder {
		if n := counts[c]; n > 0 {
			log.Infof("%s: %d blocks", c, n)
		}
	}

	log.Debugf("-------------------------------------------------------------------")
	log.Debugf("Step2: Write merged file to %s", absOutput)
	if log.enabled(levelDebug) {
		log.Debugf("%s", strings.Join(names, "\n"))
	}
	if err := writeMergedFile(opts.outputFile, ordered); err != nil {
		log.Errorf("%v", err)
		return exitRuntime
	}
	log.Infof("Merged %d blocks (from %d parsed occurrences) into %s", len(ordered), len(sourceBlocks), absOutput)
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
