# NimoOS-KVM

KVM虚拟机管理服务，提供完整的虚拟机生命周期管理功能。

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