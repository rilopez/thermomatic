package device

import (
	"bytes"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/spin-org/thermomatic/internal/common"
)

func TestRead(t *testing.T) {
	t.Skip("NEEDS REIMPLEMENTATION")
	timeout := time.After(1 * time.Second)
	outbound := make(chan common.Command, 1)
	expectedIMEI := uint64(490154203237518)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Errorf("ERR while trying to start testing server, %v", err)
	}

	var wg sync.WaitGroup
	go func() {
		defer ln.Close()
		conn, err := ln.Accept()
		if err != nil {
			t.Errorf("ERR while getting a connection, %v", err)

		}
		client, err := NewClient(conn, outbound, common.FrozenInTime)
		client.Read(&wg)

	}()

	conn, err := net.Dial("tcp", ln.Addr().String())

	expectedIMEIbytes := []byte{4, 9, 0, 1, 5, 4, 2, 0, 3, 2, 3, 7, 5, 1, 8}
	conn.Write(expectedIMEIbytes)
	readingBytes := CreateRandReadingBytes()
	conn.Write(readingBytes[:])

	conn.Close()
	select {
	case <-timeout:
		t.Fatal("Timeout")
	case cmd := <-outbound:
		switch cmd.ID {
		case common.READING:
			if cmd.Sender != expectedIMEI {
				t.Errorf("expected cmd.Sender to be %d got %d", expectedIMEI, cmd.Sender)
			}
			if !bytes.Equal(cmd.Body, readingBytes[:]) {
				t.Errorf("expected cmd.Body to be %v got %v", readingBytes, cmd.Body)
			}

		case common.LOGOUT:
			if cmd.Sender != expectedIMEI {
				t.Errorf("expected client device with IMEI %v was not sent to logout channel  got %v", expectedIMEI, cmd.Sender)
			}

		case common.LOGIN:
			if cmd.Sender != expectedIMEI {
				t.Errorf("expecterd client device with IMEI %v was not sent to login channel  got %v", expectedIMEI, cmd.Sender)
			}

		}
	}
}

// writeInChunks writes b to conn split at the given offsets, simulating a
// message that arrives over several TCP segments. Write errors are ignored,
// the reading side of the test reports any missing bytes.
func writeInChunks(conn net.Conn, b []byte, splits ...int) {
	start := 0
	for _, end := range append(splits, len(b)) {
		if _, err := conn.Write(b[start:end]); err != nil {
			return
		}
		start = end
	}
}

func TestNextReadingSplitAcrossWrites(t *testing.T) {
	server, device := net.Pipe()
	defer server.Close()
	defer device.Close()

	client, _ := NewClient(server, nil, time.Now)
	expected := CreateRandReadingBytes()
	go writeInChunks(device, expected[:], 7, 23)

	var payload [40]byte
	if err := client.nextReading(payload[:]); err != nil {
		t.Fatalf("expected no error got %v", err)
	}
	if payload != expected {
		t.Errorf("expected payload to be %v got %v", expected, payload)
	}
}

func TestNextReadingIncompletePayload(t *testing.T) {
	server, device := net.Pipe()
	defer server.Close()

	client, _ := NewClient(server, nil, time.Now)
	reading := CreateRandReadingBytes()
	go func() {
		device.Write(reading[:20])
		device.Close()
	}()

	var payload [40]byte
	if err := client.nextReading(payload[:]); err == nil {
		t.Error("expected an error when the connection closes mid-payload")
	}
}

func TestReceiveLoginMessageSplitAcrossWrites(t *testing.T) {
	server, device := net.Pipe()
	defer server.Close()
	defer device.Close()

	outbound := make(chan common.Command)
	client, _ := NewClient(server, outbound, time.Now)
	expectedIMEI := uint64(490154203237518)
	go writeInChunks(device, []byte{4, 9, 0, 1, 5, 4, 2, 0, 3, 2, 3, 7, 5, 1, 8}, 5)
	go func() {
		cmd := <-outbound
		if cmd.ID != common.LOGIN || cmd.Sender != expectedIMEI {
			t.Errorf("expected LOGIN from %d got %v from %d", expectedIMEI, cmd.ID, cmd.Sender)
		}
		cmd.CallbackChannel <- common.Command{ID: common.WELCOME}
	}()

	if err := client.receiveLoginMessage(); err != nil {
		t.Fatalf("expected no error got %v", err)
	}
	if client.imei != expectedIMEI {
		t.Errorf("expected imei to be %d got %d", expectedIMEI, client.imei)
	}
}
