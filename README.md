# NimoOS-KVM

KVM 虚拟机管理服务 —— 基于 libvirt 的虚拟机全生命周期管理。

> ### About / 关于本项目
>
> NimoOS is a fork of [CasaOS](https://github.com/IceWhaleTech/CasaOS)
> (Apache-2.0), originally developed by IceWhale Technology Co., Ltd.
> Building on that foundation, NimoOS adds an AI agent, RAG-based
> retrieval, a knowledge layer, and a built-in web terminal.
>
> NimoOS 基于 [CasaOS](https://github.com/IceWhaleTech/CasaOS)（Apache-2.0）
> fork 而来，原始项目由 IceWhale Technology Co., Ltd. 开发。在此基础上，
> NimoOS 重建了 AI Agent、RAG 检索、知识库与内置终端等能力。
>
> 归属详情见 [`NOTICE`](./NOTICE)。CasaOS 与 IceWhale 是 IceWhale Technology
> Co., Ltd. 的商标；NimoOS 是独立项目，与 IceWhale 无隶属关系。
>
> 本仓库是 NimoTech 原创，不含 CasaOS 衍生代码。

> ⚠️ Multi-user isolation is incomplete — Photos and Search are not yet
> per-user scoped. Read
> [SECURITY.md](https://github.com/NimoTech/NimoOS/blob/main/SECURITY.md#known-limitations)
> before deploying NimoOS for more than one person.
>
> ⚠️ 多用户隔离尚不完整（Photos 与搜索未按用户隔离）。若要给多人使用，请先阅读
> [SECURITY.md](https://github.com/NimoTech/NimoOS/blob/main/SECURITY.md#known-limitations)。

> ⚠️ 本服务通过 libvirt 管理虚拟机，需要宿主机的相应特权。请勿把 NimoOS 暴露给
> 不可信用户 —— 虚拟机管理接口的权限边界等同于宿主机管理员。

## 功能特性

- VM生命周期管理（创建、启动、停止、重启、删除）
- ISO镜像下载管理
- KVM设置管理
- 快照管理
- VNC控制台访问

## 技术栈

- Go 1.22+
- Gin Web Framework
- libvirt-go (KVM管理)
- SQLite (数据存储)

## 系统依赖

```bash
# Debian/Ubuntu
apt-get install -y libvirt-daemon-system libvirt-clients qemu-kvm bridge-utils
apt-get install -y libvirt-dev

# CentOS/RHEL
yum install -y libvirt-daemon-kvm libvirt-client qemu-kvm bridge-utils
yum install -y libvirt-devel
```

## 快速开始

```bash
# 克隆项目
git clone https://github.com/NimoTech/NimoOS-KVM.git
cd NimoOS-KVM

# 安装依赖
go mod download

# 编译
go build -o nimoos-kvm .

# 运行
./nimoos-kvm
```

## API接口

### VM管理

| 方法 | 路径 | 描述 |
|------|------|------|
| GET | `/v1/kvm/vms` | 获取VM列表 |
| POST | `/v1/kvm/vms` | 创建新VM |
| GET | `/v1/kvm/vms/{id}` | 获取VM详情 |
| DELETE | `/v1/kvm/vms/{id}` | 删除VM |
| POST | `/v1/kvm/vms/{id}/start` | 启动VM |
| POST | `/v1/kvm/vms/{id}/stop` | 停止VM |
| POST | `/v1/kvm/vms/{id}/restart` | 重启VM |

### ISO管理

| 方法 | 路径 | 描述 |
|------|------|------|
| GET | `/v1/kvm/isos` | 获取ISO列表 |
| POST | `/v1/kvm/isos/download` | 下载ISO |
| DELETE | `/v1/kvm/isos/{id}` | 删除ISO |

### 设置管理

| 方法 | 路径 | 描述 |
|------|------|------|
| GET | `/v1/kvm/settings` | 获取设置 |
| POST | `/v1/kvm/settings` | 保存设置 |

## 配置文件

配置文件位于 `/etc/nimoos/kvm.ini`：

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

## 项目结构

```
NimoOS-KVM/
├── api/                    # OpenAPI文档
├── common/                 # 常量和消息
├── config/                 # 配置管理
├── internal/               # 内部实现
│   ├── libvirt/            # libvirt封装
│   └── iso/                # ISO下载管理
├── model/                  # 数据模型
├── route/                  # API路由
├── service/                # 业务服务
├── main.go
└── go.mod
```

## 许可证

MIT License