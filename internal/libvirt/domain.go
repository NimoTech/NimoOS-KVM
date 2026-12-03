package libvirt

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/NimoTech/NimoOS-Common/utils/logger"
	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/libvirt/libvirt-go"
	"go.uber.org/zap"
)

func CreateDomain(vm *model.VM) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	xml, err := generateDomainXML(vm, "")
	if err != nil {
		return err
	}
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
	if err := StopDomain(domain); err != nil {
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

	// Use UndefineFlags to support deleting VMs that have NVRAM (UEFI) and snapshot metadata
	flags := libvirt.DOMAIN_UNDEFINE_NVRAM | libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA
	err = domain.UndefineFlags(flags)
	if err != nil {
		// If some flags aren't supported, fall back to a basic Undefine
		return domain.Undefine()
	}
	return nil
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

	// Replace the boot order
	re := regexp.MustCompile(`    <boot dev='[^']*'/>[\s\S]*?    <boot dev='[^']*'/>`)
	newXML := re.ReplaceAllString(xml, newBootOrder)

	// Redefine the domain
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

func WakeupDomainByUUID(uuid string) error {
	domain, err := GetDomainByUUID(uuid)
	if err != nil {
		return err
	}
	return domain.PMWakeup(0)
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

// generateDomainXML renders the full domain XML for vm. currentXML is the
// inactive XML of the already-defined domain, or "" for a new one: a VM that
// is and stays UEFI keeps its <os> element (loader, NVRAM, firmware
// autoselection) with only the boot order replaced; any other UEFI VM gets
// firmware resolved as for a new VM.
func generateDomainXML(vm *model.VM, currentXML string) (string, error) {
	xmlVM := *vm
	if xmlVM.NetworkMode != model.NetworkModeNAT && xmlVM.NetworkMode != "" && xmlVM.NetworkInterface != "" {
		bridgeName, err := EnsureBridgeForInterface(xmlVM.NetworkInterface)
		if err == nil {
			xmlVM.NetworkInterface = bridgeName
		}
	}

	// Determine the OS type
	isWindows := false
	if xmlVM.OSType != "" {
		osTypeLower := strings.ToLower(xmlVM.OSType)
		if strings.Contains(osTypeLower, "windows") {
			isWindows = true
		}
	}

	// Detect the host's GPU render node and whether QEMU supports GL acceleration
	renderNode, _ := detectRenderNode()
	hasGPU := renderNode != "" && qemuSupportsGL()

	// Determine the stage: iso or disk
	stage := "iso"
	if xmlVM.BootFromDisk {
		stage = "disk"
	}

	diskDriverType := "qcow2"
	machineType := "q35"

	// Choose the configuration based on OS type and stage
	var diskBus, nicModel, videoModel string
	var addSerial bool
	var showCDROM bool

	if isWindows {
		// Windows logic
		if stage == "iso" {
			diskBus = "sata"
			nicModel = "e1000e"
			videoModel = "qxl"
			addSerial = false
			showCDROM = true
		} else {
			diskBus = "sata"
			nicModel = "e1000e"
			videoModel = "qxl"
			addSerial = false
			showCDROM = false
		}
	} else {
		// Linux logic
		if stage == "iso" {
			diskBus = "virtio"
			nicModel = "virtio"
			if xmlVM.Firmware == "uefi" {
				videoModel = "vga"
			} else {
				videoModel = "virtio"
			}
			addSerial = true
			showCDROM = true
		} else {
			diskBus = "virtio"
			nicModel = "virtio"
			videoModel = "virtio"
			addSerial = true
			showCDROM = false
		}
	}

	// Network interface XML (virtio supports multi-queue vhost, e1000e does not)
	queueCount := min(xmlVM.VCPU, 4)
	driverXML := ""
	if nicModel == "virtio" {
		driverXML = fmt.Sprintf(`
      <driver name='vhost' queues='%d'/>`, queueCount)
	}
	var interfaceXML string
	switch xmlVM.NetworkMode {
	case model.NetworkModeNAT, "":
		interfaceXML = fmt.Sprintf(`
    <interface type='network'>
      <source network='default'/>
      <model type='%s' />%s
    </interface>`, nicModel, driverXML)
	default:
		interfaceXML = fmt.Sprintf(`
    <interface type='bridge'>
      <source bridge='%s'/>
      <model type='%s' />%s
    </interface>`, xmlVM.NetworkInterface, nicModel, driverXML)
	}

	// Disk XML
	var diskXML string
	if diskBus == "sata" {
		diskXML = fmt.Sprintf(`
    <disk type='file' device='disk'>
      <driver name='qemu' type='%s' io='io_uring' cache='none' discard='unmap'/>
      <source file='%s'/>
      <target dev='sda' bus='sata'/>
      <address type='drive' controller='0' bus='0' target='0' unit='0'/>
    </disk>`, diskDriverType, xmlVM.DiskPath)
	} else {
		diskXML = fmt.Sprintf(`
    <disk type='file' device='disk'>
      <driver name='qemu' type='%s' io='io_uring' cache='none' discard='unmap'/>
      <source file='%s'/>
      <target dev='vda' bus='virtio'/>
    </disk>`, diskDriverType, xmlVM.DiskPath)
	}

	// CDROM XML - primary CDROM (system ISO)
	var cdromAddressXML string
	if diskBus == "sata" {
		cdromAddressXML = `
      <address type='drive' controller='0' bus='0' target='0' unit='1'/>`
	}
	var cdromXML string
	if showCDROM && xmlVM.ISO != "" {
		cdromXML = fmt.Sprintf(`
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='%s'/>
      <target dev='sdb' bus='sata'/>
      <readonly/>%s
    </disk>`, xmlVM.ISO, cdromAddressXML)
	} else if showCDROM {
		cdromXML = fmt.Sprintf(`
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <target dev='sdb' bus='sata'/>
      <readonly/>%s
    </disk>`, cdromAddressXML)
	}

	// Virtio-Win driver CDROM (Windows only)
	var virtioWinCDROMXML string
	if isWindows && config.VirtioWinISOPath != "" {
		if _, err := os.Stat(config.VirtioWinISOPath); err == nil {
			virtioWinCDROMXML = fmt.Sprintf(`
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='%s'/>
      <target dev='sdc' bus='sata'/>
      <readonly/>
      <address type='drive' controller='0' bus='0' target='0' unit='2'/>
    </disk>`, config.VirtioWinISOPath)
		}
	}

	// Serial Console XML
	var serialXML string
	if addSerial {
		serialXML = `
    <serial type='pty'>
      <target type='isa-serial' port='0'/>
    </serial>
    <console type='pty'>
      <target type='serial' port='0'/>
    </console>`
	}

	// SPICE Channel (used for clipboard sharing and file transfer)
	spiceChannelXML := `
    <channel type='spicevmc'>
      <target type='virtio' name='com.redhat.spice.0'/>
    </channel>`

	// Sound (SPICE audio device)
	var soundModel string
	if isWindows {
		soundModel = "ich9"
	} else {
		soundModel = "ich6"
	}
	soundXML := fmt.Sprintf(`
    <sound model='%s'>
      <audio id='1'/>
    </sound>`, soundModel)

	// USB redirection (lets a SPICE client plug in USB devices)
	usbRedirXML := `
    <redirdev bus='usb' type='spicevmc'>
    </redirdev>
    <redirdev bus='usb' type='spicevmc'>
    </redirdev>`

	// Video XML
	var videoXML string
	if videoModel == "virtio" {
		if hasGPU && xmlVM.Firmware == "uefi" {
			videoXML = `
    <video>
      <model type='virtio' heads='1' primary='yes'>
        <acceleration accel3d='yes'/>
      </model>
    </video>`
		} else {
			videoXML = `
    <video>
      <model type='virtio' heads='1' primary='yes'>
      </model>
    </video>`
		}
	} else if videoModel == "qxl" {
		videoXML = `
    <video>
      <model type='qxl' heads='1' primary='yes' ram='65536' vram='65536' vgamem='16384'>
      </model>
    </video>`
	} else {
		videoXML = fmt.Sprintf(`
    <video>
      <model type='%s' heads='1' primary='yes'/>
    </video>`, videoModel)
	}

	// Boot order
	var bootOrder string
	if xmlVM.BootFromDisk {
		bootOrder = `<boot dev='hd'/>
    <boot dev='cdrom'/>`
	} else {
		bootOrder = `<boot dev='cdrom'/>
    <boot dev='hd'/>`
	}

	// OS Section
	var osSection string
	if xmlVM.Firmware == "uefi" {
		if currentXML != "" {
			var err error
			if osSection, err = existingUEFIOSSection(currentXML, bootOrder); err != nil {
				return "", err
			}
		}
		if osSection == "" {
			firmwareXML, err := NewUEFIFirmwareXML(xmlVM.OSType)
			if err != nil {
				return "", err
			}
			osSection = buildOSSectionWithFirmware(machineType, firmwareXML, bootOrder)
		}
	} else {
		osSection = fmt.Sprintf(`<os>
    <type arch='x86_64' machine='%s'>hvm</type>
    %s
  </os>`, machineType, bootOrder)
	}

	// Features + Clock
	var featuresXML string
	var clockXML string
	if isWindows {
		featuresXML = `
  <features>
    <acpi/>
    <apic/>
    <smm state='on'/>
    <hyperv mode='custom'>
      <relaxed state='on'/>
      <vapic state='on'/>
      <spinlocks state='on' retries='8191'/>
      <vpindex state='on'/>
      <synic state='on'/>
      <stimer state='on'>
        <direct state='on'/>
      </stimer>
      <reset state='on'/>
      <frequencies state='on'/>
    </hyperv>
  </features>`
		clockXML = `
  <clock offset='localtime'>
    <timer name='rtc' tickpolicy='catchup'/>
    <timer name='pit' tickpolicy='delay'/>
    <timer name='hpet' present='no'/>
    <timer name='hypervclock' present='yes'/>
  </clock>`
	} else {
		featuresXML = `
  <features>
    <acpi/>
    <apic/>`
		if xmlVM.Firmware == "uefi" {
			featuresXML += `
    <smm state='on'/>`
		}
		featuresXML += `
  </features>`
		clockXML = `
  <clock offset='utc'>
    <timer name='rtc' tickpolicy='catchup'/>
    <timer name='pit' tickpolicy='delay'/>
    <timer name='hpet' present='no'/>
  </clock>`
	}

	// TPM (Windows 11 requires TPM 2.0)
	var tpmXML string
	if isWindows {
		tpmXML = `
    <tpm model='tpm-tis'>
      <backend type='emulator' version='2.0'/>
    </tpm>`
	}

	cpuModeXML := `
  <cpu mode='host-passthrough' check='none'/>`

	onRebootXML := `
  <on_reboot>restart</on_reboot>`
	if !xmlVM.BootFromDisk && xmlVM.ISO != "" {
		onRebootXML = `
  <on_reboot>destroy</on_reboot>`
	}

	// Input devices
	var inputXML string
	if isWindows {
		inputXML = `
    <input type='tablet' bus='usb'/>
    <input type='keyboard' bus='ps2'/>`
	} else {
		inputXML = `
    <input type='mouse' bus='ps2'/>
    <input type='keyboard' bus='ps2'/>`
	}

	rngXML := `
    <rng model='virtio'>
      <backend model='random' path='/dev/urandom'/>
    </rng>`

	memballoonXML := `
    <memballoon model='virtio'>
      <stats period='10'/>
    </memballoon>`

	// Graphics display configuration (GL acceleration only in UEFI mode; omitted in BIOS mode to avoid a black screen)
	var eglHeadlessXML string
	if hasGPU && xmlVM.Firmware == "uefi" {
		eglHeadlessXML = fmt.Sprintf(`
    <graphics type='egl-headless'>
      <gl rendernode='%s'/>
    </graphics>`, renderNode)
	}

	graphicsXML := fmt.Sprintf(`
    <graphics type='vnc' port='-1' autoport='yes' listen='0.0.0.0' websocket='-1'>
      <listen type='address' address='0.0.0.0'/>
    </graphics>
    <graphics type='spice' port='-1' autoport='yes' listen='0.0.0.0'>
      <listen type='address' address='0.0.0.0'/>
      <clipboard copypaste='yes'/>
      <mouse mode='client'/>
      <filetransfer enable='yes'/>
    </graphics>%s`, eglHeadlessXML)

	return fmt.Sprintf(`<domain type='kvm'>
  <name>%s</name>
  <uuid>%s</uuid>
  <memory unit='MiB'>%d</memory>
  <currentMemory unit='MiB'>%d</currentMemory>
  <vcpu placement='static'>%d</vcpu>%s
  %s%s%s%s
  <devices>
    %s
    %s
    %s
    %s
    %s
    %s
    %s
    %s
    %s
    %s
    %s
    %s
    %s
    %s
  </devices>
</domain>`,
		xmlVM.Name,
		xmlVM.UUID,
		xmlVM.Memory,
		xmlVM.Memory,
		xmlVM.VCPU,
		cpuModeXML,
		onRebootXML,
		osSection,
		featuresXML,
		clockXML,
		diskXML,
		cdromXML,
		virtioWinCDROMXML,
		interfaceXML,
		graphicsXML,
		videoXML,
		spiceChannelXML,
		soundXML,
		usbRedirXML,
		rngXML,
		memballoonXML,
		inputXML,
		serialXML,
		tpmXML,
	), nil
}

// detectRenderNode checks whether the host's GPU render node is available
func detectRenderNode() (string, string) {
	renderNode := "/dev/dri/renderD128"
	if _, err := os.Stat(renderNode); err != nil {
		return "", ""
	}

	// Read the GPU vendor ID
	vendorBytes, err := os.ReadFile("/sys/class/drm/renderD128/device/vendor")
	if err != nil {
		return renderNode, "unknown"
	}
	vendor := strings.TrimSpace(string(vendorBytes))
	return renderNode, vendor
}

// qemuSupportsGL checks whether QEMU was built with virgl/OpenGL acceleration support
func qemuSupportsGL() bool {
	cmd := exec.Command("qemu-system-x86_64", "-device", "help")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "virtio-vga-gl")
}

// PartialReconfigureError means the domain was redefined with the new
// settings but could not be renamed, and putting the previous definition
// back failed too: the domain now has the new settings under Name, its old
// name.
type PartialReconfigureError struct {
	Name string
	Err  error
}

func (e *PartialReconfigureError) Error() string { return e.Err.Error() }
func (e *PartialReconfigureError) Unwrap() error { return e.Err }

// domainOps is the part of a libvirt domain ReconfigureDomain needs; tests
// replace it.
type domainOps interface {
	Name() (string, error)
	InactiveXML() (string, error)
	Define(xml string) error
	Rename(name string) error
}

type libvirtDomainOps struct {
	conn   *libvirt.Connect
	domain *libvirt.Domain
	uuid   string
}

// Name looks the domain up again: a handle's name is cached and does not see
// a rename made elsewhere.
func (o libvirtDomainOps) Name() (string, error) {
	d, err := o.conn.LookupDomainByUUIDString(o.uuid)
	if err != nil {
		return "", err
	}
	defer d.Free()
	return d.GetName()
}

// InactiveXML includes secrets, so redefining from it keeps them. Without
// permission to read secrets it falls back to the plain definition, as
// regenerating from the model always did; a rollback then cannot restore
// passwords set outside this service.
func (o libvirtDomainOps) InactiveXML() (string, error) {
	x, err := o.domain.GetXMLDesc(inactiveXMLFlags)
	if err == nil {
		return x, nil
	}
	logger.Error("Cannot read the domain definition with secrets; using the plain one", zap.String("uuid", o.uuid), zap.Error(err))
	return o.domain.GetXMLDesc(libvirt.DOMAIN_XML_INACTIVE)
}
func (o libvirtDomainOps) Define(xml string) error {
	d, err := o.conn.DomainDefineXML(xml)
	if err != nil {
		return err
	}
	return d.Free()
}
func (o libvirtDomainOps) Rename(name string) error { return o.domain.Rename(name, 0) }

func withDomainOps(uuid string, fn func(domainOps) error) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}
	domain, err := conn.LookupDomainByUUIDString(uuid)
	if err != nil {
		return fmt.Errorf("failed to find domain: %w", err)
	}
	defer domain.Free()
	return fn(libvirtDomainOps{conn: conn, domain: domain, uuid: uuid})
}

// ReconfigureDomain redefines vm's domain from the VM model. If the rename
// fails after the redefine, the previous definition is put back before
// returning; if that fails too, the error is a *PartialReconfigureError.
//
// On success it returns a rollback that restores the previous definition
// and name, for callers whose own commit fails afterwards. Rollback returns
// the domain's name afterwards as read back from libvirt (the new name if it
// could not even rename it back); on error the domain keeps the new settings
// under that name, and "" means the name could not be read.
func ReconfigureDomain(vm *model.VM) (rollback func() (string, error), err error) {
	var undo func(domainOps) (string, error)
	if err := withDomainOps(vm.UUID, func(ops domainOps) error {
		var err error
		undo, err = reconfigure(ops, vm, generateDomainXML)
		return err
	}); err != nil {
		return nil, err
	}
	return func() (string, error) {
		name := ""
		err := withDomainOps(vm.UUID, func(ops domainOps) error {
			var err error
			name, err = undo(ops)
			return err
		})
		return name, err
	}, nil
}

func reconfigure(ops domainOps, vm *model.VM, generate func(*model.VM, string) (string, error)) (func(domainOps) (string, error), error) {
	origName, err := ops.Name()
	if err != nil {
		return nil, fmt.Errorf("failed to get domain name: %w", err)
	}
	origXML, err := ops.InactiveXML()
	if err != nil {
		return nil, fmt.Errorf("failed to get domain XML: %w", err)
	}

	xmlVM := *vm
	xmlVM.Name = origName
	newXML, err := generate(&xmlVM, origXML)
	if err != nil {
		return nil, err
	}

	if err := ops.Define(newXML); err != nil {
		return nil, fmt.Errorf("failed to redefine domain: %w", err)
	}

	renamed := false
	if vm.Name != origName {
		if err := ops.Rename(vm.Name); err != nil {
			if rbErr := ops.Define(origXML); rbErr != nil {
				return nil, &PartialReconfigureError{Name: origName, Err: fmt.Errorf(
					"failed to rename domain to %q (%v), and restoring its previous configuration failed: %w", vm.Name, err, rbErr)}
			}
			return nil, fmt.Errorf("failed to rename domain to %q (previous configuration restored): %w", vm.Name, err)
		}
		renamed = true
	}

	// actualName reads the name back after a failed step; "" if it cannot.
	actualName := func(ops domainOps) string {
		name, _ := ops.Name()
		return name
	}
	return func(ops domainOps) (string, error) {
		if renamed {
			if err := ops.Rename(origName); err != nil {
				return actualName(ops), fmt.Errorf("failed to rename domain back to %q: %w", origName, err)
			}
		}
		if err := ops.Define(origXML); err != nil {
			return actualName(ops), fmt.Errorf("failed to restore previous domain configuration: %w", err)
		}
		return origName, nil
	}, nil
}

func IsDomainNotFound(err error) bool {
	if err == nil {
		return false
	}
	if libvirtErr, ok := err.(libvirt.Error); ok {
		return libvirtErr.Code == libvirt.ERR_NO_DOMAIN
	}
	return false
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

func GetDomainGraphicsPortsByName(name string) (vncPort int, wsPort int, spicePort int, spiceTlsPort int, err error) {
	conn, errConn := GetConnection()
	if errConn != nil {
		return 0, 0, 0, 0, errConn
	}

	dom, errLookup := conn.LookupDomainByName(name)
	if errLookup != nil {
		return 0, 0, 0, 0, errLookup
	}
	defer dom.Free()

	return getDomainGraphicsPorts(dom)
}

func getDomainGraphicsPorts(dom *libvirt.Domain) (vncPort int, wsPort int, spicePort int, spiceTlsPort int, err error) {
	xml, errDesc := dom.GetXMLDesc(0)
	if errDesc != nil {
		return 0, 0, 0, 0, fmt.Errorf("failed to get domain XML: %w", errDesc)
	}

	// VNC port
	reVnc := regexp.MustCompile(`graphics type='vnc' port='(\d+)'`)
	matchesVnc := reVnc.FindStringSubmatch(xml)
	if len(matchesVnc) > 1 {
		vncPort, _ = strconv.Atoi(matchesVnc[1])
	}

	// VNC WebSocket port
	reWS := regexp.MustCompile(`graphics type='vnc'.*websocket='(\d+)'`)
	matchesWS := reWS.FindStringSubmatch(xml)
	if len(matchesWS) > 1 {
		wsPort, _ = strconv.Atoi(matchesWS[1])
	}

	// Spice port
	reSpice := regexp.MustCompile(`graphics type='spice' port='(\d+)'`)
	matchesSpice := reSpice.FindStringSubmatch(xml)
	if len(matchesSpice) > 1 {
		spicePort, _ = strconv.Atoi(matchesSpice[1])
	}

	// Spice TLS port
	reSpiceTls := regexp.MustCompile(`graphics type='spice'.*tlsPort='(\d+)'`)
	matchesSpiceTls := reSpiceTls.FindStringSubmatch(xml)
	if len(matchesSpiceTls) > 1 {
		spiceTlsPort, _ = strconv.Atoi(matchesSpiceTls[1])
	}

	return vncPort, wsPort, spicePort, spiceTlsPort, nil
}

func SetDomainAutostart(uuid string, autostart bool) error {
	domain, err := GetDomainByUUID(uuid)
	if err != nil {
		return err
	}
	defer domain.Free()

	return domain.SetAutostart(autostart)
}

type DomainLifecycleCallback func(domainUUID string, event int, detail int)

func RegisterDomainEventCallback(callback DomainLifecycleCallback) (int, error) {
	conn, err := GetConnection()
	if err != nil {
		return -1, err
	}

	cb := func(c *libvirt.Connect, d *libvirt.Domain, event *libvirt.DomainEventLifecycle) {
		uuidStr, err := d.GetUUIDString()
		if err != nil || uuidStr == "" {
			return
		}
		callback(uuidStr, int(event.Event), event.Detail)
	}

	regID, err := conn.DomainEventLifecycleRegister(nil, cb)
	if err != nil {
		return -1, fmt.Errorf("failed to register domain lifecycle event: %w", err)
	}

	// Register reboot event to detect internal guest OS reboots (passes event code = -1)
	rebootCb := func(c *libvirt.Connect, d *libvirt.Domain) {
		uuidStr, err := d.GetUUIDString()
		if err != nil || uuidStr == "" {
			return
		}
		callback(uuidStr, -1, 0)
	}
	if _, err := conn.DomainEventRebootRegister(nil, rebootCb); err != nil {
		fmt.Printf("Failed to register domain reboot event: %v\n", err)
	}

	return regID, nil
}

func SendEnterKey(uuid string) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	domain, err := conn.LookupDomainByUUIDString(uuid)
	if err != nil {
		return err
	}
	defer domain.Free()

	return domain.SendKey(0, 100, []uint{28}, 0)
}

func EjectCDROM(uuid string) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	domain, err := conn.LookupDomainByUUIDString(uuid)
	if err != nil {
		return err
	}
	defer domain.Free()

	ejectXML := `<disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <target dev='sdb' bus='sata'/>
      <readonly/>
    </disk>`

	flags := libvirt.DOMAIN_DEVICE_MODIFY_LIVE | libvirt.DOMAIN_DEVICE_MODIFY_FORCE
	return domain.UpdateDeviceFlags(ejectXML, flags)
}
