// SPDX-License-Identifier: AGPL-3.0-or-later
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

type Secret struct {
	Source string `yaml:"source"`
	Path   string `yaml:"path"`
}

type Executor struct {
	Cpus    float32 `yaml:"cpus"`
	Memory  string  `yaml:"memory"`
	Host    string  `yaml:"host"`
	CaCert  string  `yaml:"ca-cert"`
	TlsCert string  `yaml:"tls-cert"`
	TlsKey  string  `yaml:"tls-key"`
}

type Repository struct {
	Uri string `yaml:"uri"`
	Ref string `yaml:"ref"`
	Vcs string `yaml:"vcs"`
}

type Project struct {
	Name         string                `yaml:"name"`
	Description  string                `yaml:"description"`
	Image        string                `yaml:"image"`
	Executor     string                `yaml:"executor"`
	Packages     []string              `yaml:"packages"`
	Repositories map[string]Repository `yaml:"repositories"`
	Extensions   []string              `yaml:"extensions"`
	Env          map[string]string     `yaml:"env"`
	Secrets      map[string]Secret     `yaml:"secrets"`
	Pipeline     map[string]BuildStep  `yaml:"pipeline"`
	Hooks        []Hook                `yaml:"hooks"`
	Artifacts    Artifacts             `yaml:"artifacts"`
	Mounts       []Mount               `yaml:"mounts"`
}

type BuildStep struct {
	Name         string   `yaml:"name"`
	Dependencies []string `yaml:"dependencies"`
	Timeout      int      `yaml:"timeout"`
	Retries      int      `yaml:"retries"`
	RetryDelay   int      `yaml:"retry-delay"`
	Source       string   `yaml:"source"`
}

type Workspace struct {
	Name                     string            `yaml:"name"`
	Description              string            `yaml:"description"`
	Projects                 []Project         `yaml:"projects"`
	Executors                []Executor        `yaml:"executors"`
	Env                      map[string]string `yaml:"env"`
	AllowConcurrentExecution bool              `yaml:"allow-concurrent-execution"`
}

type Fabricate struct {
	Version   string    `yaml:"version"`
	Workspace Workspace `yaml:"workspace"`
}

type Extension struct {
	Packages []string          `yaml:"packages"`
	Env      map[string]string `yaml:"env"`
	Source   string            `yaml:"source"`
}
