package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"gopkg.in/yaml.v3"
)

func onVersion() {
	print("0.0.0")
}

func onBuild(m Model) error {
	ctx := context.Background()
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return err
	}
	defer cli.Close()

	reader, err := cli.ImagePull(ctx, m.Image, image.PullOptions{})
	if err != nil {
		return err
	}
	io.Copy(os.Stdout, reader)

	resp, err := cli.ContainerCreate(ctx, &container.Config{
		Image:      m.Image,
		Cmd:        []string{"/bin/sh"},
		Tty:        true,
		WorkingDir: "/workspace",
	}, nil, nil, nil, m.Image+".RANDOM") // TODO: Generate random name.
	if err != nil {
		return err
	}

	if err := cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return err
	}

	commands := [][]string{
		{"pacman", "-Syu", "--noconfirm"},
		{"pacman", "-S", "git", "--noconfirm"},
	}

	for _, r := range m.Repositories {
		commands = append(commands, []string{"git", "clone", r})
	}

	for _, cmd := range commands {
		execConfig := container.ExecOptions{
			Cmd:          cmd,
			AttachStdout: true,
			AttachStderr: true,
		}

		execID, err := cli.ContainerExecCreate(ctx, resp.ID, execConfig)
		if err != nil {
			return err
		}

		execResp, err := cli.ContainerExecAttach(ctx, execID.ID, container.ExecStartOptions{})
		if err != nil {
			return err
		}
		defer execResp.Close()

		if _, err := stdcopy.StdCopy(os.Stdout, os.Stderr, execResp.Reader); err != nil {
			return err
		}
	}

	timeout := 10
	if err := cli.ContainerStop(ctx, resp.ID, container.StopOptions{
		Timeout: &timeout}); err != nil {
		return err
	}

	if err := cli.ContainerRemove(ctx, resp.ID, container.RemoveOptions{}); err != nil {
		return err
	}

	fmt.Println("Container stopped and removed successfully")

	return nil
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
		case "build":
			fabricateFiles := args[1:]
			if len(fabricateFiles) == 0 {
				fabricateFiles = append(fabricateFiles, "fabricate.yaml")
			}
			for _, ff := range fabricateFiles {
				fmt.Printf("build: %s", ff)
				content, err := os.ReadFile(ff)
				if err != nil {
					panic(err)
				}

				var m Model
				if err := yaml.Unmarshal([]byte(content), &m); err != nil {
					panic(err)
				}
				if err := onBuild(m); err != nil {
					panic(err)
				}
			}
		}
	}

}
