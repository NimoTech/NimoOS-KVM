package libvirt

import (
	"strings"
	"testing"
)

const staticSample = `# This file describes the network interfaces available on your system
# and how to activate them. For more information, see interfaces(5).

source /etc/network/interfaces.d/*

# The loopback network interface
auto lo
iface lo inet loopback
auto eno1
iface eno1 inet static
      address 192.168.137.253
      netmask 255.255.255.0
      gateway 192.168.137.1
      dns-nameservers 8.8.8.8 114.114.114.114
`

const dhcpSample = `# This file describes the network interfaces available on your system
# and how to activate them. For more information, see interfaces(5).

source /etc/network/interfaces.d/*

# The loopback network interface
auto lo
iface lo inet loopback
auto eno1
iface eno1 inet dhcp
`

func mustParse(t *testing.T, content, iface string) *interfaceConfig {
	t.Helper()
	cfg, err := parseInterfaceConfig(content, iface)
	if err != nil {
		t.Fatalf("parseInterfaceConfig failed: %v", err)
	}
	return cfg
}

func TestParseInterfaceConfigStatic(t *testing.T) {
	cfg := mustParse(t, staticSample, "eno1")

	if cfg.method != "static" {
		t.Errorf("expected method=static, got %s", cfg.method)
	}
	if cfg.address != "192.168.137.253" {
		t.Errorf("expected address=192.168.137.253, got %s", cfg.address)
	}
	if cfg.netmask != "255.255.255.0" {
		t.Errorf("expected netmask=255.255.255.0, got %s", cfg.netmask)
	}
	if cfg.gateway != "192.168.137.1" {
		t.Errorf("expected gateway=192.168.137.1, got %s", cfg.gateway)
	}
	if len(cfg.dns) != 2 || cfg.dns[0] != "8.8.8.8" || cfg.dns[1] != "114.114.114.114" {
		t.Errorf("expected dns=[8.8.8.8 114.114.114.114], got %v", cfg.dns)
	}
}

func TestParseInterfaceConfigDHCP(t *testing.T) {
	cfg := mustParse(t, dhcpSample, "eno1")

	if cfg.method != "dhcp" {
		t.Errorf("expected method=dhcp, got %s", cfg.method)
	}
	if cfg.address != "" {
		t.Errorf("expected no address for dhcp, got %s", cfg.address)
	}
	if cfg.gateway != "" {
		t.Errorf("expected no gateway for dhcp, got %s", cfg.gateway)
	}
}

func TestParseInterfaceConfigLoopback(t *testing.T) {
	cfg := mustParse(t, dhcpSample, "lo")

	if cfg.method != "loopback" {
		t.Errorf("expected method=loopback, got %s", cfg.method)
	}
}

func TestRewriteInterfacesForBridgeStatic(t *testing.T) {
	cfg := mustParse(t, staticSample, "eno1")
	result := rewriteInterfacesForBridge(staticSample, "eno1", "br-eno1", cfg)

	checks := []string{
		"iface br-eno1 inet static",
		"bridge_ports eno1",
		"bridge_stp off",
		"bridge_fd 0",
		"address 192.168.137.253",
		"netmask 255.255.255.0",
		"gateway 192.168.137.1",
		"dns-nameservers 8.8.8.8 114.114.114.114",
		"iface eno1 inet manual",
	}
	for _, c := range checks {
		if !strings.Contains(result, c) {
			t.Errorf("expected result to contain %q", c)
		}
	}

	if strings.Contains(result, "iface eno1 inet static") {
		t.Error("old static eno1 block should have been removed")
	}
	if strings.Contains(result, "iface eno1 inet dhcp") {
		t.Error("should not contain dhcp for eno1")
	}
	if strings.Contains(result, "      address 192.168.137.253") {
		t.Error("indented address lines from old eno1 block should have been removed")
	}
}

func TestRewriteInterfacesForBridgeDHCP(t *testing.T) {
	cfg := mustParse(t, dhcpSample, "eno1")
	result := rewriteInterfacesForBridge(dhcpSample, "eno1", "br-eno1", cfg)

	checks := []string{
		"iface br-eno1 inet dhcp",
		"bridge_ports eno1",
		"bridge_stp off",
		"bridge_fd 0",
		"iface eno1 inet manual",
	}
	for _, c := range checks {
		if !strings.Contains(result, c) {
			t.Errorf("expected result to contain %q", c)
		}
	}

	if strings.Contains(result, "address ") {
		t.Error("dhcp bridge block should not contain address line")
	}
	if strings.Contains(result, "gateway ") {
		t.Error("dhcp bridge block should not contain gateway line")
	}
	if strings.Contains(result, "dns-nameservers ") {
		t.Error("dhcp bridge block should not contain dns-nameservers line")
	}
}

func TestRewriteInterfacesForBridgeIdempotent(t *testing.T) {
	cfg := mustParse(t, staticSample, "eno1")
	first := rewriteInterfacesForBridge(staticSample, "eno1", "br-eno1", cfg)

	secondCfg := mustParse(t, first, "eno1")
	second := rewriteInterfacesForBridge(first, "eno1", "br-eno1", secondCfg)

	if first != second {
		t.Logf("first:\n%s", first)
		t.Logf("second:\n%s", second)
		t.Error("rewrite should be idempotent")
	}
}

func TestRewriteInterfacesForBridgePreservesOtherBlocks(t *testing.T) {
	cfg := mustParse(t, staticSample, "eno1")
	result := rewriteInterfacesForBridge(staticSample, "eno1", "br-eno1", cfg)

	preserved := []string{
		"source /etc/network/interfaces.d/*",
		"auto lo",
		"iface lo inet loopback",
	}
	for _, c := range preserved {
		if !strings.Contains(result, c) {
			t.Errorf("should preserve: %q", c)
		}
	}
}

const dualInterfacesSample = `# This file describes the network interfaces available on your system
# and how to activate them. For more information, see interfaces(5).

source /etc/network/interfaces.d/*

# The loopback network interface
auto lo
iface lo inet loopback
auto eno1
iface eno1 inet static
      address 192.168.137.253
      netmask 255.255.255.0
      gateway 192.168.137.1
      dns-nameservers 8.8.8.8 114.114.114.114
auto eno2
iface eno2 inet dhcp
`

func TestParseInterfaceConfigDualInterfaces(t *testing.T) {
	cfg1 := mustParse(t, dualInterfacesSample, "eno1")
	if cfg1.method != "static" {
		t.Errorf("eno1: expected static, got %s", cfg1.method)
	}
	if cfg1.address != "192.168.137.253" {
		t.Errorf("eno1: expected address, got %q", cfg1.address)
	}

	cfg2 := mustParse(t, dualInterfacesSample, "eno2")
	if cfg2.method != "dhcp" {
		t.Errorf("eno2: expected dhcp, got %s", cfg2.method)
	}
	if cfg2.address != "" {
		t.Errorf("eno2: expected no address, got %q", cfg2.address)
	}
}

func TestRewriteDualInterfacesBridgeEno1Only(t *testing.T) {
	cfg := mustParse(t, dualInterfacesSample, "eno1")
	result := rewriteInterfacesForBridge(dualInterfacesSample, "eno1", "br-eno1", cfg)

	checks := []string{
		"iface br-eno1 inet static",
		"bridge_ports eno1",
		"iface eno1 inet manual",
	}
	for _, c := range checks {
		if !strings.Contains(result, c) {
			t.Errorf("expected %q", c)
		}
	}

	// eno2 dhcp block must be untouched
	eno2Checks := []string{
		"auto eno2",
		"iface eno2 inet dhcp",
	}
	for _, c := range eno2Checks {
		if !strings.Contains(result, c) {
			t.Errorf("eno2 should be preserved: %q", c)
		}
	}

	// eno1 static must be gone
	if strings.Contains(result, "iface eno1 inet static") {
		t.Error("old eno1 static block should be removed")
	}
}

func TestRewriteDualInterfacesBridgeEno2Only(t *testing.T) {
	cfg := mustParse(t, dualInterfacesSample, "eno2")
	result := rewriteInterfacesForBridge(dualInterfacesSample, "eno2", "br-eno2", cfg)

	checks := []string{
		"iface br-eno2 inet dhcp",
		"bridge_ports eno2",
		"iface eno2 inet manual",
	}
	for _, c := range checks {
		if !strings.Contains(result, c) {
			t.Errorf("expected %q", c)
		}
	}

	// eno1 static block must be untouched
	eno1Checks := []string{
		"auto eno1",
		"iface eno1 inet static",
		"address 192.168.137.253",
		"netmask 255.255.255.0",
		"gateway 192.168.137.1",
	}
	for _, c := range eno1Checks {
		if !strings.Contains(result, c) {
			t.Errorf("eno1 should be preserved: %q", c)
		}
	}
}

func TestRewriteDualInterfacesBridgeBothSequentially(t *testing.T) {
	cfg1 := mustParse(t, dualInterfacesSample, "eno1")
	afterEno1 := rewriteInterfacesForBridge(dualInterfacesSample, "eno1", "br-eno1", cfg1)

	cfg2 := mustParse(t, afterEno1, "eno2")
	afterBoth := rewriteInterfacesForBridge(afterEno1, "eno2", "br-eno2", cfg2)

	checks := []string{
		"iface br-eno1 inet static",
		"bridge_ports eno1",
		"iface eno1 inet manual",
		"iface br-eno2 inet dhcp",
		"bridge_ports eno2",
		"iface eno2 inet manual",
	}
	for _, c := range checks {
		if !strings.Contains(afterBoth, c) {
			t.Errorf("expected %q", c)
		}
	}

	if strings.Contains(afterBoth, "iface eno1 inet static") {
		t.Error("old eno1 static block should be removed")
	}
	if strings.Contains(afterBoth, "iface eno2 inet dhcp") {
		t.Error("old eno2 dhcp block should be removed")
	}
}

const minimalSample = `auto eno1
iface eno1 inet static
    address 10.0.0.1
    netmask 255.255.255.0
`

func TestRewriteMinimalStaticNoGateway(t *testing.T) {
	cfg := mustParse(t, minimalSample, "eno1")

	if cfg.address != "10.0.0.1" {
		t.Errorf("expected address=10.0.0.1, got %s", cfg.address)
	}
	if cfg.gateway != "" {
		t.Errorf("expected no gateway, got %s", cfg.gateway)
	}

	result := rewriteInterfacesForBridge(minimalSample, "eno1", "br-eno1", cfg)

	if !strings.Contains(result, "address 10.0.0.1") {
		t.Error("should preserve address")
	}
	if !strings.Contains(result, "netmask 255.255.255.0") {
		t.Error("should preserve netmask")
	}
	if strings.Contains(result, "gateway") {
		t.Error("should not contain gateway")
	}
}

func TestRewriteBlockAtEndOfFileNoTrailingNewline(t *testing.T) {
	// Intentionally no trailing newline
	content := "auto lo\niface lo inet loopback\nauto eno1\niface eno1 inet static\n    address 192.168.1.1\n    netmask 255.255.255.0\n    gateway 192.168.1.254"

	cfg := mustParse(t, content, "eno1")
	result := rewriteInterfacesForBridge(content, "eno1", "br-eno1", cfg)

	checks := []string{
		"iface br-eno1 inet static",
		"address 192.168.1.1",
		"netmask 255.255.255.0",
		"gateway 192.168.1.254",
		"iface eno1 inet manual",
		"iface lo inet loopback",
	}
	for _, c := range checks {
		if !strings.Contains(result, c) {
			t.Errorf("expected %q", c)
		}
	}

	if strings.Contains(result, "iface eno1 inet static") {
		t.Error("old static block should be removed")
	}
}

func TestParseInterfaceNotFound(t *testing.T) {
	cfg := mustParse(t, staticSample, "nonexistent")

	if cfg.method != "static" {
		t.Errorf("expected default method=static, got %s", cfg.method)
	}
	if cfg.address != "" {
		t.Errorf("expected no address, got %q", cfg.address)
	}
}
