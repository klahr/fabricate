// SPDX-License-Identifier: AGPL-3.0-or-later
package fabricate

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/docker/distribution/uuid"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/docker/go-connections/nat"
)

type Container struct {
	ctx                      context.Context
	cli                      *client.Client
	resp                     container.CreateResponse
	Project                  Project
	Env                      map[string]string
	AllowConcurrentExecution bool
	Executors                []Executor
	Extensions               []Extension
	outputDirectory          string
	timer                    time.Time
	sshPort                  int
}

func (c *Container) getPrefix() string {
	return fmt.Sprintf("%s INFO [%s] - ", c.GetElapsedTimef(), c.Project.Name)
}

func (c *Container) GetElapsedTimef() string {
	elapsed := time.Since(c.timer)
	hours := int(elapsed.Hours())
	minutes := int(elapsed.Minutes()) % 60
	seconds := int(elapsed.Seconds()) % 60
	milliseconds := int(elapsed.Milliseconds()) % 1000
	return fmt.Sprintf("%02d:%02d:%02d.%03d", hours, minutes, seconds, milliseconds)
}

func (c *Container) Create(args Args) error {
	c.timer = time.Now()
	c.ctx = context.Background()
	if p, err := findFreePort(2222); err != nil {
		return err
	} else {
		c.sshPort = p
	}
	var err error

	if c.cli, err = client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation()); err != nil {
		return err
	}

	c.cli.NegotiateAPIVersion(context.Background())

	if info, err := c.cli.Info(context.Background()); err != nil {
		return err
	} else {
		fmt.Printf("%s INFO [%s] - Connected to Docker daemon: %s\n", c.GetElapsedTimef(), c.Project.Name, info.Name)
	}
	for key, value := range c.Env {
		fmt.Printf("%s INFO [%s] - %s=%s\n", c.GetElapsedTimef(), c.Project.Name, key, value)
	}

	reader, err := c.cli.ImagePull(c.ctx, c.Project.Image, image.PullOptions{})
	if err != nil {
		return err
	}
	defer reader.Close()

	prefixWriter := &PrefixedWriter{
		writer: os.Stdout,
		prefix: c.getPrefix(),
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

	cmd := []string{"/bin/sh"}
	if len(mounts) > 0 {
		cmd = append(cmd, "-xc")
		var c strings.Builder
		for _, m := range mounts {
			c.WriteString("mkdir -p " + filepath.Dir(m.Target) + " && ")
		}
		c.WriteString("/bin/sh")
		cmd = append(cmd, c.String())
	}

	imageName := c.getImageName(c.getHash())
	exists, err := c.imageExist(imageName + ":latest")
	if err != nil {
		return err
	}

	var projectImage string
	if !exists || args.NoCachedImage {
		projectImage = c.Project.Image
	} else {
		projectImage = imageName
	}
	c.resp, err = c.cli.ContainerCreate(c.ctx, &container.Config{
		Image:      projectImage,
		Cmd:        cmd,
		Tty:        true,
		WorkingDir: "/workspace",
		Env:        c.getEnv(),
		ExposedPorts: nat.PortSet{
			"22/tcp": struct{}{},
		},
	}, &container.HostConfig{
		Mounts: append(mounts, mount.Mount{
			Type:   mount.TypeBind,
			Source: c.outputDirectory,
			Target: "/output-directory",
		}),
		PortBindings: nat.PortMap{"22/tcp": []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: strconv.FormatInt(int64(c.sshPort), 10)}}},
	}, nil, nil, fmt.Sprintf("fabricate.%s", uuid.Generate().String()))
	if err != nil {
		return err
	}

	if err := c.cli.ContainerStart(c.ctx, c.resp.ID, container.StartOptions{}); err != nil {
		return err
	}

	if !exists || args.NoCachedImage {
		c.Setup(args)
	}

	return nil
}

func (c *Container) commitContainerAsImage(cli *client.Client, containerId, imageName string) error {
	ctx := context.Background()

	if _, err := cli.ContainerCommit(ctx, containerId, container.CommitOptions{
		Reference: imageName,
		Comment:   "Created from container " + containerId,
		Config: &container.Config{
			Labels: map[string]string{
				"created_from": containerId,
			},
		},
	}); err != nil {
		return err
	}

	return nil
}

func (c *Container) getHash() string {
	var sb strings.Builder
	sb.WriteString(c.Project.Image)

	for _, p := range c.Project.Packages {
		sb.WriteString(p)
	}

	for _, e := range c.Project.Extensions {
		sb.WriteString(e)
	}

	h := md5.New()
	io.WriteString(h, sb.String())
	hash := h.Sum(nil)

	return hex.EncodeToString(hash)
}

func (c *Container) getImageName(hash string) string {
	return fmt.Sprintf("fabricate.image.%s", hash)
}

func (c *Container) imageExist(name string) (bool, error) {
	if images, err := c.cli.ImageList(c.ctx, image.ListOptions{}); err != nil {
		return false, err
	} else {
		for _, i := range images {
			for _, tag := range i.RepoTags {
				if tag == name {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

func (c *Container) getEnv() []string {
	var env []string
	for k, v := range c.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	for k, v := range c.Project.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	for _, e := range os.Environ() {
		kv := strings.SplitN(e, "=", 2)
		if ArrayContains(c.Project.Secrets, kv[0]) {
			env = append(env, e)
		}
	}
	return env
}

func (c *Container) Setup(args Args) error {
	if packageManager, err := GetPackageManager(&c.ctx, c.resp.ID, c.cli); err != nil {
		return err
	} else {
		var commands [][]string
		if !args.IgnoreSystemUpdate {
			if command, err := GetPackageManagerUpdateCommand(packageManager); err != nil {
				return err
			} else {
				commands = append(commands, command)
			}
		}
		if !args.IgnoreSystemUpgrade {
			if command, err := GetPackageManagerUpgradeCommand(packageManager); err != nil {
				return err
			} else {
				commands = append(commands, command)
			}
		}

		var packages []string
		if !args.IgnoreDefaultPackages {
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
		for _, cmd := range commands {
			c.exec(cmd)
		}
	}

	if !args.NoCachedImage {
		imageName := c.getImageName(c.getHash())
		if err := c.commitContainerAsImage(c.cli, c.resp.ID, imageName); err != nil {
			return err
		}
	}

	return nil
}

func (c *Container) Exec() error {
	var commands [][]string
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
		commands = append(commands, []string{"/bin/sh", "-xc", sb.String()})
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
		commands = append(commands, []string{"/bin/sh", "-xc", fmt.Sprintf("cp -rLf %s %s && chown -R %s:%s %s", a.Source, targetDirectory, uid, gid, targetFile)})
	}

	for _, cmd := range commands {
		if err := c.exec(cmd); err != nil {
			return err
		}
	}
	return nil
}

func (c *Container) exec(cmd []string) error {
	execConfig := container.ExecOptions{
		Cmd:          cmd,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          true,
		WorkingDir:   "/workspace",
		Env:          c.getEnv(),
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
		prefix: c.getPrefix(),
	}

	stderrWriter := &PrefixedWriter{
		writer: os.Stderr,
		prefix: c.getPrefix(),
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

	return nil
}

func findFreePort(startPort int) (int, error) {
	for port := startPort; port < 65535; port++ {
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(port))
		if err == nil {
			ln.Close()
			return port, nil
		}
	}
	return 0, fmt.Errorf("no available ports found in range")
}

func (c *Container) StartSshServer() error {
	var commands [][]string
	password := "hej"

	commands = append(commands, []string{"/bin/sh", "-c", fmt.Sprintf("echo 'root:%s' | chpasswd", password)})
	commands = append(commands, []string{"/bin/sh", "-c", "echo 'cd /workspace' >> /root/.profile"})
	commands = append(commands, []string{"/bin/sh", "-c", "mkdir -p /var/run/sshd"})
	commands = append(commands, []string{"/bin/sh", "-c", "sed -i 's/#PermitRootLogin prohibit-password/PermitRootLogin yes/' /etc/ssh/sshd_config"})
	commands = append(commands, []string{"/bin/sh", "-c", "sed -i 's/#PasswordAuthentication yes/PasswordAuthentication yes/' /etc/ssh/sshd_config"})
	commands = append(commands, []string{"/bin/sh", "-c", "sed -i 's/#PubkeyAuthentication yes/PubkeyAuthentication no/' /etc/ssh/sshd_config"})
	commands = append(commands, []string{"/bin/sh", "-c", "echo 'AuthorizedKeysFile /dev/null' >> /etc/ssh/sshd_config"})
	commands = append(commands, []string{"/bin/sh", "-c", "ssh-keygen -A"})
	commands = append(commands, []string{"/bin/sh", "-xc", "/usr/sbin/sshd", "-D"})
	commands = append(commands, []string{"/bin/sh", "-c", fmt.Sprintf("echo 'ssh root@localhost -p %d (password: %s)'", c.sshPort, password)})

	for _, cmd := range commands {
		if err := c.exec(cmd); err != nil {
			return err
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
