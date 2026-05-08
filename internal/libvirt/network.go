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