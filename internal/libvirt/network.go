package libvirt

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/libvirt/libvirt-go"
)

func GetAllNetworks() ([]*libvirt.Network, error) {
	conn, err := GetConnection()
	if err != nil {
		return nil, err
	}

	networks, err := conn.ListAllNetworks(libvirt.CONNECT_LIST_NETWORKS_ACTIVE | libvirt.CONNECT_LIST_NETWORKS_INACTIVE)
	if err != nil {
		return nil, err
	}

	result := make([]*libvirt.Network, 0, len(networks))
	for i := range networks {
		result = append(result, &networks[i])
	}

	return result, nil
}

func GetNetworkByName(name string) (*libvirt.Network, error) {
	conn, err := GetConnection()
	if err != nil {
		return nil, err
	}

	return conn.LookupNetworkByName(name)
}

func CreateNetwork(name, bridgeName string) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	xml := fmt.Sprintf(`
<network>
  <name>%s</name>
  <bridge name='%s'/>
  <forward mode='nat'/>
  <ip address='192.168.122.1' netmask='255.255.255.0'>
    <dhcp>
      <range start='192.168.122.2' end='192.168.122.254'/>
    </dhcp>
  </ip>
</network>`, name, bridgeName)

	_, err = conn.NetworkDefineXML(xml)
	if err != nil {
		return fmt.Errorf("failed to define network: %w", err)
	}

	network, err := conn.LookupNetworkByName(name)
	if err != nil {
		return err
	}

	return network.Create()
}

func GetNetworkInfo(network *libvirt.Network) (map[string]string, error) {
	info, err := network.GetXMLDesc(0)
	if err != nil {
		return nil, err
	}

	name, _ := network.GetName()

	return map[string]string{
		"name":    name,
		"xmlDesc": info,
	}, nil
}

func EnsureNATNetwork() error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	network, err := conn.LookupNetworkByName("default")
	if err != nil {
		return fmt.Errorf("failed to lookup default network: %w", err)
	}

	active, err := network.IsActive()
	if err != nil {
		return fmt.Errorf("failed to check default network state: %w", err)
	}

	if !active {
		if err := network.SetAutostart(true); err != nil {
			return fmt.Errorf("failed to set default network autostart: %w", err)
		}
		if err := network.Create(); err != nil {
			return fmt.Errorf("failed to start default network: %w", err)
		}
	}

	return nil
}

func isBridge(iface string) (bool, error) {
	out, err := RunCommand(fmt.Sprintf("brctl show %s 2>/dev/null", iface))
	if err != nil {
		return false, nil
	}
	return len(out) > 0, nil
}

func EnsureBridgeForInterface(iface string) (string, error) {
	if iface == "" {
		return "", fmt.Errorf("interface name is empty")
	}

	isBr, err := isBridge(iface)
	if err != nil {
		return "", err
	}
	if isBr {
		return iface, nil
	}

	bridgeName := fmt.Sprintf("br-%s", iface)

	interfacesPath := "/etc/network/interfaces"
	data, err := os.ReadFile(interfacesPath)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", interfacesPath, err)
	}

	// Check whether the bridge is already configured
	bridgeBlock := fmt.Sprintf("iface %s inet", bridgeName)
	if strings.Contains(string(data), bridgeBlock) {
		return bridgeName, nil
	}

	// Parse the original interface's configuration
	config, err := parseInterfaceConfig(string(data), iface)
	if err != nil {
		return "", fmt.Errorf("failed to parse interface config for %s: %w", iface, err)
	}

	// Generate the new interfaces content and write it out
	newData := rewriteInterfacesForBridge(string(data), iface, bridgeName, config)
	backupPath := interfacesPath + ".nimoos.bak"
	_ = os.WriteFile(backupPath, data, 0644)
	if err := os.WriteFile(interfacesPath, []byte(newData), 0644); err != nil {
		return "", fmt.Errorf("failed to write %s: %w", interfacesPath, err)
	}

	// Restart the networking service so the config takes effect (handles both static IP and DHCP)
	if _, err := RunCommand("systemctl restart networking"); err != nil {
		return "", fmt.Errorf("failed to restart networking: %w", err)
	}

	return bridgeName, nil
}

type interfaceConfig struct {
	method  string // static, dhcp, manual
	address string
	netmask string
	gateway string
	dns     []string
}

var ifaceLineRe = regexp.MustCompile(`^iface\s+(\S+)\s+inet\s+(\S+)`)

func parseInterfaceConfig(interfacesContent, iface string) (*interfaceConfig, error) {
	scanner := bufio.NewScanner(strings.NewReader(interfacesContent))
	config := &interfaceConfig{method: "static"}
	inBlock := false

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}

		m := ifaceLineRe.FindStringSubmatch(line)
		if m != nil {
			if m[1] == iface {
				inBlock = true
				config.method = m[2]
			} else if inBlock {
				break
			}
			continue
		}

		if inBlock {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "iface ") || strings.HasPrefix(trimmed, "auto ") {
				break
			}
			if strings.HasPrefix(trimmed, "address ") {
				config.address = strings.TrimSpace(strings.TrimPrefix(trimmed, "address "))
			}
			if strings.HasPrefix(trimmed, "netmask ") {
				config.netmask = strings.TrimSpace(strings.TrimPrefix(trimmed, "netmask "))
			}
			if strings.HasPrefix(trimmed, "gateway ") {
				config.gateway = strings.TrimSpace(strings.TrimPrefix(trimmed, "gateway "))
			}
			if strings.HasPrefix(trimmed, "dns-nameservers ") {
				config.dns = strings.Fields(strings.TrimPrefix(trimmed, "dns-nameservers "))
			}
		}
	}

	return config, nil
}

func rewriteInterfacesForBridge(content, iface, bridgeName string, config *interfaceConfig) string {
	if strings.Contains(content, fmt.Sprintf("iface %s inet", bridgeName)) {
		return content
	}

	var out strings.Builder
	scanner := bufio.NewScanner(strings.NewReader(content))
	inBlock := false
	skipOriginal := false
	autoInserted := false

	for scanner.Scan() {
		line := scanner.Text()

		m := ifaceLineRe.FindStringSubmatch(line)
		if m != nil {
			if m[1] == iface {
				inBlock = true
				skipOriginal = true
				out.WriteString(fmt.Sprintf("iface %s inet manual\n", iface))
				continue
			} else if inBlock {
				inBlock = false
				skipOriginal = false

				if !autoInserted {
					writeBridgeBlock(&out, bridgeName, iface, config)
					autoInserted = true
				}
				out.WriteString(line + "\n")
				continue
			}
		}

		if skipOriginal {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "iface ") || strings.HasPrefix(trimmed, "auto ") {
				inBlock = false
				skipOriginal = false

				if !autoInserted {
					writeBridgeBlock(&out, bridgeName, iface, config)
					autoInserted = true
				}
				out.WriteString(line + "\n")
				continue
			}
			continue
		}

		if !skipOriginal && !autoInserted && strings.HasPrefix(strings.TrimSpace(line), "auto ") && strings.Contains(line, iface) {
			out.WriteString(line + "\n")
			continue
		}

		out.WriteString(line + "\n")
	}

	if !autoInserted {
		writeBridgeBlock(&out, bridgeName, iface, config)
	}

	return out.String()
}

func writeBridgeBlock(out *strings.Builder, bridgeName, ports string, config *interfaceConfig) {
	method := config.method
	if method != "static" && method != "dhcp" {
		method = "dhcp"
	}

	out.WriteString(fmt.Sprintf("\nauto %s\n", bridgeName))
	out.WriteString(fmt.Sprintf("iface %s inet %s\n", bridgeName, method))
	out.WriteString(fmt.Sprintf("    bridge_ports %s\n", ports))
	out.WriteString("    bridge_stp off\n")
	out.WriteString("    bridge_fd 0\n")
	if method == "static" && config.address != "" {
		out.WriteString(fmt.Sprintf("    address %s\n", config.address))
		out.WriteString(fmt.Sprintf("    netmask %s\n", config.netmask))
		if config.gateway != "" {
			out.WriteString(fmt.Sprintf("    gateway %s\n", config.gateway))
		}
	}
	if len(config.dns) > 0 {
		out.WriteString(fmt.Sprintf("    dns-nameservers %s\n", strings.Join(config.dns, " ")))
	}
	out.WriteString("\n")
}
