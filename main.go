package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/docker/distribution/uuid"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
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

	var outputDirectory string
	if outputDirectory, err = filepath.Abs(m.Artifacts.OutputDirectory); err != nil {
		return err
	}

	if _, err := os.Stat(outputDirectory); os.IsNotExist(err) {
		err := os.MkdirAll(outputDirectory, os.ModePerm)
		if err != nil {
			return err
		}
	}

	resp, err := cli.ContainerCreate(ctx, &container.Config{
		Image:      m.Image,
		Cmd:        []string{"/bin/sh"},
		Tty:        true,
		WorkingDir: "/workspace",
	}, &container.HostConfig{
		Mounts: []mount.Mount{
			{
				Type:   mount.TypeBind,
				Source: outputDirectory,
				Target: "/output-directory",
			},
		},
	}, nil, nil, fmt.Sprintf("fabricate.%s.%s", m.Image, uuid.Generate().String()))
	if err != nil {
		return err
	}

	if err := cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return err
	}

	commands := [][]string{
		{"pacman", "-Syu", "--noconfirm"},
		{"pacman", "-S", "--noconfirm", "git", "make", "gcc"},
	}

	if len(m.Packages) > 0 {
		command := []string{"pacman", "-S", "--noconfirm"}
		command = append(command, m.Packages...)
		commands = append(commands, command)
	}

	for _, r := range m.Repositories {
		commands = append(commands, []string{"git", "clone", r})
	}

	for _, s := range m.Pipeline {
		lines := strings.Split(s, "\n")
		var trimmed []string
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				trimmed = append(trimmed, l)
			}
		}
		l := strings.Join(trimmed, " && ")
		commands = append(commands, []string{"/bin/bash", "-xc", l})
	}

	uid := strconv.Itoa(os.Getuid())
	gid := strconv.Itoa(os.Getgid())
	for _, a := range m.Artifacts.Items {
		hostTargetDirectory := filepath.Join(outputDirectory, a.TargetDirectory)
		if _, err := os.Stat(hostTargetDirectory); os.IsNotExist(err) {
			err := os.MkdirAll(hostTargetDirectory, os.ModePerm)
			if err != nil {
				return err
			}
		}
		targetDirectory := filepath.Join("/output-directory", a.TargetDirectory)
		targetFile := filepath.Join(targetDirectory, filepath.Base(a.Source))
		commands = append(commands, []string{"/bin/bash", "-xc", fmt.Sprintf("cp -rf %s %s && chown -R %s:%s %s", a.Source, targetDirectory, uid, gid, targetFile)})
	}

	for _, cmd := range commands {
		execConfig := container.ExecOptions{
			Cmd:          cmd,
			AttachStdout: true,
			AttachStderr: true,
			Tty:          true,
			WorkingDir:   "/workspace",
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

		inspectResp, err := cli.ContainerExecInspect(ctx, execID.ID)
		if err != nil {
			return err
		}

		if inspectResp.ExitCode != 0 {
			return fmt.Errorf("command failed with exit code %d: %s", inspectResp.ExitCode, strings.Join(cmd, " "))
		}
	}

	timeout := 2
	if err := cli.ContainerStop(ctx, resp.ID, container.StopOptions{
		Timeout: &timeout}); err != nil {
		return err
	}

	if err := cli.ContainerRemove(ctx, resp.ID, container.RemoveOptions{}); err != nil {
		return err
	}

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
					fmt.Println("err: ", err.Error())
					fmt.Println("FAILED")
					os.Exit(1)
				} else {
					fmt.Println("SUCCESS")
				}
			}
		}
	}
}
