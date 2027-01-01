// SPDX-License-Identifier: MIT

// Command watch uses the code that `s7commctl generate go` wrote with the controller that
// `s7commctl serve` simulates from the same export, at the address that is its last argument.
// With -write before it, it only writes with that code.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/typed"

	"github.com/otfabric/s7commctl/e2e/testdata/drive/plc"
)

func main() {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	if err := run(ctx, os.Args[len(os.Args)-1], os.Args[1] == "-write"); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, address string, write bool) error {
	host, p, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	port, err := strconv.Atoi(p)
	if err != nil {
		return err
	}
	c := client.New(host, client.WithPort(port), client.WithRackSlot(0, 1))
	if err := c.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	if write {
		return generatedWrite(ctx, c)
	}

	// The scenario sets both values at one moment, and one request reads both.
	changes, last := 0, int32(-1)
	for changes < 5 {
		drive, err := plc.Drive.Read(ctx, c)
		if err != nil {
			return err
		}
		if float32(drive.Hours) != 2*drive.Setpoint || drive.Hours < last {
			return fmt.Errorf("hours %d after %d, setpoint %g", drive.Hours, last, drive.Setpoint)
		}
		if drive.Hours > last {
			changes, last = changes+1, drive.Hours
		}
	}
	fmt.Println("the values change, and fit each other")

	// A fault of the scenario refuses the first write, and the second one is done.
	enable := model.BitAddress{Area: model.AreaDB, DBNumber: 20, ByteOffset: 4}
	err = c.WriteBit(ctx, enable, true)
	fmt.Println("first write:", err)
	if err := c.WriteBit(ctx, enable, true); err != nil {
		return err
	}
	on, err := plc.DriveEnable.Read(ctx, c)
	if err != nil {
		return err
	}
	fmt.Println("second write: enable", on)

	// No S7-1500 is recorded telling the length of a data block, so the simulated one does
	// not, and code that compares it before a write refuses.
	w := typed.NewWriter(c, func(context.Context, typed.Operation) error { return nil })
	outcome, err := plc.DriveSetpointWritable.Write(ctx, w, 1)
	fmt.Println("write of the generated code:", outcome, errors.Is(err, typed.ErrUnverified))
	return nil
}

// generatedWrite changes a value with the generated code, and reads it back.
func generatedWrite(ctx context.Context, c *client.Client) error {
	w := typed.NewWriter(c, func(context.Context, typed.Operation) error { return nil })
	outcome, err := plc.DriveSetpointWritable.Write(ctx, w, 1)
	if err != nil {
		return fmt.Errorf("%v: %w", outcome, err)
	}
	setpoint, err := plc.DriveSetpoint.Read(ctx, c)
	if err != nil {
		return err
	}
	fmt.Printf("write of the generated code: %v, setpoint %g\n", outcome, setpoint)
	return nil
}
