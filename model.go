package main

type Hook struct {
	When string `yaml:"string"`
	Run  string `yaml:"run"`
	Url  string `yaml:"url"`
}

type Model struct {
	Image          string            `yaml:"image"`
	Node           string            `yaml:"node"`
	Repositories   []string          `yaml:"repositories"`
	Packages       []string          `yaml:"packages"`
	Steps          map[string]string `yaml:"steps"`
	PostBuildHooks []Hook            `yaml:"post-build-hooks"`
}
