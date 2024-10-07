package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"

	"git.sr.ht/~klahr/fabricate/fabricate"
	"gopkg.in/yaml.v3"
)

func onVersion() {
	print("0.1.0")
}

/*func onBuild(m *fabricate.Fabricate, runSteps []string, ext *[]fabricate.Extension, ignoreDefaultPackages, ignoreSystemUpdate, ignoreSystemUpgrade bool) error {
	c := fabricate.Container{}
	defer c.Shutdown()

	if err := c.Create(m, ext); err != nil {
		return err
	}

	if err := c.Exec(runSteps, ignoreDefaultPackages, ignoreSystemUpdate, ignoreSystemUpgrade); err != nil {
		return err
	}

	return nil
}*/

func build10(w *fabricate.Workspace, ignoreDefaultPackages, ignoreSystemUpdate, ignoreSystemUpgrade bool) error {
	for _, p := range w.Projects {
		c := fabricate.Container2{
			Project:                  p,
			Env:                      w.Env,
			Executors:                w.Executors,
			AllowConcurrentExecution: w.AllowConcurrentExecution,
		}

		defer c.Shutdown()

		if err := c.Create(); err != nil {
			return err
		}

		if err := c.Exec(ignoreDefaultPackages, ignoreSystemUpdate, ignoreSystemUpgrade); err != nil {
			return err
		}
	}
	return nil
}

func runHooks(when string, hooks []fabricate.Hook) error {
	for _, h := range hooks {
		if h.When == when {
			req, err := http.NewRequest("POST", h.Url, nil)
			if err != nil {
				return err
			}

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
		}
	}
	return nil
}

func main() {
	var env fabricate.StringArray
	flag.Var(&env, "env", "Environment variables.")

	var config string
	flag.StringVar(&config, "config", "fabricate.yaml", "Configuration file.")

	var version bool
	flag.BoolVar(&version, "version", false, "Display version.")

	var ignoreDefaultPackages bool
	flag.BoolVar(&ignoreDefaultPackages, "ignore-default-packages", false, "Ignore default packages.")

	var ignoreSystemUpdate bool
	flag.BoolVar(&ignoreSystemUpdate, "ignore-system-update", false, "Ignore system update.")

	var ignoreSystemUpgrade bool
	flag.BoolVar(&ignoreSystemUpgrade, "ignore-system-upgrade", false, "Ignore system upgrade.")

	var steps fabricate.StringArray
	flag.Var(&steps, "step", "Steps to run.")

	var ignoreSteps fabricate.StringArray
	flag.Var(&ignoreSteps, "ignore-step", "Steps to ignore.")

	flag.Parse()

	if version {
		onVersion()
		os.Exit(0)
	}

	var m fabricate.Fabricate
	if content, err := os.ReadFile(config); err != nil {
		fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
		os.Exit(1)
	} else {
		if err := yaml.Unmarshal([]byte(content), &m); err != nil {
			fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			os.Exit(1)
		}
	}

	switch m.Version {
	case "1.0":
		if err := build10(&m.Workspace, ignoreDefaultPackages, ignoreSystemUpdate, ignoreSystemUpgrade); err != nil {
			fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "err: unsupported version: %s\n", m.Version)
		os.Exit(1)
	}

	/*
		var ext []fabricate.Extension
		for _, e := range m.Workspace.Extensions {
			var filename string
			if fabricate.IsFileExists(e) {
				filename = e
			} else {
				home, err := os.UserHomeDir()
				if err != nil {
					fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
					os.Exit(1)
				}
				f := filepath.Join(home, ".config/fabricate/extensions", e)
				if fabricate.IsFileExists(f) {
					filename = f
				}
			}
			if content, err := os.ReadFile(filename); err != nil {
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
				os.Exit(1)
			} else {
				var ex fabricate.Extension
				if err := yaml.Unmarshal([]byte(content), &ex); err != nil {
					fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
					os.Exit(1)
				}
				ext = append(ext, ex)
			}
		}

		for _, s := range env {
			kv := strings.Split(s, "=")
			if len(kv) != 2 {
				fmt.Fprintln(os.Stderr, "err: invalid format for the --env parameter")
				os.Exit(1)
			}
			m.Workspace.Env[kv[0]] = kv[1]
		}

		var runSteps []string
		for k := range m.Workspace.Pipeline {
			if len(steps) > 0 {
				for _, s := range steps {
					if s == k {
						runSteps = append(runSteps, k)
						break
					}
				}
			} else {
				runSteps = append(runSteps, k)
			}
		}
		if len(ignoreSteps) > 0 {
			runSteps = fabricate.RemoveFromArray(runSteps, ignoreSteps)
		}

		if err := onBuild(&m, runSteps, &ext, ignoreDefaultPackages, ignoreSystemUpdate, ignoreSystemUpgrade); err != nil {
			fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			if err := runHooks("failed", m.Workspace.Hooks); err != nil {
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			}
			if err := runHooks("always", m.Workspace.Hooks); err != nil {
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			}
			fmt.Println("FAILED")
			os.Exit(1)
		} else {
			if err := runHooks("success", m.Workspace.Hooks); err != nil {
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			}
			if err := runHooks("always", m.Workspace.Hooks); err != nil {
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			}
			fmt.Println("SUCCESS")
		}
	*/
}
