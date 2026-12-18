# Delinea Network Requirements Converter

[![CI](https://github.com/DelineaXPM/delinea-netconfig/workflows/CI/badge.svg)](https://github.com/DelineaXPM/delinea-netconfig/actions)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B-blue.svg)](https://go.dev)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Convert Delinea's Platform IP/CIDR network requirements JSON into firewall rules and infrastructure-as-code formats — via CLI or an interactive terminal UI.

![delinea-netconfig demo](demo/demo.gif)

## Table of Contents

- [Features](#features)
- [Installation](#installation)
- [Quick Start](#quick-start)
- [Interactive TUI](#interactive-tui)
- [Commands](#commands)
- [Tenant Substitution](#tenant-substitution)
- [Output Formats](#output-formats)
- [Diff](#diff)
- [Info](#info)
- [Connectivity Check](#connectivity-check)
- [Shell Completion](#shell-completion)
- [Examples](#examples)
- [Contributing](#contributing)
- [License](#license)
- [Disclaimer](#disclaimer)

## Features

- **Interactive TUI** — browse, filter, inspect, export, and diff entries without remembering flags
- **7 Output Formats** — CSV, YAML, Terraform, Ansible, AWS Security Groups, Cisco ACL, PAN-OS XML
- **Diff & Info** — compare versions and show statistics
- **Tenant Substitution** — replace `<tenant>` placeholders with your actual tenant name
- **Flexible Input** — load from local files or remote URLs
- **Shell Completion** — bash, zsh, fish, and PowerShell

## Installation

### Pre-built Binaries (Recommended)

**Linux / macOS**

```bash
curl -sfL https://raw.githubusercontent.com/DelineaXPM/delinea-netconfig/main/install.sh | sh
```

**Windows**

Download the `.zip` for your architecture from [GitHub Releases](https://github.com/DelineaXPM/delinea-netconfig/releases), extract `delinea-netconfig.exe`, and add it to your PATH.

> **Tip:** The interactive `tui` command requires a modern terminal. Use [Windows Terminal](https://aka.ms/terminal) for the best experience — the classic `cmd.exe` console has limited support.

All other platforms: download the archive from [GitHub Releases](https://github.com/DelineaXPM/delinea-netconfig/releases), extract, and move to your PATH.

### Docker

```bash
# Fetch live from setup.delinea.app and convert (no local file needed)
docker run --rm ghcr.io/delineaxpm/delinea-netconfig:latest \
  convert -u https://setup.delinea.app/network-requirements --format csv

# Convert a local file (must exist in current directory)
docker run --rm -v "$(pwd):/data" ghcr.io/delineaxpm/delinea-netconfig:latest \
  convert -f /data/network-requirements.json --format csv
```

### Go Install

```bash
go install github.com/DelineaXPM/delinea-netconfig/cmd/delinea-netconfig@latest
```

### From Source

```bash
git clone https://github.com/DelineaXPM/delinea-netconfig.git
cd delinea-netconfig
make build
```

## Quick Start

```bash
# Convert to CSV
delinea-netconfig convert -f network-requirements.json --format csv

# Convert with tenant substitution
delinea-netconfig convert -f network-requirements.json --format terraform --tenant mycompany

# Fetch from URL and convert
delinea-netconfig convert \
  -u https://setup.delinea.app/network-requirements \
  --format terraform --tenant mycompany

# Save multiple formats to a directory
delinea-netconfig convert -f network-requirements.json \
  --format csv,yaml,terraform,ansible,aws-sg \
  --output-dir ./configs
```

## Interactive TUI

Launch an interactive terminal UI to browse, filter, and export — no flags to remember.

```bash
# Open file picker
delinea-netconfig tui

# Load a file directly
delinea-netconfig tui -f network-requirements.json

# Load from a remote URL
delinea-netconfig tui -u https://setup.delinea.app/network-requirements

# Compare two versions interactively
delinea-netconfig tui --diff old.json new.json
```

### Key Bindings

| Key | Action |
|-----|--------|
| `↑` / `k`, `↓` / `j` | Navigate entries |
| `Tab` | Toggle All / Outbound / Inbound |
| `/` | Live text filter |
| `r` | Filter by region (enter to confirm, esc to cancel) |
| `x` | Clear region filter |
| `Enter` | Open entry detail |
| `e` | Export (from browser or detail) |
| `d` | Diff current file against another file |
| `c` | Copy IPs to clipboard (detail screen) |
| `Esc` | Cancel export / go back from diff or detail |
| `Tab` | Cycle diff tabs: All / Added / Removed / Modified |
| `q` / `Ctrl+C` | Quit |

## Commands

| Command | Description |
|---------|-------------|
| `tui` | Interactive terminal UI |
| `convert` | Convert to a supported output format |
| `validate` | Validate network requirements JSON |
| `check` | Probe DNS / TCP / TLS connectivity to the endpoints |
| `diff` | Compare two versions |
| `info` | Show statistics |
| `completion` | Generate shell completion scripts |
| `version` | Show version information |

### Common Flags

```
-f, --file       Path to network-requirements.json
-u, --url        URL to fetch network-requirements.json
-o, --output     Output file (default: stdout)
    --output-dir Output directory for multiple formats
    --format      Output format(s): csv, yaml, terraform, ansible, aws-sg, cisco, panos
-t, --tenant     Substitute <tenant> placeholder
-v, --verbose    Verbose logging
-q, --quiet      Suppress non-error output
```

## Tenant Substitution

Entries containing `<tenant>` placeholders are replaced with your actual tenant name:

```
<tenant>.secretservercloud.com  →  mycompany.secretservercloud.com
<tenant>.delinea.app            →  mycompany.delinea.app
```

```bash
delinea-netconfig convert -f network-requirements.json --format csv --tenant mycompany
```

Works across all output formats and in the TUI export form.

## Output Formats

### CSV

```csv
direction,service,region,type,value,protocol,ports,description,redundancy
outbound,platform_ssc_ips,global,ipv4,199.83.128.0/21,tcp,443,WAF IP ranges,
```

### YAML

```yaml
delinea_network_requirements:
  outbound:
    platform_ssc_ips:
      global:
        - type: ipv4
          values: [199.83.128.0/21]
          protocol: tcp
          ports: [443]
```

### Terraform

```hcl
variable "delinea_outbound_platform_ssc_ips_global_ipv4" {
  description = "platform_ssc_ips - WAF IP ranges (global)"
  type        = list(string)
  default     = ["199.83.128.0/21", "198.143.32.0/19"]
}
```

### Ansible

```yaml
delinea_firewall_rules:
  outbound:
    - name: platform_ssc_ips_global_ipv4
      destinations: [199.83.128.0/21]
      protocol: tcp
      ports: [443]
```

### AWS Security Groups

Generates `IpPermissions` / `IpPermissionsEgress` JSON ready for use with `aws ec2 authorize-security-group-*` or CloudFormation.

### Cisco ACL

```
ip access-list extended DELINEA-OUTBOUND
 10 remark platform_ssc_ips - WAF IP ranges
 11 permit tcp any 199.83.128.0 0.0.7.255 eq 443
```

CIDR notation is converted to wildcard masks; `/32` addresses use the `host` keyword.

### PAN-OS XML

Generates address objects, service objects, and security rules for Palo Alto Networks firewalls.

## Diff

```bash
delinea-netconfig diff old.json new.json
delinea-netconfig diff --summary old.json new.json
```

```
Added (2 entries):
  + [outbound] new_service/us: 10.0.0.0/24 (tcp:[443])

Removed (1 entries):
  - [outbound] old_service/us: 192.168.1.0/24 (tcp:[80])

Summary: Added: 2  Removed: 1  Modified: 0  Total: 3
```

Or use `delinea-netconfig tui --diff old.json new.json` for the interactive tabbed view.

## Info

```bash
delinea-netconfig info network-requirements.json
```

Shows total entries, direction breakdown, service distribution, protocol usage, and port frequency.

## Connectivity Check

```bash
# Probe every published endpoint from the default URL
delinea-netconfig check

# Limit to one region
delinea-netconfig check -f network-requirements.json --region eu

# Limit to one service (matches the JSON `id` field)
delinea-netconfig check --service platform_engine_messaging

# Substitute the <tenant> placeholder before probing
delinea-netconfig check --tenant mycompany --region us
```

For each unique hostname or IP the command runs three probes:

1. **DNS resolution** (hostnames only — IP literals are skipped).
2. **TCP dial** against every port declared for the service.
3. **TLS handshake** on TLS-typical ports (443, 5671, 8883, 636, 993, 995, 465, 5986, 8443) when the target is a hostname (so the SNI matches the certificate). Use `--insecure` to report handshake reachability without certificate validation — useful behind SSL-inspecting proxies.

CIDR ranges and values still containing `<tenant>` are skipped automatically. The process exits non-zero when any probe fails, so the command is safe to use in firewall-validation scripts and CI pipelines.

When a probe fails, its line is followed by a one-line reading of the likely cause. After the summary, an **Action required** section explains each cause once: which endpoints it affects, what it means, and what the network team should do. The most common causes are:

| What the check shows | Likely cause |
|---|---|
| DNS fails | The internal resolver or DNS filtering does not resolve the public name |
| TCP refused or no reply | A firewall rule rejects or drops the destination or port |
| TCP OK, then TLS gets no reply | A device that filters by hostname (SNI) holds or drops the request: SSL inspection, IPS or an application-aware firewall rule. A passing TCP check does not prove the traffic is allowed |
| TCP OK, then the connection closes during TLS | A firewall or IPS rejects the request by hostname |
| Certificate not trusted | An SSL inspection proxy re-signs the traffic; the issuer shown is its CA |
| Certificate for a different name | A proxy, block page or wrong DNS entry answers for the hostname |

Delinea hostnames sit behind addresses that can change, so allow them by name (FQDN) rather than by IP address.

Common flags:

```
--region       Limit to global + one region
--service      Limit to a single service id
--tenant       Substitute <tenant> in hostnames before probing
--timeout      Per-probe timeout (default 5s)
--concurrency  Parallel probes (default 10)
--insecure     Skip TLS certificate validation
```

## Shell Completion

```bash
# Bash
source <(delinea-netconfig completion bash)

# Zsh
source <(delinea-netconfig completion zsh)

# Fish
delinea-netconfig completion fish | source

# PowerShell
delinea-netconfig completion powershell | Out-String | Invoke-Expression
```

**Install permanently (examples):**

```bash
# Bash (Linux)
delinea-netconfig completion bash > /etc/bash_completion.d/delinea-netconfig

# Zsh
delinea-netconfig completion zsh > "${fpath[1]}/_delinea-netconfig"

# Fish
delinea-netconfig completion fish > ~/.config/fish/completions/delinea-netconfig.fish
```

## Examples

### Terraform Integration

```bash
delinea-netconfig convert -f network-requirements.json --format terraform -o delinea.tf
```

Reference the generated variables in your Terraform:

```hcl
resource "aws_security_group_rule" "delinea_platform" {
  type              = "egress"
  from_port         = 443
  to_port           = 443
  protocol          = "tcp"
  cidr_blocks       = var.delinea_outbound_platform_ssc_ips_global_ipv4
  security_group_id = aws_security_group.main.id
}
```

### Ansible Integration

```bash
delinea-netconfig convert -f network-requirements.json \
  --format ansible --tenant mycompany \
  -o group_vars/all/delinea_network.yml
```

### Automated Updates with GitHub Actions

Keep firewall rules current by fetching the latest requirements on a schedule:

```yaml
# .github/workflows/update-firewall-rules.yml
name: Update Firewall Rules
on:
  schedule:
    - cron: '0 0 * * 0'  # Weekly
  workflow_dispatch:

jobs:
  update:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Install delinea-netconfig
        run: curl -sfL https://raw.githubusercontent.com/DelineaXPM/delinea-netconfig/main/install.sh | sh

      - name: Fetch and convert
        run: |
          delinea-netconfig convert \
            -u https://setup.delinea.app/network-requirements \
            --format terraform \
            --tenant ${{ secrets.DELINEA_TENANT }} \
            -o delinea.tf

      - name: Create Pull Request
        uses: peter-evans/create-pull-request@v5
        with:
          commit-message: Update Delinea network requirements
          title: 'chore: Update Delinea network requirements'
          branch: update-delinea-network-reqs
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup, testing, and how to add new converters.

## License

MIT License — see [LICENSE](LICENSE) for details.

## Acknowledgments

- Built with [Cobra](https://cobra.dev/) CLI framework
- Uses [goccy/go-yaml](https://github.com/goccy/go-yaml) for YAML processing
- Interactive TUI powered by [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles), [Lip Gloss](https://github.com/charmbracelet/lipgloss), and [Huh](https://github.com/charmbracelet/huh) from [Charm](https://charm.sh/)
- Clipboard support via [atotto/clipboard](https://github.com/atotto/clipboard)
- Inspired by the need for easy network requirement management

## Disclaimer

The content (scripts, documentation, examples) included in this repository is not supported under any Delinea standard support program, agreement, or service. The code is provided AS IS without warranty of any kind. Delinea further disclaims all implied warranties, including, without limitation, any implied warranties of merchantability or fitness for a particular purpose. The entire risk arising out of the code and content's use or performance remains with you. In no event shall Delinea, its authors, or anyone else involved in the creation, production, or delivery of the content shall be liable for any damages whatsoever (including, without limitation, damages for loss of business profits, business interruption, loss of business information, or other pecuniary loss) arising out of the use of or inability to use the code or content, even if Delinea has been advised of the possibility of such damages.

---

**Made with ❤️ by the Delinea Platform Team**
