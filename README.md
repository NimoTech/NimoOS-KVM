# NimoOS-KVM

KVM virtual machine management service for NimoOS — full VM lifecycle management built on libvirt.

> ### About
>
> NimoOS is a fork of [CasaOS](https://github.com/IceWhaleTech/CasaOS)
> (Apache-2.0), originally developed by IceWhale Technology Co., Ltd.
> Building on that foundation, NimoOS adds an AI agent, RAG-based
> retrieval, a knowledge layer, and a built-in web terminal.
>
> See [`NOTICE`](./NOTICE) for attribution details. CasaOS and IceWhale are
> trademarks of IceWhale Technology Co., Ltd.; NimoOS is an independent
> project and is not affiliated with IceWhale.
>
> This repository is NimoTech's own work and contains no CasaOS-derived code.

> ⚠️ Multi-user isolation is incomplete — Photos and Search are not yet
> per-user scoped. Read
> [SECURITY.md](https://github.com/NimoTech/NimoOS/blob/main/SECURITY.md#known-limitations)
> before deploying NimoOS for more than one person.

> ⚠️ This service manages virtual machines through libvirt, which requires
> corresponding privileges on the host. Do not expose NimoOS to untrusted
> users — the VM management API's permission boundary is equivalent to a
> host administrator's.

## Features

- VM lifecycle management (create, start, stop, restart, delete)
- ISO image download management
- KVM settings management
- Snapshot management
- VNC console access

## Tech Stack

- Go 1.22+
- Gin Web Framework
- libvirt-go (KVM management)
- SQLite (data storage)

## System Dependencies

```bash
# Debian/Ubuntu
apt-get install -y libvirt-daemon-system libvirt-clients qemu-kvm bridge-utils
apt-get install -y libvirt-dev

# CentOS/RHEL
yum install -y libvirt-daemon-kvm libvirt-client qemu-kvm bridge-utils
yum install -y libvirt-devel
```

UEFI VMs also need the OVMF firmware (`apt-get install -y ovmf` on
Debian/Ubuntu; it provides `/usr/share/OVMF/OVMF_CODE_4M.fd` and
`OVMF_VARS_4M.fd`). Without it the service still runs and BIOS VMs work, but
`GET /v1/kvm/settings` reports `uefiAvailable: false`, and creating a UEFI VM
or switching a VM to UEFI is refused with HTTP 400 and code
`UEFI_FIRMWARE_UNAVAILABLE`. Starting an existing UEFI VM is refused with the
same code only when that VM's own loader is missing, or when it has no NVRAM
file yet and no usable template.

On libvirt older than 10.10.0 (Debian 12 ships 9.0.0) UEFI VMs use the raw
`OVMF_VARS_4M.fd` NVRAM template, because those versions ignore
`templateFormat` and cannot use a qcow2 template. From 10.10.0 the service
prefers a qcow2 template and writes `templateFormat` and `format` explicitly.

These checks look at the firmware files on this machine, so they only run
when the libvirt daemon sees the same files: by default when `libvirt_uri`
has no host (or a loopback one). Set `firmware_files=local` or
`firmware_files=remote` in the `[kvm]` section of
`/etc/nimoos/nimoos-kvm.conf` when the URI says otherwise (a shared
`/usr/share/OVMF`, or a daemon in a container with its own filesystem).

## Quick Start

```bash
# Clone the project
git clone https://github.com/NimoTech/NimoOS-KVM.git
cd NimoOS-KVM

# Install dependencies
go mod download

# Build
go build -o nimoos-kvm .

# Run
./nimoos-kvm
```

## API Endpoints

### VM management

| Method | Path | Description |
|------|------|------|
| GET | `/v1/kvm/vms` | Get the VM list |
| POST | `/v1/kvm/vms` | Create a new VM |
| GET | `/v1/kvm/vms/{id}` | Get VM details |
| DELETE | `/v1/kvm/vms/{id}` | Delete a VM |
| POST | `/v1/kvm/vms/{id}/start` | Start a VM |
| POST | `/v1/kvm/vms/{id}/stop` | Stop a VM |
| POST | `/v1/kvm/vms/{id}/restart` | Restart a VM |

### ISO management

| Method | Path | Description |
|------|------|------|
| GET | `/v1/kvm/isos` | Get the ISO list |
| POST | `/v1/kvm/isos/download` | Download an ISO |
| DELETE | `/v1/kvm/isos/{id}` | Delete an ISO |

### Settings management

| Method | Path | Description |
|------|------|------|
| GET | `/v1/kvm/settings` | Get settings |
| POST | `/v1/kvm/settings` | Save settings |

## Configuration File

The configuration file lives at `/etc/nimoos/kvm.ini`:

```ini
[kvm]
port = 8080
libvirt_uri = qemu:///system
storage_path = /DATA/KVM
network_bridge = virbr0
default_vcpu = 2
default_memory = 2048
default_disk_size = 32
```

## Project Structure

```
NimoOS-KVM/
├── api/                    # OpenAPI docs
├── common/                 # Constants and messages
├── config/                 # Configuration management
├── internal/               # Internal implementation
│   ├── libvirt/            # libvirt wrapper
│   └── iso/                # ISO download management
├── model/                  # Data models
├── route/                  # API routes
├── service/                # Business services
├── main.go
└── go.mod
```

## License

MIT License