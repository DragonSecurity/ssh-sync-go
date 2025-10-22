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

### Add your key files and recipients
```bash
ssh-sync add id_ed25519
ssh-sync recipients add age1... age1...
```

### Push encrypted bundle
```bash
ssh-sync push
```

### On another device
```bash
ssh-sync pull
```

## 🧩 Command Overview
| Command                       | Description                            |
| ----------------------------- | -------------------------------------- |
| `ssh-sync init <repo>`        | Initialize the encrypted repo          |
| `ssh-sync push`               | Encrypt and push your `.ssh` bundle    |
| `ssh-sync pull`               | Decrypt and apply the remote bundle    |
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

- Go ≥ 1.25
- (Optional) age for encryption testing
- (Optional) git CLI for repository setup

## 🔐 Security Model

- All private data is encrypted with age before committing.
- Only authorized recipients (with public keys in recipients.txt) can decrypt.
- SSH key files are never pushed in plaintext.

## 📦 CI / CD

GitHub Actions handles:

- ✅ Multi-platform builds
- 🧮 SHA256 checksums
- 🚀 Automated releases on tag push
- 🔄 Artifact uploads for each OS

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