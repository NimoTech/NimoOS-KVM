package libvirt

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/libvirt/libvirt-go"
)

func CreateDomain(vm *model.VM) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	xml := generateDomainXML(vm)
	_, err = conn.DomainDefineXML(xml)
	if err != nil {
		return fmt.Errorf("failed to define domain: %w", err)
	}

	return nil
}

func GetDomainByUUID(uuid string) (*libvirt.Domain, error) {
	conn, err := GetConnection()
	if err != nil {
		return nil, err
	}

	return conn.LookupDomainByUUIDString(uuid)
}

func GetAllDomains() ([]*libvirt.Domain, error) {
	conn, err := GetConnection()
	if err != nil {
		return nil, err
	}

	domains, err := conn.ListAllDomains(libvirt.CONNECT_LIST_DOMAINS_ACTIVE | libvirt.CONNECT_LIST_DOMAINS_INACTIVE)
	if err != nil {
		return nil, err
	}

	result := make([]*libvirt.Domain, 0, len(domains))
	for i := range domains {
		result = append(result, &domains[i])
	}

	return result, nil
}

func StartDomain(domain *libvirt.Domain) error {
	return domain.Create()
}

func StopDomain(domain *libvirt.Domain) error {
	return domain.Destroy()
}

func RestartDomain(domain *libvirt.Domain) error {
	if err := domain.Destroy(); err != nil {
		return err
	}
	return domain.Create()
}

func DeleteDomain(domain *libvirt.Domain) error {
	defer domain.Free()

	state, _, err := domain.GetState()
	if err != nil {
		return fmt.Errorf("failed to get domain state: %w", err)
	}

	if state == libvirt.DOMAIN_RUNNING || state == libvirt.DOMAIN_PAUSED {
		if err := domain.Destroy(); err != nil {
			return fmt.Errorf("failed to destroy domain: %w", err)
		}
	}

	return domain.Undefine()
}

func PauseDomain(domain *libvirt.Domain) error {
	return domain.Suspend()
}

func ResumeDomain(domain *libvirt.Domain) error {
	return domain.Resume()
}

func UpdateDomainBootOrder(uuid string, bootFromDisk bool) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	domain, err := conn.LookupDomainByUUIDString(uuid)
	if err != nil {
		return fmt.Errorf("failed to find domain: %w", err)
	}
	defer domain.Free()

	xml, err := domain.GetXMLDesc(0)
	if err != nil {
		return fmt.Errorf("failed to get domain XML: %w", err)
	}

	var newBootOrder string
	if bootFromDisk {
		newBootOrder = `    <boot dev='hd'/>
    <boot dev='cdrom'/>`
	} else {
		newBootOrder = `    <boot dev='cdrom'/>
    <boot dev='hd'/>`
	}

	// 替换启动顺序
	re := regexp.MustCompile(`    <boot dev='[^']*'/>[\s\S]*?    <boot dev='[^']*'/>`)
	newXML := re.ReplaceAllString(xml, newBootOrder)

	// 重新定义域
	if _, err := conn.DomainDefineXML(newXML); err != nil {
		return fmt.Errorf("failed to redefine domain: %w", err)
	}

	return nil
}

func StartDomainByUUID(uuid string) error {
	domain, err := GetDomainByUUID(uuid)
	if err != nil {
		return err
	}
	return StartDomain(domain)
}

func StopDomainByUUID(uuid string) error {
	domain, err := GetDomainByUUID(uuid)
	if err != nil {
		return err
	}
	return StopDomain(domain)
}

func DeleteDomainByUUID(uuid string) error {
	domain, err := GetDomainByUUID(uuid)
	if err != nil {
		return err
	}
	return DeleteDomain(domain)
}

func PauseDomainByUUID(uuid string) error {
	domain, err := GetDomainByUUID(uuid)
	if err != nil {
		return err
	}
	return PauseDomain(domain)
}

func ResumeDomainByUUID(uuid string) error {
	domain, err := GetDomainByUUID(uuid)
	if err != nil {
		return err
	}
	return ResumeDomain(domain)
}

func GetDomainState(domain *libvirt.Domain) (string, error) {
	state, _, err := domain.GetState()
	if err != nil {
		return "", err
	}

	switch state {
	case libvirt.DOMAIN_NOSTATE:
		return "nostate", nil
	case libvirt.DOMAIN_RUNNING:
		return "running", nil
	case libvirt.DOMAIN_BLOCKED:
		return "blocked", nil
	case libvirt.DOMAIN_PAUSED:
		return "paused", nil
	case libvirt.DOMAIN_SHUTDOWN:
		return "shutdown", nil
	case libvirt.DOMAIN_SHUTOFF:
		return "stopped", nil
	case libvirt.DOMAIN_CRASHED:
		return "crashed", nil
	case libvirt.DOMAIN_PMSUSPENDED:
		return "suspended", nil
	default:
		return "unknown", nil
	}
}

func CreateSnapshot(domain *libvirt.Domain, name, description string) error {
	snapshotXML := fmt.Sprintf(`<domainsnapshot>
  <name>%s</name>
  <description>%s</description>
</domainsnapshot>`, name, description)

	_, err := domain.CreateSnapshotXML(snapshotXML, 0)
	if err != nil {
		return fmt.Errorf("failed to create snapshot: %w", err)
	}
	return nil
}

func DeleteSnapshot(domain *libvirt.Domain, snapshotName string) error {
	snapshots, err := domain.ListAllSnapshots(0)
	if err != nil {
		return fmt.Errorf("failed to list snapshots: %w", err)
	}
	for i := range snapshots {
		name, err := snapshots[i].GetName()
		if err != nil {
			continue
		}
		if name == snapshotName {
			return snapshots[i].Delete(0)
		}
	}
	return fmt.Errorf("snapshot %s not found", snapshotName)
}

func RevertToSnapshot(domain *libvirt.Domain, snapshotName string) error {
	snapshots, err := domain.ListAllSnapshots(0)
	if err != nil {
		return fmt.Errorf("failed to list snapshots: %w", err)
	}
	for i := range snapshots {
		name, err := snapshots[i].GetName()
		if err != nil {
			continue
		}
		if name == snapshotName {
			return snapshots[i].RevertToSnapshot(0)
		}
	}
	return fmt.Errorf("snapshot %s not found", snapshotName)
}

func ListSnapshots(domain *libvirt.Domain) ([]libvirt.DomainSnapshot, error) {
	snapshots, err := domain.ListAllSnapshots(0)
	if err != nil {
		return nil, fmt.Errorf("failed to list snapshots: %w", err)
	}
	return snapshots, nil
}

func generateDomainXML(vm *model.VM) string {
	xmlVM := *vm
	if xmlVM.NetworkMode != model.NetworkModeNAT && xmlVM.NetworkMode != "" && xmlVM.NetworkInterface != "" {
		bridgeName, err := EnsureBridgeForInterface(xmlVM.NetworkInterface)
		if err == nil {
			xmlVM.NetworkInterface = bridgeName
		}
	}

	diskDriverType := "qcow2"
	nicModel := "virtio"
	machineType := "q35"

	var interfaceXML string
	switch xmlVM.NetworkMode {
	case model.NetworkModeNAT, "":
		interfaceXML = fmt.Sprintf(`
    <interface type='network'>
      <source network='default'/>
      <model type='%s' />
      <driver name='vhost' queues='%d'/>
    </interface>`, nicModel, xmlVM.VCPU)
	default:
		interfaceXML = fmt.Sprintf(`
    <interface type='bridge'>
      <source bridge='%s'/>
      <model type='%s' />
      <driver name='vhost' queues='%d'/>
    </interface>`, xmlVM.NetworkInterface, nicModel, xmlVM.VCPU)
	}

	var hasUEFIFirmware bool
	if xmlVM.Firmware == "uefi" {
		hasUEFIFirmware = true
	}

	var osSection string
	if hasUEFIFirmware {
		// UEFI 模式：使用 pflash 加载 OVMF 固件
		osSection = fmt.Sprintf(`<os>
    <type arch='x86_64' machine='%s'>hvm</type>
    <loader readonly='yes' type='pflash'>/usr/share/OVMF/OVMF_CODE_4M.fd</loader>
    <nvram template='/usr/share/OVMF/OVMF_VARS_4M.fd'/>
    %s
  </os>`, machineType,
			func() string {
				if xmlVM.BootFromDisk {
					return `<boot dev='hd'/>
    <boot dev='cdrom'/>`
				}
				return `<boot dev='cdrom'/>
    <boot dev='hd'/>`
			}(),
		)
	} else {
		// BIOS 模式
		osSection = fmt.Sprintf(`<os>
		<type arch='x86_64' machine='%s'>hvm</type>
    %s
  </os>`, machineType,
			func() string {
				if xmlVM.BootFromDisk {
					return `<boot dev='hd'/>
    <boot dev='cdrom'/>`
				}
				return `<boot dev='cdrom'/>
    <boot dev='hd'/>`
			}(),
		)
	}

	var cdromXML string
	if xmlVM.ISO != "" && !xmlVM.BootFromDisk {
		cdromXML = fmt.Sprintf(`
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='%s'/>
      <target dev='hda' bus='sata'/>
      <readonly/>
    </disk>`, xmlVM.ISO)
	} else {
		cdromXML = `
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <target dev='hda' bus='sata'/>
      <readonly/>
    </disk>`
	}

	var featuresXML string
	if xmlVM.Firmware == "uefi" {
		featuresXML = `
  <features>
    <acpi/>
  </features>`
	}

	cpuModeXML := `
  <cpu mode='host-passthrough' check='none'/>`

	var videoXML string
	if xmlVM.BootFromDisk {
		videoXML = `
    <video>
      <model type='qxl' heads='1' primary='yes'/>
    </video>`
	} else {
		videoXML = `
    <video>
      <model type='vga' heads='1' primary='yes'/>
    </video>`
	}

	return fmt.Sprintf(`
<domain type='kvm'>
  <name>%s</name>
  <uuid>%s</uuid>
  <memory unit='MiB'>%d</memory>
  <currentMemory unit='MiB'>%d</currentMemory>
  <vcpu placement='static'>%d</vcpu>%s
  %s%s
  <devices>
    <disk type='file' device='disk'>
      <driver name='qemu' type='%s' io='native' cache='none'/>
      <source file='%s'/>
      <target dev='vda' bus='virtio'/>
    </disk>
    %s
    %s
    %s
    <graphics type='vnc' port='-1' autoport='yes' listen='0.0.0.0' websocket='-1'>
      <listen type='address' address='0.0.0.0'/>
    </graphics>
    <input type='mouse' bus='ps2'/>
    <input type='keyboard' bus='ps2'/>
    <serial type='pty'>
      <target type='isa-serial' port='0'/>
    </serial>
    <console type='pty'>
      <target type='serial' port='0'/>
    </console>
  </devices>
</domain>`,
		xmlVM.Name,
		xmlVM.UUID,
		xmlVM.Memory,
		xmlVM.Memory,
		xmlVM.VCPU,
		cpuModeXML,
		osSection,
		featuresXML,
		diskDriverType,
		xmlVM.DiskPath,
		cdromXML,
		interfaceXML,
		videoXML,
	)
}

func ReconfigureDomain(vm *model.VM) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	domain, err := conn.LookupDomainByUUIDString(vm.UUID)
	if err != nil {
		return fmt.Errorf("failed to find domain: %w", err)
	}
	defer domain.Free()

	origName, err := domain.GetName()
	if err != nil {
		return fmt.Errorf("failed to get domain name: %w", err)
	}

	savedName := vm.Name
	xmlVM := *vm
	xmlVM.Name = origName
	xml := generateDomainXML(&xmlVM)

	_, err = conn.DomainDefineXML(xml)
	if err != nil {
		return fmt.Errorf("failed to redefine domain: %w", err)
	}

	if savedName != origName {
		if err := domain.Rename(savedName, 0); err != nil {
			return fmt.Errorf("failed to rename domain: %w", err)
		}
	}

	return nil
}

func IsDomainNotFound(err error) bool {
	if err == nil {
		return false
	}
	_, ok := err.(libvirt.Error)
	return ok
}

func DomainExists(name string) (bool, error) {
	conn, err := GetConnection()
	if err != nil {
		return false, err
	}

	dom, err := conn.LookupDomainByName(name)
	if err != nil {
		if IsDomainNotFound(err) {
			return false, nil
		}
		return false, err
	}

	dom.Free()
	return true, nil
}

func GetDomainGraphicsPortsByName(name string) (vncPort int, wsPort int, err error) {
	conn, errConn := GetConnection()
	if errConn != nil {
		return 0, 0, errConn
	}

	dom, errLookup := conn.LookupDomainByName(name)
	if errLookup != nil {
		return 0, 0, errLookup
	}
	defer dom.Free()

	return getDomainGraphicsPorts(dom)
}

func getDomainGraphicsPorts(dom *libvirt.Domain) (vncPort int, wsPort int, err error) {
	xml, errDesc := dom.GetXMLDesc(0)
	if errDesc != nil {
		return 0, 0, fmt.Errorf("failed to get domain XML: %w", errDesc)
	}

	re := regexp.MustCompile(`graphics type='vnc' port='(\d+)'`)
	matches := re.FindStringSubmatch(xml)
	if len(matches) > 1 {
		vncPort, _ = strconv.Atoi(matches[1])
	}

	reWS := regexp.MustCompile(`graphics type='vnc'.*websocket='(\d+)'`)
	matchesWS := reWS.FindStringSubmatch(xml)
	if len(matchesWS) > 1 {
		wsPort, _ = strconv.Atoi(matchesWS[1])
	}

	return vncPort, wsPort, nil
}

func SetDomainAutostart(uuid string, autostart bool) error {
	domain, err := GetDomainByUUID(uuid)
	if err != nil {
		return err
	}
	defer domain.Free()

	return domain.SetAutostart(autostart)
}
