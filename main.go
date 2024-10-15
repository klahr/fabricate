// SPDX-License-Identifier: AGPL-3.0-or-later
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"git.sr.ht/~klahr/fabricate/fabricate"
	"gopkg.in/yaml.v3"
)

func onVersion() {
	print("0.1.0")
}

func build10(f *fabricate.Fabricate, args fabricate.Args) bool {
	if f.AllowConcurrentExecution {
		var wg sync.WaitGroup
		errCh := make(chan error, 2)
		for _, p := range f.Projects {
			wg.Add(1)
			go buildProject10(&wg, f, &p, args, errCh)
		}
		wg.Wait()

		close(errCh)

		ok := true
		for err := range errCh {
			if err != nil {
				ok = false
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			}
		}
		return ok
	} else {
		errCh := make(chan error, 2)
		for _, p := range f.Projects {
			buildProject10(nil, f, &p, args, errCh)
		}

		close(errCh)

		ok := true
		for err := range errCh {
			if err != nil {
				ok = false
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			}
		}
		return ok
	}
}

func getExtensions(filenames []string) []fabricate.Extension {
	var ext []fabricate.Extension

	for _, e := range filenames {
		var filename string
		if fabricate.IsFileExists(e) {
			filename = e
		} else {
			home, err := os.UserHomeDir()
			if err != nil {
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
				exit(1)
			}
			f := filepath.Join(home, ".config/fabricate/extensions", e)
			if fabricate.IsFileExists(f) {
				filename = f
			}
		}
		if content, err := os.ReadFile(filename); err != nil {
			fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			exit(1)
		} else {
			var ex fabricate.Extension
			if err := yaml.Unmarshal([]byte(content), &ex); err != nil {
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
				exit(1)
			}
			ext = append(ext, ex)
		}
	}

	return ext
}

func buildProject10(wg *sync.WaitGroup, f *fabricate.Fabricate, p *fabricate.Project, args fabricate.Args, errCh chan<- error) {
	if wg != nil {
		defer wg.Done()
	}
	env := make(map[string]string)
	for key, value := range f.Env {
		env[key] = value
	}
	for key, value := range p.Env {
		env[key] = value
	}
	for _, ext := range getExtensions(p.Extensions) {
		for key, value := range ext.Env {
			env[key] = value
		}
	}
	c := fabricate.Container{
		Project:                  *p,
		Env:                      env,
		Executors:                f.Executors,
		AllowConcurrentExecution: f.AllowConcurrentExecution,
		Extensions:               getExtensions(p.Extensions),
	}

	if args.KeepRunning {
		defer func() {
			password := fabricate.GetRandomString(6)
			fmt.Printf("%s INFO [%s] - Connect to container: root@localhost -p %d (password: %s)\n", c.GetElapsedTimef(), p.Name, c.SshPort, password)
			fmt.Printf("%s INFO [%s] - Terminate container: docker rm -f %s\n", c.GetElapsedTimef(), p.Name, c.GetId())
			c.StartSshServer(password)
			c.Shutdown()
		}()
	} else {
		defer c.Shutdown()
	}

	if err := c.Create(args); err != nil {
		errCh <- err
		return
	}

	if err := c.Exec(); err != nil {
		errCh <- err
		fmt.Printf("%s INFO [%s] - FAILED\n", c.GetElapsedTimef(), p.Name)
		return
	}

	fmt.Printf("%s INFO [%s] - SUCCESS\n", c.GetElapsedTimef(), p.Name)
	errCh <- nil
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

func exit(code int) {
	switch code {
	case 1:
		fmt.Print("FAILED")
	case 2:
		fmt.Print("ALERT")
	default:
		fmt.Print("SUCCESS")
	}
	os.Exit(code)
}

func main() {
	var args fabricate.Args
	flag.Var(&args.Env, "env", "Environment variables.")
	flag.StringVar(&args.Config, "config", "fabricate.yaml", "Configuration file.")
	flag.BoolVar(&args.Version, "version", false, "Display version.")
	flag.BoolVar(&args.IgnoreDefaultPackages, "ignore-default-packages", false, "Ignore default packages.")
	flag.BoolVar(&args.IgnoreSystemUpdate, "ignore-system-update", false, "Ignore system update.")
	flag.BoolVar(&args.IgnoreSystemUpgrade, "ignore-system-upgrade", false, "Ignore system upgrade.")
	flag.BoolVar(&args.NoCachedImage, "no-cached-image", false, "Do not use cached Docker image.")
	flag.BoolVar(&args.KeepRunning, "keep-running", false, "Enable SSH server in container and let it run for specified seconds.")

	/*
		var steps fabricate.StringArray
		flag.Var(&steps, "step", "Steps to run.")

		var ignoreSteps fabricate.StringArray
		flag.Var(&ignoreSteps, "ignore-step", "Steps to ignore.")
	*/

	flag.Parse()

	if args.Version {
		onVersion()
		exit(0)
	}

	m := fabricate.Fabricate{
		AllowConcurrentExecution: true,
	}
	if content, err := os.ReadFile(args.Config); err != nil {
		fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
		exit(1)
	} else {
		if err := yaml.Unmarshal([]byte(content), &m); err != nil {
			fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
			exit(1)
		}
	}

	switch m.Version {
	case "1.0":
		if !build10(&m, args) {
			if err := runHooks("failed", m.Hooks); err != nil {
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
				exit(2)
			}
			if err := runHooks("always", m.Hooks); err != nil {
				fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
				exit(2)
			}
			exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "err: unsupported version: %s\n", m.Version)
		exit(1)
	}
	if err := runHooks("success", m.Hooks); err != nil {
		fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
		exit(2)
	}
	if err := runHooks("always", m.Hooks); err != nil {
		fmt.Fprintf(os.Stderr, "err: %s\n", err.Error())
		exit(2)
	}
	exit(0)
}
