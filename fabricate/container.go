// SPDX-License-Identifier: AGPL-3.0-or-later
package fabricate

import (
	"context"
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
)

type Container2 struct {
	ctx                      context.Context
	cli                      *client.Client
	resp                     container.CreateResponse
	Project                  Project
	Env                      map[string]string
	AllowConcurrentExecution bool
	Executors                []Executor
	Extensions               []Extension
	outputDirectory          string
}

func (c *Container2) Create() error {
	c.ctx = context.Background()
	var err error

	if c.cli, err = client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation()); err != nil {
		return err
	}

	reader, err := c.cli.ImagePull(c.ctx, c.Project.Image, image.PullOptions{})
	if err != nil {
		return err
	}
	defer reader.Close()

	prefixWriter := &PrefixedWriter{
		writer: os.Stdout,
		prefix: fmt.Sprintf("[%s]: ", c.Project.Name),
	}

	io.Copy(prefixWriter, reader)

	if c.outputDirectory, err = filepath.Abs(c.Project.Artifacts.OutputDirectory); err != nil {
		return err
	}

	if _, err := os.Stat(c.outputDirectory); os.IsNotExist(err) {
		err := os.MkdirAll(c.outputDirectory, os.ModePerm)
		if err != nil {
			return err
		}
	}

	var mounts []mount.Mount
	for _, m := range c.Project.Mounts {
		if s, err := filepath.Abs(m.Source); err != nil {
			return err
		} else {
			mounts = append(mounts, mount.Mount{
				Type:     mount.TypeBind,
				Source:   s,
				Target:   m.Target,
				ReadOnly: true,
			})
		}
	}

	var env []string
	for k, v := range c.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	for _, e := range c.Extensions {
		for k, v := range e.Env {
			env = append(env, fmt.Sprintf("%s=%s", k, v))
		}
	}

	c.resp, err = c.cli.ContainerCreate(c.ctx, &container.Config{
		Image:      c.Project.Image,
		Cmd:        []string{"/bin/sh"},
		Tty:        true,
		WorkingDir: "/workspace",
		Env:        env,
	}, &container.HostConfig{
		Mounts: append(mounts, mount.Mount{
			Type:   mount.TypeBind,
			Source: c.outputDirectory,
			Target: "/output-directory",
		}),
	}, nil, nil, fmt.Sprintf("fabricate.%s", uuid.Generate().String()))
	if err != nil {
		return err
	}

	if err := c.cli.ContainerStart(c.ctx, c.resp.ID, container.StartOptions{}); err != nil {
		return err
	}

	return nil
}

func (c *Container2) Exec(ignoreDefaultPackages, ignoreSystemUpdate, ignoreSystemUpgrade bool) error {
	var commands [][]string
	if packageManager, err := GetPackageManager(&c.ctx, c.resp.ID, c.cli); err != nil {
		return err
	} else {
		if !ignoreSystemUpdate {
			if command, err := GetPackageManagerUpdateCommand(packageManager); err != nil {
				return err
			} else {
				commands = append(commands, command)
			}
		}
		if !ignoreSystemUpgrade {
			if command, err := GetPackageManagerUpgradeCommand(packageManager); err != nil {
				return err
			} else {
				commands = append(commands, command)
			}
		}

		var packages []string
		if !ignoreDefaultPackages {
			packages = append(packages, GetPackageManagerDefaultPackages(packageManager)...)
		}
		for _, e := range c.Extensions {
			packages = append(packages, e.Packages...)
		}
		packages = append(packages, c.Project.Packages...)
		if len(packages) > 0 {
			if command, err := GetPackageManagerInstallCommand(packageManager, packages); err != nil {
				return err
			} else {
				commands = append(commands, command)
			}
		}
	}

	if len(c.Project.Repositories) > 0 {
		for _, r := range c.Project.Repositories {
			switch r.Vcs {
			case "mercurial":
				if r.Ref != "" {
					commands = append(commands, []string{"hg", "clone", "--branch", r.Ref, r.Uri})
				} else {
					commands = append(commands, []string{"hg", "clone", r.Uri})
				}
			default:
				commands = append(commands, []string{"git", "config", "--global", "core.sshCommand", "ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null"})
				if r.Ref != "" {
					commands = append(commands, []string{"git", "clone", "--branch", r.Ref, "--single-branch", r.Uri})
				} else {
					commands = append(commands, []string{"git", "clone", "--single-branch", r.Uri})
				}
			}
		}
	}

	var extSource strings.Builder
	for _, e := range c.Extensions {
		extSource.WriteString(e.Source + "\n")
	}

	for _, s := range c.Project.Pipeline {
		/*if !ArrayContains(runSteps, k) {
			continue
		}*/
		lines := strings.Split(s.Source, "\n")
		var trimmed []string
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				trimmed = append(trimmed, l)
			}
		}
		var sb strings.Builder
		sb.WriteString(extSource.String())
		sb.WriteString(strings.Join(trimmed, " && "))
		commands = append(commands, []string{"/bin/bash", "-xc", sb.String()})
	}

	uid := strconv.Itoa(os.Getuid())
	gid := strconv.Itoa(os.Getgid())
	for _, a := range c.Project.Artifacts.Files {
		hostTargetDirectory := filepath.Join(c.outputDirectory, a.TargetDirectory)
		if _, err := os.Stat(hostTargetDirectory); os.IsNotExist(err) {
			err := os.MkdirAll(hostTargetDirectory, os.ModePerm)
			if err != nil {
				return err
			}
		}
		targetDirectory := filepath.Join("/output-directory", a.TargetDirectory)
		targetFile := filepath.Join(targetDirectory, filepath.Base(a.Source))
		commands = append(commands, []string{"/bin/bash", "-xc", fmt.Sprintf("cp -rLf %s %s && chown -R %s:%s %s", a.Source, targetDirectory, uid, gid, targetFile)})
	}

	var env []string
	for k, v := range c.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	for k, v := range c.Project.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	for _, cmd := range commands {
		execConfig := container.ExecOptions{
			Cmd:          cmd,
			AttachStdout: true,
			AttachStderr: true,
			Tty:          true,
			WorkingDir:   "/workspace",
			Env:          env,
		}

		execID, err := c.cli.ContainerExecCreate(c.ctx, c.resp.ID, execConfig)
		if err != nil {
			return err
		}

		execResp, err := c.cli.ContainerExecAttach(c.ctx, execID.ID, container.ExecStartOptions{})
		if err != nil {
			return err
		}
		defer execResp.Close()

		stdoutWriter := &PrefixedWriter{
			writer: os.Stdout,
			prefix: fmt.Sprintf("[%s]: ", c.Project.Name),
		}

		stderrWriter := &PrefixedWriter{
			writer: os.Stderr,
			prefix: fmt.Sprintf("[%s]: ", c.Project.Name),
		}

		_, err = stdcopy.StdCopy(stdoutWriter, stderrWriter, execResp.Reader)
		if err != nil {
			return err
		}

		inspectResp, err := c.cli.ContainerExecInspect(c.ctx, execID.ID)
		if err != nil {
			return err
		}

		if inspectResp.ExitCode != 0 {
			return fmt.Errorf("command failed with exit code %d: %s", inspectResp.ExitCode, strings.Join(cmd, " "))
		}
	}
	return nil
}

func (c *Container2) Shutdown() error {
	defer c.cli.Close()
	timeout := 2
	if err := c.cli.ContainerStop(c.ctx, c.resp.ID, container.StopOptions{
		Timeout: &timeout}); err != nil {
		return err
	}

	if err := c.cli.ContainerRemove(c.ctx, c.resp.ID, container.RemoveOptions{}); err != nil {
		return err
	}
	return nil
}

/*
type Container struct {
	ctx             context.Context
	cli             *client.Client
	m               *Fabricate
	ext             *[]Extension
	outputDirectory string
	resp            container.CreateResponse
	env             []string
}

func (c *Container) Create(m *Fabricate, ext *[]Extension) error {
	c.ctx = context.Background()
	c.m = m
	c.ext = ext
	var err error
	if c.cli, err = client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation()); err != nil {
		return err
	}

	reader, err := c.cli.ImagePull(c.ctx, m.Workspace.Image, image.PullOptions{})
	if err != nil {
		return err
	}
	io.Copy(os.Stdout, reader)

	if c.outputDirectory, err = filepath.Abs(m.Workspace.Artifacts.OutputDirectory); err != nil {
		return err
	}

	if _, err := os.Stat(c.outputDirectory); os.IsNotExist(err) {
		err := os.MkdirAll(c.outputDirectory, os.ModePerm)
		if err != nil {
			return err
		}
	}

	var mounts []mount.Mount
	for _, m := range m.Workspace.Mounts {
		if s, err := filepath.Abs(m.Source); err != nil {
			return err
		} else {
			mounts = append(mounts, mount.Mount{
				Type:     mount.TypeBind,
				Source:   s,
				Target:   m.Target,
				ReadOnly: true,
			})
		}
	}

	for k, v := range m.Workspace.Env {
		c.env = append(c.env, fmt.Sprintf("%s=%s", k, v))
	}

	for _, e := range *ext {
		for k, v := range e.Env {
			c.env = append(c.env, fmt.Sprintf("%s=%s", k, v))
		}
	}

	c.resp, err = c.cli.ContainerCreate(c.ctx, &container.Config{
		Image:      m.Workspace.Image,
		Cmd:        []string{"/bin/sh"},
		Tty:        true,
		WorkingDir: "/workspace",
		Env:        c.env,
	}, &container.HostConfig{
		Mounts: append(mounts, mount.Mount{
			Type:   mount.TypeBind,
			Source: c.outputDirectory,
			Target: "/output-directory",
		}),
	}, nil, nil, fmt.Sprintf("fabricate.%s", uuid.Generate().String()))
	if err != nil {
		return err
	}

	if err := c.cli.ContainerStart(c.ctx, c.resp.ID, container.StartOptions{}); err != nil {
		return err
	}
	return nil
}

func (c *Container) Exec(runSteps []string, ignoreDefaultPackages, ignoreSystemUpdate, ignoreSystemUpgrade bool) error {
	var commands [][]string
	if packageManager, err := GetPackageManager(&c.ctx, c.resp.ID, c.cli); err != nil {
		return err
	} else {
		if !ignoreSystemUpdate {
			if command, err := GetPackageManagerUpdateCommand(packageManager); err != nil {
				return err
			} else {
				commands = append(commands, command)
			}
		}
		if !ignoreSystemUpgrade {
			if command, err := GetPackageManagerUpgradeCommand(packageManager); err != nil {
				return err
			} else {
				commands = append(commands, command)
			}
		}

		var packages []string
		if !ignoreDefaultPackages {
			packages = append(packages, GetPackageManagerDefaultPackages(packageManager)...)
		}
		for _, e := range *c.ext {
			packages = append(packages, e.Packages...)
		}
		packages = append(packages, c.m.Workspace.Packages...)
		if len(packages) > 0 {
			if command, err := GetPackageManagerInstallCommand(packageManager, packages); err != nil {
				return err
			} else {
				commands = append(commands, command)
			}
		}
	}

	if len(c.m.Workspace.Repositories) > 0 {
		commands = append(commands, []string{"git", "config", "--global", "core.sshCommand", "ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null"})

		for _, r := range c.m.Workspace.Repositories {
			commands = append(commands, []string{"git", "clone", r})
		}
	}

	var extSource strings.Builder
	for _, e := range *c.ext {
		extSource.WriteString(e.Source + "\n")
	}

	for k, s := range c.m.Workspace.Pipeline {
		if !ArrayContains(runSteps, k) {
			continue
		}
		lines := strings.Split(s, "\n")
		var trimmed []string
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				trimmed = append(trimmed, l)
			}
		}
		var sb strings.Builder
		sb.WriteString(extSource.String())
		sb.WriteString(strings.Join(trimmed, " && "))
		commands = append(commands, []string{"/bin/bash", "-xc", sb.String()})
	}

	uid := strconv.Itoa(os.Getuid())
	gid := strconv.Itoa(os.Getgid())
	for _, a := range c.m.Workspace.Artifacts.Items {
		hostTargetDirectory := filepath.Join(c.outputDirectory, a.TargetDirectory)
		if _, err := os.Stat(hostTargetDirectory); os.IsNotExist(err) {
			err := os.MkdirAll(hostTargetDirectory, os.ModePerm)
			if err != nil {
				return err
			}
		}
		targetDirectory := filepath.Join("/output-directory", a.TargetDirectory)
		targetFile := filepath.Join(targetDirectory, filepath.Base(a.Source))
		commands = append(commands, []string{"/bin/bash", "-xc", fmt.Sprintf("cp -rLf %s %s && chown -R %s:%s %s", a.Source, targetDirectory, uid, gid, targetFile)})
	}

	for _, cmd := range commands {
		execConfig := container.ExecOptions{
			Cmd:          cmd,
			AttachStdout: true,
			AttachStderr: true,
			Tty:          true,
			WorkingDir:   "/workspace",
			Env:          c.env,
		}

		execID, err := c.cli.ContainerExecCreate(c.ctx, c.resp.ID, execConfig)
		if err != nil {
			return err
		}

		execResp, err := c.cli.ContainerExecAttach(c.ctx, execID.ID, container.ExecStartOptions{})
		if err != nil {
			return err
		}
		defer execResp.Close()

		if _, err := stdcopy.StdCopy(os.Stdout, os.Stderr, execResp.Reader); err != nil {
			return err
		}

		inspectResp, err := c.cli.ContainerExecInspect(c.ctx, execID.ID)
		if err != nil {
			return err
		}

		if inspectResp.ExitCode != 0 {
			return fmt.Errorf("command failed with exit code %d: %s", inspectResp.ExitCode, strings.Join(cmd, " "))
		}
	}
	return nil
}

func (c *Container) Shutdown() error {
	defer c.cli.Close()
	timeout := 2
	if err := c.cli.ContainerStop(c.ctx, c.resp.ID, container.StopOptions{
		Timeout: &timeout}); err != nil {
		return err
	}

	if err := c.cli.ContainerRemove(c.ctx, c.resp.ID, container.RemoveOptions{}); err != nil {
		return err
	}
	return nil
}
*/
