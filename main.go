package main

import "flag"

func onVersion() {
	print("0.0.0")
}

func main() {
	var verbose bool
	flag.BoolVar(&verbose, "verbose", false, "Verbose")
	flag.Parse()

	args := flag.Args()
	for _, a := range args {
		switch a {
		case "version":
			onVersion()
		}
	}
}
