package ifconfig

import (
	"fmt"
	"time"

	"net"

	"github.com/sirupsen/logrus"
	"github.com/vishvananda/netlink"
)

func ReplaceDefaultRoute(linkIndex int, v6Addr string) error {
	gatewayIP, _, err := net.ParseCIDR(v6Addr)
	if err != nil || gatewayIP.To4() != nil {
		return fmt.Errorf("invalid IPv6 link address %q", v6Addr)
	}
	gatewayIP = gatewayIP.To16()
	switch gatewayIP[15] {
	case 1:
		gatewayIP[15] = 2
	case 2:
		gatewayIP[15] = 1
	default:
		return fmt.Errorf("expected link endpoint ::1 or ::2")
	}

	return netlink.RouteReplace(
		&netlink.Route{
			LinkIndex: linkIndex,
			Dst: &net.IPNet{
				IP:   net.IPv6zero,
				Mask: net.CIDRMask(0, 128),
			},
			Gw: gatewayIP,
		},
	)
}

func DelInterfaceIPs(ifName string) error {
	link, err := netlink.LinkByName(ifName)
	if err != nil {
		logrus.Errorf("Find Link By Name %s Error: %s", ifName, err.Error())
		return err
	}
	addrList, err := netlink.AddrList(link, netlink.FAMILY_V6)
	if err != nil {
		logrus.Errorf("Find Addr List By Link Name %s Error: %s", ifName, err.Error())
		return err
	}
	for _, addr := range addrList {
		if !addr.IP.IsLinkLocalUnicast() {
			netlink.AddrDel(link, &addr)
		}
	}
	return nil
}

func SetInterfaceIP(ifName, v6Addr string) error {
	ip, network, err := net.ParseCIDR(v6Addr)
	if err != nil || ip.To4() != nil {
		return fmt.Errorf("invalid IPv6 CIDR %q", v6Addr)
	}
	network.IP = ip.To16()
	handle, err := netlink.NewHandle()
	if err != nil {
		return err
	}
	defer handle.Delete()
	if err = handle.SetSocketTimeout(3 * time.Second); err != nil {
		return err
	}
	link, err := handle.LinkByName(ifName)
	if err != nil {
		return err
	}
	if link.Attrs().Flags&net.FlagUp == 0 {
		if err = handle.LinkSetUp(link); err != nil {
			return err
		}
	}
	return handle.AddrReplace(link, &netlink.Addr{IPNet: network})
}
