// SPDX-License-Identifier: AGPL-3.0-or-later
package fabricate

import (
	"context"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
)

func GetPackageManager(ctx *context.Context, containerId string, cli *client.Client) (string, error) {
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

func GetPackageManagerUpdateCommand(pm string) ([]string, error) {
	switch pm {
	case "apt":
		return []string{"apt-get", "update"}, nil
	case "apk":
		return []string{"apk", "update"}, nil
	case "pacman":
		return []string{"pacman", "-Sy"}, nil
	case "yum":
		return []string{"yum", "makecache"}, nil
	case "dnf":
		return []string{"dnf", "makecache"}, nil
	case "zypper":
		return []string{"zypper", "refresh"}, nil
	case "emerge":
		return []string{"emerge", "--sync"}, nil
	case "xbps":
		return []string{"xbps-install", "-S"}, nil
	default:
		return nil, fmt.Errorf("unsupported package manager: %s", pm)
	}
}

func GetPackageManagerUpgradeCommand(pm string) ([]string, error) {
	switch pm {
	case "apt":
		return []string{"apt-get", "upgrade", "-y"}, nil
	case "apk":
		return []string{"apk", "upgrade", "--no-cache"}, nil
	case "pacman":
		return []string{"pacman", "-Su", "--noconfirm"}, nil
	case "yum":
		return []string{"yum", "upgrade", "-y"}, nil
	case "dnf":
		return []string{"dnf", "upgrade", "-y"}, nil
	case "zypper":
		return []string{"zypper", "update", "-y", "--no-confirm"}, nil
	case "emerge":
		return []string{"emerge", "-u", "@world"}, nil
	case "xbps":
		return []string{"xbps-install", "-u", "--yes"}, nil
	default:
		return nil, fmt.Errorf("unsupported package manager: %s", pm)
	}
}

func GetPackageManagerInstallCommand(pm string, packages []string) ([]string, error) {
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

func GetPackageManagerDefaultPackages(pm string) []string {
	switch pm {
	case "apt":
		fallthrough
	case "yum":
		fallthrough
	case "dnf":
		return []string{"git", "make", "gcc", "openssh-server"}
	case "apk":
		fallthrough
	case "pacman":
		fallthrough
	case "zypper":
		fallthrough
	case "xbps":
		return []string{"git", "make", "gcc", "openssh"}
	case "emerge":
		return []string{"dev-vcs/git", "net-misc/openssh"}
	}
	return []string{}
}

func cleanUpString(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
}
