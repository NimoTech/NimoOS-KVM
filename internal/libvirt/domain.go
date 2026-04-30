package libvirt

import (
	"fmt"

	"github.com/NimoTech/NimoOS-KVM/config"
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
	if err := domain.Destroy(); err != nil {
		return err
	}
	return domain.Undefine()
}

func PauseDomain(domain *libvirt.Domain) error {
	return domain.Suspend()
}

func ResumeDomain(domain *libvirt.Domain) error {
	return domain.Resume()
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

func generateDomainXML(vm *model.VM) string {
	return fmt.Sprintf(`
<domain type='kvm'>
  <name>%s</name>
  <uuid>%s</uuid>
  <memory unit='MiB'>%d</memory>
  <currentMemory unit='MiB'>%d</currentMemory>
  <vcpu placement='static'>%d</vcpu>
  <os>
    <type arch='x86_64' machine='pc-q35-7.2'>hvm</type>
    <boot dev='cdrom'/>
  </os>
  <devices>
    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2'/>
      <source file='%s'/>
      <target dev='vda' bus='virtio'/>
    </disk>
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='%s'/>
      <target dev='hda' bus='ide'/>
      <readonly/>
    </disk>
    <interface type='bridge'>
      <source bridge='%s'/>
      <model type='virtio'/>
    </interface>
    <graphics type='vnc' port='-1' autoport='yes' listen='0.0.0.0'>
      <listen type='address' address='0.0.0.0'/>
    </graphics>
    <input type='mouse' bus='ps2'/>
    <input type='keyboard' bus='ps2'/>
  </devices>
</domain>`,
		vm.Name,
		vm.UUID,
		vm.Memory,
		vm.Memory,
		vm.VCPU,
		vm.DiskPath,
		fmt.Sprintf("%s/isos/%s.iso", config.StoragePath, vm.ISOID),
		vm.Network,
	)
}