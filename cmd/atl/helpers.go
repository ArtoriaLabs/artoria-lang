package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/driver"
)

func run(args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage)
		return 0
	}

	action := args[0]
	switch action {
	case "check", "build", "run", "test", "asm", "bootstrap":
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n%s", action, usage)
		return 2
	}
	var config driver.Config
	config.Log = os.Stderr
	config.Options.Test = action == "test"
	config.Options.Library = action == "check"
	var output string
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.BoolVar(&config.Timings, "timings", false, "print compilation times")
	if action == "bootstrap" {
		flags.StringVar(&output, "o", filepath.Join(".local-build", "selfhost"), "output directory")
	} else {
		flags.BoolVar(&config.Options.Release, "release", false, "strip debug information")
		flags.Func("D", "define a conditional symbol", func(s string) error {
			config.Defines = append(config.Defines, s)
			return nil
		})
		if action == "asm" || action == "check" {
			flags.BoolVar(
				&config.Options.Runtime,
				"runtime",
				false,
				"compile the freestanding runtime",
			)
		}

		if action == "build" {
			flags.StringVar(&output, "o", "", "destination executable")
		}

		if action == "test" {
			flags.BoolVar(&config.Force, "force", false, "run tests even on a cache hit")
		}
	}
	args = args[1:]
	var programArgs []string
	if action == "run" {
		if i := slices.Index(args, "--"); i >= 0 {
			programArgs = args[i+1:]
			args = args[:i]
		}
	}

	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}

		return 2
	}

	if flags.NArg() > 1 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}

	path := flags.Arg(0)
	if path == "" {
		path = "."
	}

	if action == "bootstrap" {
		target, err := config.Bootstrap(path, output)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}

		fmt.Printf(
			"verified identical stage 2 and 3 compiler objects, runtime objects and executables: %s\n",
			target,
		)
		return 0
	}

	inputs, err := entries(path, action)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	for _, entry := range inputs {
		a, err := config.Build(entry, action)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}

		switch action {
		case "asm":
			fmt.Print(a.Assembly)
		case "build":
			if output == "" {
				output = strings.TrimSuffix(filepath.Base(entry), filepath.Ext(entry)) + ".exe"
			}

			if err = driver.CopyOutput(a.Path, output); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		case "run", "test":
			if action == "test" {
				fmt.Println(entry)
			}

			status, cached, err := a.Execute(
				programArgs,
				config.Force,
				os.Stdin,
				os.Stdout,
				os.Stderr,
			)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}

			if status != 0 {
				return status
			}

			if cached {
				fmt.Println("ok (cached)")
			} else if action == "test" {
				fmt.Println("ok")
			}
		}
	}
	return 0
}

func entries(path, action string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	if info.IsDir() {
		if action == "test" {
			files, err := filepath.Glob(filepath.Join(path, "*_test.atl"))
			if err != nil || len(files) > 0 {
				return files, err
			}
		}
		path = filepath.Join(path, "main.atl")
	}

	if !strings.EqualFold(filepath.Ext(path), ".atl") {
		return nil, fmt.Errorf("expected an .atl file, got %q", path)
	}

	return []string{path}, nil
}
