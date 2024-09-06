package main

type Hook struct {
	When string `yaml:"string"`
	Run  string `yaml:"run"`
	Url  string `yaml:"url"`
}

type Item struct {
	Source          string `yaml:"source"`
	TargetDirectory string `yaml:"target-directory"`
}

type Artifacts struct {
	OutputDirectory string `yaml:"output-directory"`
	Items           []Item `yaml:"items"`
}

type Model struct {
	Image          string            `yaml:"image"`
	Node           string            `yaml:"node"`
	Repositories   []string          `yaml:"repositories"`
	Packages       []string          `yaml:"packages"`
	Steps          map[string]string `yaml:"steps"`
	PostBuildHooks []Hook            `yaml:"post-build-hooks"`
	Artifacts      Artifacts         `yaml:"artifacts"`
}
