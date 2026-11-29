package ifconfig

import (
	"fmt"
	"time"

	"net"

	"strings"

	"github.com/sirupsen/logrus"
	"github.com/vishvananda/netlink"
)

func ReplaceDefaultRoute(linkIndex int, v4Addr string) error {
	gatewayIP := net.ParseIP(strings.Split(v4Addr, "/")[0])
	if gatewayIP[15]%4 == 1 {
		gatewayIP[15] += 1
	} else if gatewayIP[15]%4 == 2 {
		gatewayIP[15] -= 1
	}
	return netlink.RouteReplace(
		&netlink.Route{
			LinkIndex: linkIndex,
			Dst: &net.IPNet{
				IP:   []byte{0, 0, 0, 0},
				Mask: []byte{0, 0, 0, 0},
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
	addrList, err := netlink.AddrList(link, netlink.FAMILY_V4)
	if err != nil {
		logrus.Errorf("Find Addr List By Link Name %s Error: %s", ifName, err.Error())
		return err
	}
	for _, addr := range addrList {
		netlink.AddrDel(link, &addr)
	}
	return nil
}

func SetInterfaceIP(ifName, v4Addr string) error {
	ip, network, err := net.ParseCIDR(v4Addr)
	if err != nil || ip.To4() == nil {
		return fmt.Errorf("invalid IPv4 CIDR %q", v4Addr)
	}
	network.IP = ip.To4()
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
