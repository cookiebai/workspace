package main

import (
	"os"
	"os/exec"
	"os/signal"
	"satellite/config"
	"satellite/data"
	"satellite/pkg/configure"
	"satellite/pkg/frr"
	"satellite/pkg/ifconfig"
	"syscall"
)

func main() {
	if out, err := exec.Command("sysctl", "-w", "net.ipv6.conf.all.forwarding=1").CombinedOutput(); err != nil {
		panic(string(out))
	}
	data.InitTopoInfoData()
	err := frr.StartFrr()
	if err != nil {
		panic(err)
	}
	ifconfig.InitInterfaceWatcher()
	configure.InitConfigurationWatcher(config.TopoInfoPath)
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
}
