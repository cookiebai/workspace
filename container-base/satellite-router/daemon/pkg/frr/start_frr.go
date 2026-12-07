package frr

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"github.com/sirupsen/logrus"
)

func StartFrr() error {
	// service frr start
	cmd := exec.Command(
		"service",
		"frr",
		"start",
	)
	err := cmd.Run()
	if err != nil {
		logrus.Errorf("Start Zebra Error: %s", err.Error())
		return err
	}
	return err
}

func StartZebra() error {
	// /usr/lib/frr/zebra -d -F traditional -A 127.0.0.1 -s 90000000
	cmd := exec.Command(
		"/usr/lib/frr/zebra", "-d",
		"-F", "traditional",
		"-A", "127.0.0.1",
		"-s", "90000000",
	)
	err := cmd.Run()
	if err != nil {
		logrus.Errorf("Start Zebra Error: %s", err.Error())
		return err
	}
	return err
}

func StartOspf6d() error {
	// /usr/lib/frr/ospf6d -d -F traditional -A 127.0.0.1
	cmd := exec.Command(
		"/usr/lib/frr/ospf6d", "-d",
		"-F", "traditional",
		"-A", "127.0.0.1",
	)
	err := cmd.Run()
	if err != nil {
		logrus.Errorf("Start Ospfd Error: %s", err.Error())
		return err
	}
	return err
}

func WriteOspfConfig(batchPath string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/usr/bin/vtysh", "-d", "ospf6d", "-f", batchPath).CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("vtysh timeout: %w", ctx.Err())
	}
	if err != nil {
		return fmt.Errorf("vtysh: %w: %s", err, output)
	}
	return nil
}
