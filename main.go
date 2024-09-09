package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"git.sr.ht/~klahr/fabricate/fabricate"
	"gopkg.in/yaml.v3"
)

func onVersion() {
	print("0.0.0")
}

func onBuild(m *fabricate.Model, ignoreDefaultPackages bool, secrets StringArray) error {
	c := fabricate.Container{}
	defer c.Shutdown()

	if err := c.Create(m); err != nil {
		return err
	}

	if err := c.Exec(ignoreDefaultPackages); err != nil {
		return err
	}

	return nil
}

func main() {
	var env StringArray
	flag.Var(&env, "env", "Environment variables.")

	var secrets StringArray
	flag.Var(&secrets, "secret", "Secret values.")

	var config string
	flag.StringVar(&config, "config", "fabricate.yaml", "Configuration file.")

	var version bool
	flag.BoolVar(&version, "version", false, "Display version.")

	var ignoreDefaultPackages bool
	flag.BoolVar(&ignoreDefaultPackages, "ignore-default-package", false, "Ignore default packages.")

	flag.Parse()

	if version {
		onVersion()
		os.Exit(0)
	}

	content, err := os.ReadFile(config)
	if err != nil {
		panic(err)
	}

	var m fabricate.Model
	if err := yaml.Unmarshal([]byte(content), &m); err != nil {
		panic(err)
	}
	for _, s := range env {
		kv := strings.Split(s, "=")
		if len(kv) != 2 {
			fmt.Println("err: bad format on --env")
			os.Exit(1)
		}
		m.Env[kv[0]] = kv[1]
	}
	if err := onBuild(&m, ignoreDefaultPackages, secrets); err != nil {
		fmt.Println("err: ", err.Error())
		fmt.Println("FAILED")
		os.Exit(1)
	} else {
		fmt.Println("SUCCESS")
	}
}
