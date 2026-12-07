package ifconfig

import (
	"fmt"
	"net"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/vishvananda/netlink"
)

func ReplaceDefaultRoute(v6Addr string) error {
	return netlink.RouteReplace(
		&netlink.Route{
			Dst: &net.IPNet{
				IP:   net.IPv6zero,
				Mask: net.CIDRMask(0, 128),
			},
			Gw: net.ParseIP(v6Addr),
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
