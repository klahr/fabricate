package main

type Step struct {
	Name string `yaml:"name"`
	Run  string `yaml:"run"`
}

type Hook struct {
	When string `yaml:"string"`
	Run  string `yaml:"run"`
	Url  string `yaml:"url"`
}

type Model struct {
	Image          string   `yaml:"image"`
	Node           string   `yaml:"node"`
	Repositories   []string `yaml:"repositories"`
	Packages       []string `yaml:"packages"`
	Steps          []Step   `yaml:"step"`
	PostBuildHooks []Hook   `yaml:"post-build-hooks"`
}
