# NimoOS-KVM 详解

NimoOS-KVM 是系统的 KVM 虚拟化管理服务，提供虚拟机生命周期管理、ISO 镜像管理、快照管理等功能。

---

## 核心职责

- 虚拟机生命周期管理（创建、启动、停止、删除、重启）
- ISO 镜像管理（下载、删除、状态查询）
- 快照管理（创建、删除、恢复）
- 虚拟机配置管理（CPU、内存、磁盘大小）
- 通过 libvirt 与 KVM 交互

---

## 目录结构

```
NimoOS-KVM/
├── main.go                  # 启动入口
├── config/                  # 配置加载
├── common/                  # 公共常量和消息定义
├── model/                   # 数据模型
├── internal/
│   ├── libvirt/             # libvirt 封装
│   └── iso/                 # ISO 下载管理
├── service/                 # 业务逻辑
├── route/                   # API 路由
├── api/                     # OpenAPI 定义
└── build/                   # 构建和部署文件
```

---

## 配置

```ini
[common]
RuntimePath = /var/run/nimoos

[server]
KVMPort = 0                   # 0 表示自动分配
LibvirtURI = qemu:///system   # libvirt 连接地址
StoragePath = /DATA/KVM       # 存储路径
NetworkBridge = virbr0        # 网络桥接
DefaultVCPU = 2               # 默认 CPU 核心数
DefaultMemory = 2048          # 默认内存（MB）
DefaultDiskSize = 32          # 默认磁盘大小（GB）
```

---

## 技术栈

- **框架**：Gin
- **虚拟化**：libvirt (go-libvirt)
- **依赖注入**：Uber FX
- **systemd 集成**：coreos/go-systemd