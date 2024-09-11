package fabricate

type Hook struct {
	When string `yaml:"when"`
	Url  string `yaml:"url"`
}

type Mount struct {
	Source string `yaml:"source"`
	Target string `yaml:"target"`
}

type Item struct {
	Source          string `yaml:"source"`
	TargetDirectory string `yaml:"target-directory"`
}

type Artifacts struct {
	OutputDirectory string `yaml:"output-directory"`
	Items           []Item `yaml:"items"`
}

type Fabricate struct {
	Image        string            `yaml:"image"`
	Repositories []string          `yaml:"repositories"`
	Packages     []string          `yaml:"packages"`
	Pipeline     map[string]string `yaml:"pipeline"`
	Hooks        []Hook            `yaml:"hooks"`
	Artifacts    Artifacts         `yaml:"artifacts"`
	Mounts       []Mount           `yaml:"mounts"`
	Env          map[string]string `yaml:"env"`
	Extensions   []string          `yaml:"extensions"`
}

type Extension struct {
	Packages []string          `yaml:"packages"`
	Env      map[string]string `yaml:"env"`
	Source   string            `yaml:"source"`
}
