package main

import (
	"encoding/xml"
	"testing"

	"golang.org/x/sys/windows"
)

// Check the resource Windows actually loads, not just the source XML. Both the
// test executable and the released executable link this package's .syso file.
func TestWindowsLaunchPolicy(t *testing.T) {
	resource, err := windows.FindResource(0, windows.CREATEPROCESS_MANIFEST_RESOURCE_ID, windows.RT_MANIFEST)
	if err != nil {
		t.Fatal(err)
	}
	data, err := windows.LoadResourceData(0, resource)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Settings struct {
			Policy string `xml:"http://schemas.microsoft.com/SMI/2024/WindowsSettings consoleAllocationPolicy"`
		} `xml:"application>windowsSettings"`
	}
	if err := xml.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Settings.Policy != "detached" {
		t.Fatalf("embedded console allocation policy = %q, want detached", manifest.Settings.Policy)
	}
	if _, err := windows.FindResource(0, windows.ResourceID(1), windows.RT_GROUP_ICON); err != nil {
		t.Fatalf("missing application icon: %v", err)
	}
}
