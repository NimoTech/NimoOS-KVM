package libvirt

import (
	"fmt"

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

	// 检查网桥是否已存在
	out, err := RunCommand(fmt.Sprintf("brctl show %s 2>/dev/null", bridgeName))
	if err == nil && len(out) > 0 {
		return bridgeName, nil
	}

	// 创建网桥
	cmds := []string{
		fmt.Sprintf("brctl addbr %s", bridgeName),
		fmt.Sprintf("brctl addif %s %s", bridgeName, iface),
		fmt.Sprintf("ip link set %s up", bridgeName),
	}
	for _, cmd := range cmds {
		if _, err := RunCommand(cmd); err != nil {
			return "", fmt.Errorf("failed to execute '%s': %w", cmd, err)
		}
	}

	return bridgeName, nil
}
