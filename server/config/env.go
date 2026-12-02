package config

import (
	"os"
	"reflect"
	"slices"
	"strings"
)

// OtherEnv are the variables with EnvPrefix that the programs read
// themselves, outside the configuration, and those the documentation and
// the tests of the repository use for something else: a shell that
// starts the server may hold them, and a warning of them would be noise.
var OtherEnv = []string{
	"INVOCHECK_CONFIG",       // invocheck-server -config
	"INVOCHECK_LOADTEST_KEY", // invocheck-server loadtest -key
	"INVOCHECK_KEY",          // the API key of the clients in docs/api.md
	"INVOCHECK_STDNUM_VAT",   // the library's test of python-stdnum's VAT numbers
}

// UnknownEnv returns, sorted, the names of environ (as os.Environ gives
// it) that start with EnvPrefix but are no configuration key, none of
// OtherEnv and not referred to as ${NAME} in the configuration file at
// path (if any). Load ignores such a variable, as it reads only the
// variables of its keys, so a typo (INVOCHECK_DATABASE_DNS) leaves the
// setting at its default without a word; the server warns of them at its
// start instead. The YAML file, by contrast, refuses an unknown key.
func UnknownEnv(path string, environ []string) []string {
	known := map[string]bool{}
	for _, n := range OtherEnv {
		known[n] = true
	}
	var c Config
	walk(reflect.ValueOf(&c).Elem(), "", func(_ reflect.Value, key string) { known[EnvName(key)] = true })
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			for _, m := range envRef.FindAllStringSubmatch(string(b), -1) {
				known[m[1]] = true
			}
		}
	}
	var out []string
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, EnvPrefix) && !known[name] && !strings.HasPrefix(name, EnvPrefix+"TEST_") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
