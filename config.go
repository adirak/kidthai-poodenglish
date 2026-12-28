package main

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
)

const defaultModel = "claude-haiku-5-5"

type config struct {
	apiKey string
	model  string
}

// loadConfig reads the .env file at path. A missing file is fine: the app still
// runs, only the Claude features are off. Values in .env win over the
// environment; the environment is used for anything .env leaves empty.
func loadConfig(path string) (config, error) {
	vars := map[string]string{}
	f, err := os.Open(path)
	switch {
	case err == nil:
		defer f.Close()
		if vars, err = parseEnv(f); err != nil {
			return config{}, err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return config{}, err
	}

	get := func(name string) string {
		if v := vars[name]; v != "" {
			return v
		}
		return strings.TrimSpace(os.Getenv(name))
	}
	c := config{apiKey: get("ANTHROPIC_API_KEY"), model: get("ANTHROPIC_MODEL")}
	if c.model == "" {
		c.model = defaultModel
	}
	return c, nil
}

func parseEnv(r io.Reader) (map[string]string, error) {
	vars := map[string]string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if n := len(value); n >= 2 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		}
		vars[strings.TrimSpace(name)] = value
	}
	return vars, sc.Err()
}
