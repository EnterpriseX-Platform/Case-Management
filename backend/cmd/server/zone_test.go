package main

import (
	"testing"
	"time"
)

func TestOfficeTime(t *testing.T) {
	utc, ny := time.Date(2029, 12, 30, 17, 0, 0, 0, time.UTC), time.Date(2029, 12, 30, 17, 0, 0, 0, time.FixedZone("ny", -5*3600))
	if d := utc.In(officeTime("", utc)).Format(time.DateOnly); d != "2029-12-31" {
		t.Error("a container without a time zone: ", d)
	}
	if officeTime("UTC", utc) != time.UTC {
		t.Error("UTC was asked for")
	}
	if officeTime("", ny) != ny.Location() {
		t.Error("the machine has a time zone of its own")
	}
}
