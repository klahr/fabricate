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

	"git.sr.ht/~klahr/fabricate/fabricate"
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

func onBuild(m *fabricate.Model, ignoreDefaultPackages bool) error {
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

	var mounts []mount.Mount
	for _, m := range m.Mounts {
		if s, err := filepath.Abs(m.Source); err != nil {
			return err
		} else {
			mounts = append(mounts, mount.Mount{
				Type:   mount.TypeBind,
				Source: s,
				Target: m.Target,
			})
		}
	}

	var env []string
	for k, v := range m.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	resp, err := cli.ContainerCreate(ctx, &container.Config{
		Image:      m.Image,
		Cmd:        []string{"/bin/sh"},
		Tty:        true,
		WorkingDir: "/workspace",
		Env:        env,
	}, &container.HostConfig{
		Mounts: append(mounts, mount.Mount{
			Type:   mount.TypeBind,
			Source: outputDirectory,
			Target: "/output-directory",
		}),
	}, nil, nil, fmt.Sprintf("fabricate.%s", uuid.Generate().String()))
	if err != nil {
		return err
	}

	if err := cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return err
	}

	var commands [][]string
	if packageManager, err := fabricate.GetPackageManager(&ctx, resp.ID, cli); err != nil {
		return err
	} else {
		if command, err := fabricate.GetPackageManagerUpdateCommand(packageManager); err != nil {
			return err
		} else {
			commands = append(commands, command)
		}
		if !ignoreDefaultPackages {
			defaultPackages := fabricate.GetPackageManagerDefaultPackages(packageManager)
			if command, err := fabricate.GetPackageManagerInstallCommand(packageManager, append(m.Packages, defaultPackages...)); err != nil {
				return err
			} else {
				commands = append(commands, command)
			}
		}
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
	var env StringArray
	flag.Var(&env, "env", "Environment variables.")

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
	if err := onBuild(&m, ignoreDefaultPackages); err != nil {
		fmt.Println("err: ", err.Error())
		fmt.Println("FAILED")
		os.Exit(1)
	} else {
		fmt.Println("SUCCESS")
	}
}
