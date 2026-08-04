package libvirt

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/NimoTech/NimoOS-KVM/config"
	"github.com/NimoTech/NimoOS-KVM/model"
	"github.com/libvirt/libvirt-go"
)

func EnsureQcow2NvramTemplates() error {
	entries := []struct{ src, dst string }{
		{"/usr/share/OVMF/OVMF_VARS_4M.fd", "/usr/share/OVMF/OVMF_VARS_4M.qcow2"},
		{"/usr/share/OVMF/OVMF_VARS_4M.ms.fd", "/usr/share/OVMF/OVMF_VARS_4M.ms.qcow2"},
	}
	for _, e := range entries {
		if err := ensureQcow2File(e.src, e.dst); err != nil {
			return err
		}
	}
	return nil
}

func ensureQcow2File(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	cmd := exec.Command("qemu-img", "convert", "-f", "raw", "-O", "qcow2", src, dst)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("qemu-img convert %s failed: %s: %w", src, string(output), err)
	}
	return nil
}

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

func generateDomainXML(vm *model.VM) string {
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
		ovmfCodeFile := "/usr/share/OVMF/OVMF_CODE_4M.fd"
		ovmfVarsFile := "/usr/share/OVMF/OVMF_VARS_4M.qcow2"
		if isWindows {
			ovmfCodeFile = "/usr/share/OVMF/OVMF_CODE_4M.ms.fd"
			ovmfVarsFile = "/usr/share/OVMF/OVMF_VARS_4M.ms.qcow2"
		}
		osSection = fmt.Sprintf(`<os>
    <type arch='x86_64' machine='%s'>hvm</type>
    <loader readonly='yes' type='pflash'>%s</loader>
    <nvram template='%s' templateFormat='qcow2'/>
    %s
  </os>`, machineType, ovmfCodeFile, ovmfVarsFile, bootOrder)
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
	)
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
