package fabricate

type Args struct {
	Env                   StringArray
	Config                string
	Version               bool
	IgnoreDefaultPackages bool
	IgnoreSystemUpdate    bool
	IgnoreSystemUpgrade   bool
	NoCachedImage         bool
	KeepRunning           bool
}
