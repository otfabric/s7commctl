// SPDX-License-Identifier: MIT

// Command client uses the code that `s7commctl generate go` wrote. The controller is a
// go-s7comm test server on loopback that has the data block Drive.
package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"time"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/server"
	"github.com/otfabric/go-s7comm/typed"
	"github.com/otfabric/go-s7comm/wire"

	"github.com/otfabric/s7commctl/e2e/testdata/drive/plc"
)

// marker is what `s7commctl generate marker` shows, as a person would enter it.
var marker = []uint32{0x53374D02, 0xAF81307E, 0x7B22584A, 0x3F281605, 0xB07FC490}

func main() {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	srv, port, err := controller(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = srv.Close() }()
	c := client.New("127.0.0.1", client.WithPort(port), client.WithRackSlot(0, 1))
	if err := c.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	drive, err := plc.Drive.Read(ctx, c)
	if err != nil {
		return err
	}
	fmt.Printf("setpoint %g, enable %t, hours %d\n", drive.Setpoint, drive.Enable, drive.Hours)

	// Nothing is written without a function that permits it.
	outcome, err := plc.DriveSetpointWritable.Write(ctx, typed.NewWriter(c, nil), 25.5)
	fmt.Println("without permission:", outcome, errors.Is(err, typed.ErrNotAuthorized))

	w := typed.NewWriter(c, func(_ context.Context, op typed.Operation) error {
		if op.Name != "Drive.Setpoint" {
			return errors.New("not this one")
		}
		return nil
	})
	if outcome, err = plc.DriveSetpointWritable.Write(ctx, w, 25.5); err != nil {
		return err
	}
	setpoint, err := plc.DriveSetpoint.Read(ctx, c)
	if err != nil {
		return err
	}
	fmt.Printf("%s: setpoint %g\n", outcome, setpoint)

	// Another project in the controller has another marker.
	if err := srv.Write(server.AreaDB, 20, 14, []byte{0}); err != nil {
		return err
	}
	outcome, err = plc.DriveSetpointWritable.Write(ctx, w, 1)
	fmt.Println("another marker:", outcome, errors.Is(err, typed.ErrMarker))
	return nil
}

// controller serves Drive: Setpoint 1.5, Enable true, Hours 1234 and the marker.
func controller(ctx context.Context) (*server.Server, int, error) {
	srv, err := server.New(server.Config{})
	if err != nil {
		return nil, 0, err
	}
	data := []byte{0x3F, 0xC0, 0, 0, 1, 0, 0, 0, 0x04, 0xD2}
	for _, m := range marker {
		data = binary.BigEndian.AppendUint32(data, m)
	}
	info, err := wire.EncodeBlockInfoRecord(wire.BlockInfoData{Language: 5, SubBlockType: 0x0A, Number: 20, MC7Size: len(data)})
	if err != nil {
		return nil, 0, err
	}
	if err := errors.Join(
		srv.RegisterDB(20, data, server.AreaOptions{}),
		srv.SetBlocks([]server.Block{{Type: wire.BlockTypeDB, Number: 20, Info: info}}),
	); err != nil {
		return nil, 0, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, 0, err
	}
	go func() { _ = srv.Serve(ctx, ln) }()
	_, p, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		return nil, 0, err
	}
	port, err := strconv.Atoi(p)
	return srv, port, err
}
