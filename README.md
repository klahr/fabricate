# Fabricate CI

## Table of Contents
- [Description](#description)
- [Setup](#setup)
- [Installation](#installation)
- [Usage](#usage)
- [Configuration](#configuration)
- [Extensions](#extensions)
- [License](#license)
- [Maintainers](#maintainers)

## Description
A simple build system using Docker. This example fetches the source code for zlib, builds it within a Docker container, and outputs the artifact to the `build/zlib` folder.

**Example**
```yaml
# samples/zlib.yaml
version: 1.0
projects:
  - name: zlib
    image: debian
    repositories:
      - uri: https://github.com/madler/zlib.git
    pipeline:
      - source: |
          cd zlib
          ./configure
           make -j8
    artifacts:
      output-directory: build/zlib
      files:
        - source: zlib/libz.so
```
```bash
$ fabricate --config samples/zlib.yaml
```

## Setup

### Enable Docker REST API
Modify `/lib/systemd/system/docker.service` by adding `-H=tcp://0.0.0.0:2375` to `ExecStart`. Then reload the daemon and restart the Docker service.
```bash
$ sudo systemctl daemon-reload
$ sudo systemctl restart docker.service
```
Verify that the REST API works.
```bash
$ curl http://localhost:2375/images/json
```

## Installation
```yaml
$ git clone https://git.sr.ht:~/klahr/fabricate
$ cd fabricate
$ make
$ sudo make install
```

## Usage
> **Note**: The user must be added to the `docker` group to obtain the necessary permissions. Otherwise, `fabricate` must be run as `root`.

**Example**
Create a file and name it `fabricate.yaml`.
```yaml
version: 1.0
projects:
  - name: Hello World
    image: archlinux
    pipeline:
      - source: |
          echo "Hello, world!"
```
Run `fabricate` in the same folder as `fabricate.yaml` (or use `--config <FILENAME>`).
```bash
$ fabricate
```
This will print `Hello, world!` to the screen. See more advanced examples in the [samples](samples) folder.

## Configuration

### `artifacts`
Copies specified artifacts to the defined `output-directory`. The `target-directory` is optional and will be relative to the `output-directory`. The `source` can also refer to a directory.
```yaml
projects:
  - name: Hello World
    artifacts:
      output-directory: build
      files:
        - source: repo-a/lib/liba.so
          target-directory: lib
        - source: repo-b/bin/b
          target-directory: bin
```

### `env`
Environment variables can be accessed in the `pipeline` by using `$MY_VAR_HELLO`.
```yaml
env:
  MY_VAR_HELLO: hello
  MY_VAR_WORLD: world

projects:
  - name: Hello World
    env:
      MY_PROJECT_VAR: hello world
```

### `extensions`
```yaml
projects:
  - name: Hello World
    extensions:
      - extensions/android-35.yml
```

### `hooks`
Sends an HTTP POST request to the specified URL. Supports the following build result options: `always`, `failed`, and `success`.
```yaml
hooks:
  - when: success
    url: http://localhost:8010/success
  - when: failed
    url: http://localhost:8010/failed
```

### `image`
Specifies the Docker image to use for the build.
```yaml
projects:
  - name: Hello World
    image: archlinux
```

### `mounts`
Mount file or folders in container environment.
```yaml
projects:
  - name: Hello World
    mounts:
      - source: file.json
        target: /root/file.json
```

### `packages`
Defines a list of software packages to be installed in the container environment. 
```yaml
projects:
  - name: Hello World
    packages:
      - clang
      - cmake
```

### `pipeline`
Specifies the sequence of steps executed during the build process. Each step in the pipeline represents a phase of the build, from initialization to compilation. This allows for a structured approach to building software, ensuring tasks are performed in the correct order. For example, you can include steps for setting up the environment, configuring the build, and compiling the code.
```yaml
projects:
  - name: Hello World
    pipeline:
      - name: Init
        source: |
          echo "Starting build"
      - name: Build
        source: |
          mkdir build
          cd build
          cmake ..
          make -j8
```

### `repositories`
Specifies a list of Git repositories to be cloned as part of the build process. These repositories can contain source code, dependencies, or other resources required for the build.
```yaml
projects:
  - name: Hello World
    repositories:
      - uri: https://git.sr.ht/~user/repo-a
      - uri: https://hg.sr.ht/~user/repo-b
        ref: develop
        vcs: mercurial
```

### `secrets`
Specifies the environment variables whose values should be treated as secrets.
```yaml
projects:
  - name: Hello World
    secrets:
      - MY_SECRET
    pipeline:
      - source: |
          echo "Secret is: $MY_SECRET"
```
```bash
$ MY_SECRET=secret_value fabricate
```

## Extensions
Extensions are used to keep the original build script clean.
```yaml
# Extension: hello-world.ext.yaml
packages:
  - cowsay
env:
  HELLO_WORLD: Hello, world!
source: |
  HelloWorld() {
    cowsay "$HELLO_WORLD"
  }
```
```yaml
# Build script: fabricate.yaml
version: 1.0
projects:
  - name: Hello World
    image: archlinux
    extensions:
      - hello-world.ext.yaml
    pipeline:
      - source: |
          HelloWorld
```

## License
This project is licensed under the terms of the [GNU Affero General Public License v3.0 or later](https://www.gnu.org/licenses/agpl-3.0.en.html).

You should have received a copy of the GNU Affero General Public License along with this project. If not, see [https://www.gnu.org/licenses/](https://www.gnu.org/licenses/).

## Maintainers
[~klahr](https://sr.ht/~klahr)
