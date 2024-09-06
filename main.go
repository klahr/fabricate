package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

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

func cleanUpString(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, strings.TrimSpace(s))
}

func getPackageManager(ctx *context.Context, containerId string, cli *client.Client) (string, error) {
	packageManagerCmd := []string{
		"/bin/sh", "-c", `
		if [ -f /etc/os-release ]; then 
			. /etc/os-release;
			case "$ID" in
				ubuntu|debian) echo "apt";;
				fedora) echo "dnf";;
				centos|rhel) echo "yum";;
				arch) echo "pacman";;
				alpine) echo "apk";;
				void) echo "xbps";;
				suse|opensuse) echo "zypper";;
				gentoo) echo "emerge";;
				*) echo "unknown";;
			esac
		else
			echo "unknown";
		fi
	`,
	}

	execConfig := container.ExecOptions{
		Cmd:          packageManagerCmd,
		AttachStdout: true,
		AttachStderr: true,
	}

	execID, err := cli.ContainerExecCreate(*ctx, containerId, execConfig)
	if err != nil {
		return "", err
	}

	execResp, err := cli.ContainerExecAttach(*ctx, execID.ID, container.ExecStartOptions{})
	if err != nil {
		return "", err
	}
	defer execResp.Close()

	buf := new(strings.Builder)
	if _, err := io.Copy(buf, execResp.Reader); err != nil {
		return "", err
	}

	packageManager := path.Base(cleanUpString(buf.String()))
	return packageManager, nil
}

func getPackageManagerUpdateCommand(pm string) ([]string, error) {
	switch pm {
	case "apt":
		return []string{"apt-get", "update"}, nil
	case "apk":
		return []string{"apk", "update"}, nil
	case "pacman":
		return []string{"pacman", "-Syu", "--noconfirm"}, nil
	case "yum":
		return []string{"yum", "update", "-y"}, nil
	case "dnf":
		return []string{"dnf", "update", "-y"}, nil
	case "zypper":
		return []string{"zypper", "refresh"}, nil
	case "emerge":
		return []string{"emerge", "--sync"}, nil
	case "xbps":
		return []string{"xbps-install", "-Syu"}, nil
	default:
		return nil, fmt.Errorf("unsupported package manager: %s", pm)
	}
}

func getPackageManagerInstallCommand(pm string, packages []string) ([]string, error) {
	switch pm {
	case "apt":
		return append([]string{"apt-get", "install", "-y"}, packages...), nil
	case "apk":
		return append([]string{"apk", "add"}, packages...), nil
	case "pacman":
		return append([]string{"pacman", "-S", "--noconfirm"}, packages...), nil
	case "yum":
		return append([]string{"yum", "install", "-y"}, packages...), nil
	case "dnf":
		return append([]string{"dnf", "install", "-y"}, packages...), nil
	case "zypper":
		return append([]string{"zypper", "install", "-y"}, packages...), nil
	case "emerge":
		return append([]string{"emerge"}, packages...), nil
	case "xbps":
		return append([]string{"xbps-install", "Sy"}, packages...), nil
	default:
		return nil, fmt.Errorf("unsupported package manager: %s", pm)
	}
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

	resp, err := cli.ContainerCreate(ctx, &container.Config{
		Image:      m.Image,
		Cmd:        []string{"/bin/sh"},
		Tty:        true,
		WorkingDir: "/workspace",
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
	if packageManager, err := getPackageManager(&ctx, resp.ID, cli); err != nil {
		return err
	} else {
		if command, err := getPackageManagerUpdateCommand(packageManager); err != nil {
			return err
		} else {
			commands = append(commands, command)
		}
		defaultPackages := []string{"git", "make", "gcc"}
		if command, err := getPackageManagerInstallCommand(packageManager, append(m.Packages, defaultPackages...)); err != nil {
			return err
		} else {
			commands = append(commands, command)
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
