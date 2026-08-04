# NimoOS-KVM Overview

NimoOS-KVM is the system's KVM virtualization management service, providing VM lifecycle management, ISO image management, snapshot management, and related features.

---

## Core Responsibilities

- VM lifecycle management (create, start, stop, delete, restart)
- ISO image management (download, delete, status query)
- Snapshot management (create, delete, restore)
- VM configuration management (CPU, memory, disk size)
- Interacting with KVM through libvirt

---

## Directory Structure

```
NimoOS-KVM/
├── main.go                  # Entry point
├── config/                  # Configuration loading
├── common/                  # Shared constants and message definitions
├── model/                   # Data models
├── internal/
│   ├── libvirt/             # libvirt wrapper
│   └── iso/                 # ISO download management
├── service/                 # Business logic
├── route/                   # API routes
├── api/                     # OpenAPI definitions
└── build/                   # Build and deployment files
```

---

## Configuration

```ini
[common]
RuntimePath = /var/run/nimoos

[server]
KVMPort = 0                   # 0 means auto-assign
LibvirtURI = qemu:///system   # libvirt connection URI
StoragePath = /DATA/KVM       # Storage path
NetworkBridge = virbr0        # Network bridge
DefaultVCPU = 2               # Default CPU core count
DefaultMemory = 2048          # Default memory (MB)
DefaultDiskSize = 32          # Default disk size (GB)
```

---

## Tech Stack

- **Framework**: Gin
- **Virtualization**: libvirt (go-libvirt)
- **Dependency injection**: Uber FX
- **systemd integration**: coreos/go-systemd
