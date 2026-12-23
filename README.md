# 🛠️ ssh-sync-go

[![Release](https://img.shields.io/github/v/release/DragonSecurity/ssh-sync-go?color=3FB950&label=Release)](https://github.com/DragonSecurity/ssh-sync-go/releases)
[![Build](https://github.com/DragonSecurity/ssh-sync-go/actions/workflows/cli-release.yml/badge.svg)](https://github.com/DragonSecurity/ssh-sync-go/actions/workflows/cli-release.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/DragonSecurity/ssh-sync-go)](https://goreportcard.com/report/github.com/DragonSecurity/ssh-sync-go)
[![License](https://img.shields.io/github/license/DragonSecurity/ssh-sync-go)](./LICENSE)

> A secure, Git-based SSH key synchronization CLI built in Go.  
> Sync SSH keys, configs, and host files across your devices safely using **age encryption** and Git.

---

## 🚀 Features

- 🔒 **Encrypted storage** of your SSH keys using [age](https://github.com/FiloSottile/age)
- 🔁 **Sync via Git** — works with any Git remote (GitHub, Gitea, GitLab, etc.)
- ⚙️ **Safe overwrites** — won’t replace existing keys unless you explicitly `--force`
- 🧩 **Self-updating CLI** via GitHub Releases
- 🧠 **Cross-platform builds** for macOS, Linux, and Windows
- 💡 **Zero config** defaults — just `ssh-sync init <repo>`

---

## 🧰 Installation

You can download prebuilt binaries from the [Releases](https://github.com/DragonSecurity/ssh-sync-go/releases) page.

### macOS / Linux (via curl)
```bash
curl -L https://github.com/DragonSecurity/ssh-sync-go/releases/latest/download/ssh-sync_$(uname -s | tr '[:upper:]' '[:lower:]')_$(uname -m | sed 's/aarch64/arm64/') .tar.gz \
  -o ssh-sync.tar.gz
tar -xzf ssh-sync.tar.gz
sudo mv ssh-sync /usr/local/bin/
```

### Windows

Download the .zip from the latest release and extract ssh-sync.exe into a folder on your PATH.

## ⚡️ Quick Start
### Initialize with your private Git repo
```bash
ssh-sync init git@github.com:DragonSecurity/ssh-keys.git
```

### Create your identity and choose what to sync
```bash
ssh-sync keygen                                        # also creates recipients.txt
printf '%s\n' ssh_sync.conf id_ed25519 '*.pub' >> ~/.ssh-sync/repo/manifest.txt
```
The manifest takes paths and globs relative to `~/.ssh`. To let another machine decrypt, add
its public key (`ssh-sync keygen -y`) to `~/.ssh-sync/repo/recipients.txt` and push.

### Push encrypted bundle
```bash
ssh-sync push
```

### On another device
```bash
ssh-sync pull
```

`pull` keeps any local file that differs from the bundle unless you pass `--force`. Only
`ssh_sync.conf`, which ssh-sync manages, is updated (the old copy goes to `~/.ssh-sync/backup`).

`push` refuses when origin has a bundle this machine has not pulled. If both sides have moved,
`ssh-sync pull --take-remote` uses origin's bundle and keeps your commits on a backup branch.

## 🖥️ Hosts from an inventory
`import-hosts` reads ssh_config `Host` blocks from a file or stdin and owns them under a source name:
```bash
my-inventory-export | ssh-sync import-hosts --source lab --dry-run
my-inventory-export | ssh-sync import-hosts --source lab
```
Running it again updates that source's hosts and removes ones no longer listed. Hosts you added
yourself, or from another source, are never changed; clashing names are skipped and reported.

## 🧩 Command Overview
| Command                       | Description                            |
| ----------------------------- | -------------------------------------- |
| `ssh-sync init <repo>`        | Initialize the encrypted repo          |
| `ssh-sync push`               | Encrypt and push your `.ssh` bundle    |
| `ssh-sync pull`               | Decrypt and apply the remote bundle    |
| `ssh-sync import-hosts`       | Add/update hosts from an inventory     |
| `ssh-sync doctor [--fix]`     | Check the setup                        |
| `ssh-sync keygen`             | Generate a new age identity key        |
| `ssh-sync self-update`        | Update the binary from GitHub releases |
| `ssh-sync completion <shell>` | Generate shell completion scripts      |

## 🧱 Shell Completions
```bash
ssh-sync completion bash > /etc/bash_completion.d/ssh-sync
ssh-sync completion zsh  > ~/.zsh/completions/_ssh-sync
ssh-sync completion fish > ~/.config/fish/completions/ssh-sync.fish
```

## 🔄 Self-Update

You can update ssh-sync directly from GitHub releases:
```bash
ssh-sync self-update
```

Or specify a version:
```bash
ssh-sync self-update --to v0.1.0
```

## 🧩 Building from Source
```
git clone https://github.com/DragonSecurity/ssh-sync-go.git
cd ssh-sync-go
make build
```

## Requirements

- Go: see `go.mod`
- (Optional) age for encryption testing
- (Optional) git CLI for repository setup

## 🔐 Security Model

- All private data is encrypted with age before committing.
- Only authorized recipients (with public keys in recipients.txt) can decrypt.
- SSH key files are never pushed in plaintext, and never written unencrypted outside `~/.ssh`.
- age does not prove who made a bundle: anyone who can push to the sync repo can replace it, and
  `ssh_sync.conf` can run commands (`ProxyCommand`). Keep write access to the repo to yourself.

## 📦 CI / CD

GitHub Actions handles:

- ✅ Multi-platform builds
- 🧮 SHA256 checksums
- 🔏 Signed and notarized macOS binaries
- 🚀 Releases with release-please
- 🔄 Artifact uploads for each OS

To release, merge the open `chore(release): X.Y.Z` pull request. It is kept up to date from the
commit titles on `main`: `fix:` raises the patch version, `feat:` the minor version. Other types,
such as `chore(deps):`, do not start a release by themselves. The release is published only after
all builds are signed, checked and uploaded.

## 💡 Roadmap

- Add passphrase-protected key support
- Configurable remote sync interval
- Integrate with ssh-agent
- Homebrew install formula

## 🧑‍💻 Contributing

Contributions welcome!
See CONTRIBUTING.md for guidelines.

## ⚖️ License

MIT © DragonSecurity