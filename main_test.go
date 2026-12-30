package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRegisterRetriesUntilTheGatewayAnswers(t *testing.T) {
	tries := 0
	var delays []time.Duration
	err := register(context.Background(), func() error {
		tries++
		if tries < 4 {
			return errors.New("gateway management address is not there")
		}
		return nil
	}, func(_ context.Context, d time.Duration) bool {
		delays = append(delays, d)
		return true
	}, func(error, int) {})
	if err != nil {
		t.Fatal(err)
	}
	if tries != 4 {
		t.Fatalf("tries = %d", tries)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	if len(delays) != len(want) {
		t.Fatalf("delays = %v", delays)
	}
	for i := range want {
		if delays[i] != want[i] {
			t.Fatalf("delays = %v", delays)
		}
	}
}

func TestRegisterDoesNotGiveUpWhenTheGatewayFileIsLate(t *testing.T) {
	tries := 0
	err := register(context.Background(), func() error {
		tries++
		if tries == 1 {
			return errors.New("gateway management address file not found")
		}
		return nil
	}, func(context.Context, time.Duration) bool { return true }, func(error, int) {})
	if err != nil {
		t.Fatal(err)
	}
	if tries != 2 {
		t.Fatalf("tries = %d", tries)
	}
}

func TestRegisterStopsWhenTheServiceIsShuttingDown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := register(ctx, func() error {
		return errors.New("gateway is late")
	}, sleep, func(error, int) {})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestRegisterBackoffCapsAtTenSeconds(t *testing.T) {
	tries := 0
	var delays []time.Duration
	err := register(context.Background(), func() error {
		tries++
		if tries < 7 {
			return errors.New("late")
		}
		return nil
	}, func(_ context.Context, d time.Duration) bool {
		delays = append(delays, d)
		return true
	}, func(error, int) {})
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 10 * time.Second, 10 * time.Second}
	if len(delays) != len(want) {
		t.Fatalf("delays = %v", delays)
	}
	for i := range want {
		if delays[i] != want[i] {
			t.Fatalf("delays = %v", delays)
		}
	}
}
