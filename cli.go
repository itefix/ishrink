package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

type flagSpec struct {
	// values maps options that take an argument to their destination.
	values map[string]*string
	// switches maps options without an argument to their destination.
	switches map[string]*bool
}

// parseOptions parses the options following the positional arguments. It
// reports whether --help was given.
func parseOptions(args []string, spec flagSpec) (help bool, err error) {
	for i := 0; i < len(args); i++ {
		name := args[i]
		if name == "--help" {
			return true, nil
		}
		if target, ok := spec.switches[name]; ok {
			*target = true
			continue
		}
		target, ok := spec.values[name]
		if !ok {
			return false, fmt.Errorf("Unknown option: %s", name)
		}
		if i+1 >= len(args) {
			return false, errors.New("Missing value for " + name)
		}
		i++
		*target = args[i]
	}
	return false, nil
}

// fail prints an error the way all commands report them and returns the exit
// status.
func fail(out io.Writer, format string, args ...any) int {
	fmt.Fprintf(out, "ERROR: "+format+"\n", args...)
	return 1
}

// checkFileName rejects names that are not plain JSON files in the URL
// directory, which the server would not load.
func checkFileName(name string) error {
	switch {
	case strings.Contains(name, "/"):
		return errors.New("use a file name only (example: links.json)")
	case strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".json"):
		return errors.New("file name must end in .json and must not start with a dot (example: links.json)")
	}
	return nil
}
